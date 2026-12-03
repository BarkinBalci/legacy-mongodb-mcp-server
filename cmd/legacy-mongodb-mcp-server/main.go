// Command legacy-mongodb-mcp-server is a read-only MCP server for MongoDB 3.2
// to 4.4, compatible with mongodb-mcp-server's read tools.
//
// See https://github.com/BarkinBalci/legacy-mongodb-mcp-server for
// configuration.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/config"
	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/server"
	"github.com/BarkinBalci/legacy-mongodb-mcp-server/internal/tools"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const shutdownTimeout = 10 * time.Second

func main() {
	if err := run(context.Background(), os.Args, env.ToMap(os.Environ()), os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", server.Name, err)
		os.Exit(1)
	}
}

// run serves until ctx is canceled or SIGINT/SIGTERM arrives. stdout carries
// only the stdio transport and -version; logs go to stderr.
func run(ctx context.Context, args []string, environ map[string]string, stdout, stderr io.Writer) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "print the version and exit")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *showVersion {
		_, err := fmt.Fprintf(stdout, "%s %s\n", server.Name, version)
		return err
	}

	cfg, err := config.Load(environ)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(stderr, nil))
	m, err := tools.Connect(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer func() { _ = m.Disconnect(context.WithoutCancel(ctx)) }()
	s := server.New(cfg, m, version, logger)

	if cfg.Transport == config.TransportStdio {
		logger.Info("serving on stdio")
		if err := s.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
			return err
		}
		return nil
	}
	return serveHTTP(ctx, cfg, server.Handler(s, cfg), logger)
}

func serveHTTP(ctx context.Context, cfg config.Config, h http.Handler, logger *slog.Logger) error {
	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", cfg.HTTPAddr())
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	logger.Info("serving on http", slog.String("addr", "http://"+ln.Addr().String()+"/mcp"))

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return errors.Join(err, srv.Close())
	}
	return nil
}
