package server

import (
	"fmt"
	"net/http"
	"regexp"
	"testing"
)

// noRedirect is a client without cookies that reports redirects as they are.
func noRedirect() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func TestAPIRequiresToken(t *testing.T) {
	ts := startServer(t, nil)
	cases := []struct {
		name, path, cookie string
		want               int
	}{
		{"no cookie", "/api/state", "", http.StatusUnauthorized},
		{"wrong cookie", "/api/state", "deadbeef", http.StatusUnauthorized},
		{"events without cookie", "/api/events", "", http.StatusUnauthorized},
		{"unknown endpoint without cookie", "/api/nope", "", http.StatusUnauthorized},
		{"token in the query is not enough", "/api/state?token=" + ts.token, "", http.StatusUnauthorized},
		{"escaped path without cookie", "/%61pi/state", "", http.StatusUnauthorized},
		{"valid cookie", "/api/state", ts.token, http.StatusOK},
		{"unknown endpoint with cookie", "/api/nope", ts.token, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, ts.base+tc.path, nil)
			must(t, err)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: ts.tokenCookie(), Value: tc.cookie})
			}
			resp, err := noRedirect().Do(req)
			must(t, err)
			defer resp.Body.Close()
			if resp.StatusCode != tc.want {
				t.Errorf("status %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
}

func TestTwoServersInOneBrowser(t *testing.T) {
	first, second := startServer(t, nil), startServer(t, nil)
	client := first.login(t)
	resp, err := client.Get(second.URL())
	must(t, err)
	resp.Body.Close()
	for _, ts := range []*testServer{first, second} {
		resp, err := client.Get(ts.base + "/api/state")
		must(t, err)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s: status %d, want 200", ts.base, resp.StatusCode)
		}
	}
}

func TestTokenExchange(t *testing.T) {
	ts := startServer(t, nil)

	t.Run("valid token sets the cookie and redirects", func(t *testing.T) {
		resp, err := noRedirect().Get(ts.URL())
		must(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/" {
			t.Errorf("status %d to %q, want 302 to /", resp.StatusCode, resp.Header.Get("Location"))
		}
		cookies := resp.Cookies()
		if len(cookies) != 1 {
			t.Fatalf("got %d cookies, want 1", len(cookies))
		}
		c := cookies[0]
		if c.Name != fmt.Sprintf("colony_token_%d", ts.port) || c.Value != ts.token {
			t.Errorf("unexpected cookie %s=%s", c.Name, c.Value)
		}
		if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
			t.Errorf("cookie attributes: HttpOnly=%v SameSite=%v Path=%q", c.HttpOnly, c.SameSite, c.Path)
		}
	})
	for _, bad := range []string{"", "wrong"} {
		t.Run(fmt.Sprintf("token %q is rejected", bad), func(t *testing.T) {
			resp, err := noRedirect().Get(ts.base + "/?token=" + bad)
			must(t, err)
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusUnauthorized || len(resp.Cookies()) != 0 {
				t.Errorf("status %d with %d cookies, want 401 with none", resp.StatusCode, len(resp.Cookies()))
			}
		})
	}
}

func TestHostCheck(t *testing.T) {
	ts := startServer(t, nil)
	cases := []struct {
		host string
		want int
	}{
		{fmt.Sprintf("127.0.0.1:%d", ts.port), http.StatusOK},
		{fmt.Sprintf("localhost:%d", ts.port), http.StatusOK},
		{fmt.Sprintf("evil.example:%d", ts.port), http.StatusForbidden},
		{"localhost", http.StatusForbidden},
		{"localhost:1", http.StatusForbidden},
	}
	for _, tc := range cases {
		for _, path := range []string{"/", "/api/state"} {
			t.Run(tc.host+path, func(t *testing.T) {
				req, err := http.NewRequest(http.MethodGet, ts.base+path, nil)
				must(t, err)
				req.Host = tc.host
				req.AddCookie(&http.Cookie{Name: ts.tokenCookie(), Value: ts.token})
				resp, err := noRedirect().Do(req)
				must(t, err)
				defer resp.Body.Close()
				if resp.StatusCode != tc.want {
					t.Errorf("status %d, want %d", resp.StatusCode, tc.want)
				}
			})
		}
	}
}

func TestNewToken(t *testing.T) {
	a, err := newToken()
	must(t, err)
	b, err := newToken()
	must(t, err)
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(a) {
		t.Errorf("token %q is not 32 hex-encoded bytes", a)
	}
	if a == b {
		t.Error("two tokens are equal")
	}
}
