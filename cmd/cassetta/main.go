// Command cassetta is the Cassetta server and its maintenance commands.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/config"
	"github.com/tilnp/cassetta/internal/version"
)

const usage = `usage: cassetta <command>

commands:
  serve     run the HTTP server (configuration from CASSETTA_* variables)
  version   print the build version
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one command and returns the process exit code: 0 ok, 1 failure, 2 usage error.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage) // nothing left to report to if stderr fails
		return 2
	}
	switch args[0] {
	case "serve":
		return serve(stderr)
	case "version":
		if _, err := fmt.Fprintf(stdout, "cassetta %s\n", version.String()); err != nil {
			return 1
		}
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

// serve runs the server until SIGTERM or SIGINT, then shuts down gracefully (exit 0).
func serve(stderr io.Writer) int {
	cfg, err := config.Load(config.OSSource())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cassetta: invalid configuration:\n%v\n", err)
		return 1
	}
	logger := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.ListenAddr)
	if err != nil {
		logger.Error("listen failed", "err", err)
		return 1
	}
	logger.Info("listening", "addr", ln.Addr().String(), "version", version.String())

	srv := api.NewHTTPServer(api.NewHandler(api.Options{Logger: logger, SecureCookies: cfg.SecureCookies, Version: version.String()}), logger)
	if err := api.Run(ctx, srv, ln, api.ShutdownTimeout); err != nil {
		logger.Error("server stopped with an error", "err", err)
		return 1
	}
	logger.Info("stopped")
	return 0
}
