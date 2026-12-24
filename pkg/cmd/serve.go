package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"github.com/futureboard-dev/colony/pkg/server"
	"github.com/futureboard-dev/colony/pkg/storage"
	"github.com/spf13/cobra"
)

var (
	servePort int
	serveOpen bool
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Serve the local web dashboard",
	Long: `Serves the Colony web dashboard on 127.0.0.1 and prints the URL to open.
The URL carries an access token that is new on every start. Runs until
interrupted, and can run alongside colony tui.

Without --port it listens on 7777, or on the next free port when that one is in
use, so several projects can be served at once. A port given with --port is
used as is, and it is an error if it is taken.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		_, root, err := loadConfig()
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return serveDashboard(ctx, cmd.OutOrStdout(), root, servePort, !cmd.Flags().Changed("port"), serveOpen)
	},
}

func init() {
	serveCmd.Flags().IntVar(&servePort, "port", 7777, "port to listen on (127.0.0.1 only); if not given, the next free port is used when 7777 is taken")
	serveCmd.Flags().BoolVar(&serveOpen, "open", false, "open the dashboard in the browser")
}

// serveDashboard runs the dashboard for the project at root until ctx is
// cancelled, printing its URL to out. With autoPort set, a port in use makes it
// move on to the next one.
func serveDashboard(ctx context.Context, out io.Writer, root string, port int, autoPort, open bool) error {
	colonyDir := filepath.Join(root, ".colony")
	store, err := storage.Open(filepath.Join(colonyDir, "missions.db"))
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer func() { _ = store.Close() }()

	srv, err := server.Listen(server.Options{Root: root, ColonyDir: colonyDir, Port: port, AutoPort: autoPort, Store: store})
	if err != nil {
		return err
	}
	fmt.Fprintln(out, srv.URL())
	if open {
		if err := openBrowser(srv.URL()); err != nil {
			fmt.Fprintf(os.Stderr, "could not open the browser: %v\n", err)
		}
	}
	return srv.Serve(ctx)
}

// browserCommand names the program that opens a URL on the given OS.
func browserCommand(goos string) string {
	if goos == "darwin" {
		return "open"
	}
	return "xdg-open"
}

// openBrowser opens url in the default browser without waiting for it.
func openBrowser(url string) error {
	c := exec.Command(browserCommand(runtime.GOOS), url)
	if err := c.Start(); err != nil {
		return fmt.Errorf("open browser: %w", err)
	}
	go func() { _ = c.Wait() }()
	return nil
}
