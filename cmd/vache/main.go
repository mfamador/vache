// Vache is a caching reverse proxy
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/mfamador/vache/internal/cache"
	"github.com/mfamador/vache/internal/config"
	"github.com/mfamador/vache/internal/proxy"
	"github.com/mfamador/vache/internal/server"
)

func main() {
	if err := run(); err != nil {
		slog.Error("vache stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	conf, err := config.Load()
	if err != nil {
		return err
	}
	if err := setupLogger(conf.Logger); err != nil {
		return err
	}

	c, err := cache.New(conf.Cache)
	if err != nil {
		return err
	}
	defer c.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return server.Run(ctx, conf.Server.Port, proxy.New(conf.Proxy, c))
}

func setupLogger(conf config.Logger) error {
	var level slog.Level
	if err := level.UnmarshalText([]byte(conf.Level)); err != nil {
		return err
	}
	opts := &slog.HandlerOptions{Level: level}
	var h slog.Handler = slog.NewJSONHandler(os.Stderr, opts)
	if conf.Pretty {
		h = slog.NewTextHandler(os.Stderr, opts)
	}
	slog.SetDefault(slog.New(h))
	return nil
}
