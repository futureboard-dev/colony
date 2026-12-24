// Package server is the local web dashboard behind `colony serve`: a
// localhost-only HTTP server with token auth, a JSON API over the project's
// store, a Server-Sent Events stream and the embedded browser UI.
package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/futureboard-dev/colony/pkg/storage"
)

// shutdownTimeout bounds how long Serve waits for in-flight requests.
const shutdownTimeout = 5 * time.Second

// maxPortTries bounds how many ports Listen tries when Options.AutoPort is set.
const maxPortTries = 100

// registerActions adds the action endpoints to the authenticated API mux. It
// registers nothing until api_actions.go assigns it from an init function.
var registerActions = func(_ *http.ServeMux, _ *Server) {}

// Options configures a Server.
type Options struct {
	Root      string // project root
	ColonyDir string // the project's .colony directory
	Port      int    // TCP port on 127.0.0.1; 0 picks a free one
	AutoPort  bool   // when Port is in use, try the ports after it
	Store     *storage.SQLiteStore
}

// Server is one dashboard instance, bound to its port and holding its own
// access token.
type Server struct {
	opts    Options
	token   string
	ln      net.Listener
	port    int
	hub     *hub
	handler http.Handler
}

// Listen binds 127.0.0.1 on the configured port and generates the access
// token. The caller must then call Serve, which owns the listener.
func Listen(opts Options) (*Server, error) {
	token, err := newToken()
	if err != nil {
		return nil, err
	}
	static, err := staticHandler()
	if err != nil {
		return nil, err
	}
	ln, err := listenLocal(opts.Port, opts.AutoPort)
	if err != nil {
		return nil, err
	}
	s := &Server{
		opts:  opts,
		token: token,
		ln:    ln,
		port:  ln.Addr().(*net.TCPAddr).Port,
		hub:   newHub(),
	}
	s.handler = s.routes(static)
	return s, nil
}

// listenLocal binds port on 127.0.0.1. With auto set it moves on to the next
// port while the current one is in use; any other error is returned at once.
func listenLocal(port int, auto bool) (net.Listener, error) {
	for try := 1; ; try++ {
		ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err == nil {
			return ln, nil
		}
		if !auto || try == maxPortTries || !errors.Is(err, syscall.EADDRINUSE) {
			return nil, fmt.Errorf("listen on port %d: %w", port, err)
		}
		port++
	}
}

// URL is the address to open in a browser, including the access token.
func (s *Server) URL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/?token=%s", s.port, s.token)
}

// routes builds the full handler. The API has its own mux that is reachable
// only through requireToken, so every endpoint registered on it is protected.
func (s *Server) routes(static http.Handler) http.Handler {
	api := http.NewServeMux()
	s.registerRead(api)
	api.HandleFunc("GET /api/events", s.handleEvents)
	registerActions(api, s)

	root := http.NewServeMux()
	root.Handle("/api/", s.requireToken(api))
	root.Handle("/", s.exchangeToken(static))
	return s.requireLocalHost(root)
}

// Serve handles requests and publishes events until ctx is cancelled or the
// listener fails. It returns only after its background watchers have stopped,
// so the caller may close the store afterwards.
func (s *Server) Serve(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	var watchers sync.WaitGroup
	defer watchers.Wait()
	defer cancel()
	watchers.Go(func() { s.watchState(ctx) })
	watchers.Go(func() { s.watchLog(ctx) })

	srv := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
		// Event streams never finish on their own; cancelling their context
		// lets Shutdown complete.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(s.ln) }()

	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	stopCtx, stop := context.WithTimeout(context.Background(), shutdownTimeout)
	defer stop()
	if err := srv.Shutdown(stopCtx); err != nil {
		// Connections a browser opened but never used can outlast the timeout.
		_ = srv.Close()
	}
	return nil
}
