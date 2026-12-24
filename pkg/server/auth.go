package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
)

// tokenCookie names the cookie that carries the per-process token once the
// browser has exchanged the startup URL for it. Browsers share cookies between
// ports, so the name includes the port to keep dashboards from overwriting
// each other's token.
func (s *Server) tokenCookie() string {
	return fmt.Sprintf("colony_token_%d", s.port)
}

// newToken returns 32 random bytes, hex encoded.
func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// validToken compares got with the server's token in constant time.
func (s *Server) validToken(got string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) == 1
}

// requireLocalHost rejects requests whose Host header is not this server's own
// address, which stops DNS-rebinding pages from reaching it.
func (s *Server) requireLocalHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != fmt.Sprintf("127.0.0.1:%d", s.port) && r.Host != fmt.Sprintf("localhost:%d", s.port) {
			writeError(w, http.StatusForbidden, "host not allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireToken rejects requests without a valid token cookie.
func (s *Server) requireToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(s.tokenCookie())
		if err != nil || !s.validToken(c.Value) {
			writeError(w, http.StatusUnauthorized, "missing or invalid token; open the URL printed by colony serve")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// exchangeToken turns "/?token=<token>" into a cookie and redirects to "/".
// Requests without a token fall through to the UI. The UI files themselves
// need no cookie: they hold no project data, and a SameSite=Strict cookie is
// not sent on the redirect when the link was opened from another site.
func (s *Server) exchangeToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.URL.Path != "/" || !query.Has("token") {
			next.ServeHTTP(w, r)
			return
		}
		if !s.validToken(query.Get("token")) {
			writeError(w, http.StatusUnauthorized, "invalid token; open the URL printed by colony serve")
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     s.tokenCookie(),
			Value:    s.token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
		http.Redirect(w, r, "/", http.StatusFound)
	})
}
