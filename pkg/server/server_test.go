package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futureboard-dev/colony/pkg/storage"
)

// testServer is a running dashboard over a real temporary project.
type testServer struct {
	*Server
	base      string // http://127.0.0.1:<port>
	colonyDir string
	store     *storage.SQLiteStore // the handle the server itself uses
}

// startServer runs a server on a free port until the test ends. seed, if
// given, fills the store before the server starts.
func startServer(t *testing.T, seed func(*storage.SQLiteStore)) *testServer {
	t.Helper()
	root := t.TempDir()
	colonyDir := filepath.Join(root, ".colony")
	store := openStore(t, colonyDir)
	if seed != nil {
		seed(store)
	}
	srv, err := Listen(Options{Root: root, ColonyDir: colonyDir, Store: store})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("serve: %v", err)
		}
	})
	base, _, _ := strings.Cut(srv.URL(), "/?token=")
	return &testServer{Server: srv, base: base, colonyDir: colonyDir, store: store}
}

// openStore opens a handle on the project's database, closed when the test ends.
func openStore(t *testing.T, colonyDir string) *storage.SQLiteStore {
	t.Helper()
	store, err := storage.Open(filepath.Join(colonyDir, "missions.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

// login returns a client that holds the token cookie, obtained the way a
// browser does: by opening the printed URL.
func (ts *testServer) login(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar}
	t.Cleanup(client.CloseIdleConnections)
	resp, err := client.Get(ts.URL())
	if err != nil {
		t.Fatalf("open url: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("open url: status %d", resp.StatusCode)
	}
	return client
}

// getJSON fetches path, checks the status and decodes the body into out.
func (ts *testServer) getJSON(t *testing.T, client *http.Client, path string, wantStatus int, out any) {
	t.Helper()
	resp, err := client.Get(ts.base + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if resp.StatusCode != wantStatus {
		t.Fatalf("GET %s: status %d, want %d: %s", path, resp.StatusCode, wantStatus, body)
	}
	if err := json.Unmarshal(body, out); err != nil {
		t.Fatalf("decode %s: %v: %s", path, err, body)
	}
}

// must fails the test on a setup error.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestListenPortInUse(t *testing.T) {
	ts := startServer(t, nil)
	if _, err := Listen(Options{Port: ts.port}); err == nil {
		t.Fatal("expected an error when the port is taken")
	}
}

func TestListenAutoPort(t *testing.T) {
	t.Run("moves past a port in use", func(t *testing.T) {
		ts := startServer(t, nil)
		srv, err := Listen(Options{Port: ts.port, AutoPort: true})
		must(t, err)
		defer srv.ln.Close()
		if srv.port <= ts.port || srv.port >= ts.port+maxPortTries {
			t.Errorf("port = %d, want one shortly after %d", srv.port, ts.port)
		}
	})
	t.Run("does not retry other errors", func(t *testing.T) {
		_, err := Listen(Options{Port: 70000, AutoPort: true})
		if err == nil || !strings.Contains(err.Error(), "port 70000") {
			t.Errorf("err = %v, want a failure on port 70000", err)
		}
	})
}

func TestStaticUI(t *testing.T) {
	ts := startServer(t, nil)
	client := ts.login(t)

	t.Run("root serves index.html", func(t *testing.T) {
		resp, err := client.Get(ts.base + "/")
		must(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		must(t, err)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `<div id="root">`) {
			t.Errorf("status %d, body %q", resp.StatusCode, body)
		}
		if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
			t.Errorf("content type %q", got)
		}
	})
	t.Run("missing asset is 404", func(t *testing.T) {
		resp, err := client.Get(ts.base + "/assets/missing.js")
		must(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("status %d, want 404", resp.StatusCode)
		}
	})
}

func TestRegisterActionsHook(t *testing.T) {
	previous := registerActions
	t.Cleanup(func() { registerActions = previous })
	registerActions = func(mux *http.ServeMux, s *Server) {
		mux.HandleFunc("POST /api/ping", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]bool{"has_store": s.opts.Store != nil})
		})
	}
	ts := startServer(t, nil)

	t.Run("added endpoint is reachable", func(t *testing.T) {
		resp, err := ts.login(t).Post(ts.base+"/api/ping", "application/json", nil)
		must(t, err)
		defer resp.Body.Close()
		var got map[string]bool
		must(t, json.NewDecoder(resp.Body).Decode(&got))
		if !got["has_store"] {
			t.Errorf("got %v", got)
		}
	})
	t.Run("added endpoint needs the token", func(t *testing.T) {
		resp, err := http.Post(ts.base+"/api/ping", "application/json", nil)
		must(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", resp.StatusCode)
		}
	})
}

func TestServeStopsWithOpenEventStream(t *testing.T) {
	colonyDir := filepath.Join(t.TempDir(), ".colony")
	srv, err := Listen(Options{ColonyDir: colonyDir, Store: openStore(t, colonyDir)})
	must(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()

	ts := &testServer{Server: srv, base: strings.Split(srv.URL(), "/?")[0]}
	openEvents(t, ts, ts.login(t), "")
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve: %v", err)
		}
	case <-time.After(shutdownTimeout + 5*time.Second):
		t.Fatal("Serve did not return after cancel")
	}
}
