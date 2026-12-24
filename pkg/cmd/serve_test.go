package cmd

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestServeFlags(t *testing.T) {
	t.Cleanup(func() { servePort, serveOpen = 7777, false })

	t.Run("defaults", func(t *testing.T) {
		if got := serveCmd.Flags().Lookup("port").DefValue; got != "7777" {
			t.Errorf("default port = %s, want 7777", got)
		}
		if got := serveCmd.Flags().Lookup("open").DefValue; got != "false" {
			t.Errorf("default open = %s, want false", got)
		}
	})
	t.Run("parses", func(t *testing.T) {
		if err := serveCmd.ParseFlags([]string{"--port", "8080", "--open"}); err != nil {
			t.Fatalf("parse: %v", err)
		}
		if servePort != 8080 || !serveOpen {
			t.Errorf("port = %d, open = %v", servePort, serveOpen)
		}
	})
	t.Run("rejects a non-numeric port", func(t *testing.T) {
		if err := serveCmd.ParseFlags([]string{"--port", "http"}); err == nil {
			t.Error("expected an error")
		}
	})
	t.Run("is registered", func(t *testing.T) {
		found, _, err := rootCmd.Find([]string{"serve"})
		if err != nil || found != serveCmd {
			t.Errorf("serve not registered: %v", err)
		}
	})
}

func TestServeBindsLoopbackOnly(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	project := t.TempDir()
	out, in := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := serveDashboard(ctx, in, project, 0, false, false)
		_ = in.CloseWithError(err)
		done <- err
	}()

	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatalf("read url: %v", err)
	}
	printed := line[:len(line)-1]
	if !regexp.MustCompile(`^http://127\.0\.0\.1:\d+/\?token=[0-9a-f]{64}$`).MatchString(printed) {
		t.Fatalf("unexpected url %q", printed)
	}
	resp, err := http.Get(printed)
	if err != nil {
		t.Fatalf("open url: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status %d, want 200", resp.StatusCode)
	}

	parsed, err := url.Parse(printed)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatalf("interface addresses: %v", err)
	}
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() || ipNet.IP.IsLinkLocalUnicast() {
			continue
		}
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(ipNet.IP.String(), parsed.Port()), time.Second)
		if err == nil {
			conn.Close()
			t.Errorf("reachable on non-loopback address %s", ipNet.IP)
		}
	}

	cancel()
	if err := <-done; err != nil {
		t.Errorf("serve: %v", err)
	}
}

func TestServeDashboardAutoPort(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	// Already cancelled: it binds, prints the URL and shuts down.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out strings.Builder
	if err := serveDashboard(ctx, &out, t.TempDir(), port, true, false); err != nil {
		t.Fatalf("serve: %v", err)
	}
	printed, err := url.Parse(strings.TrimSpace(out.String()))
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	got, err := strconv.Atoi(printed.Port())
	if err != nil || got <= port {
		t.Errorf("port = %q, want one after %d", printed.Port(), port)
	}
}

func TestServeDashboardErrors(t *testing.T) {
	t.Run("port in use", func(t *testing.T) {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		defer ln.Close()
		port := ln.Addr().(*net.TCPAddr).Port
		if err := serveDashboard(context.Background(), io.Discard, t.TempDir(), port, false, false); err == nil {
			t.Error("expected an error")
		}
	})
	t.Run("store cannot be opened", func(t *testing.T) {
		missing := filepath.Join("/dev/null", "project")
		if err := serveDashboard(context.Background(), io.Discard, missing, 0, false, false); err == nil {
			t.Error("expected an error")
		}
	})
}

func TestBrowserCommand(t *testing.T) {
	for goos, want := range map[string]string{"darwin": "open", "linux": "xdg-open"} {
		if got := browserCommand(goos); got != want {
			t.Errorf("%s: got %q, want %q", goos, got, want)
		}
	}
}
