// Package server exposes the proxy, health and metrics over HTTP
package server

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/mfamador/vache/internal/proxy"
)

//go:embed openapi.yaml
var openAPI []byte

const shutdownTimeout = 15 * time.Second

var duration = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name: "vache_request_duration_seconds",
	Help: "Request duration by cache result and status code.",
}, []string{"cache", "code"})

// Run serves until ctx is done, then drains the open requests
func Run(ctx context.Context, port int, h http.Handler) error {
	var lc net.ListenConfig
	l, err := lc.Listen(ctx, "tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           Handler(h),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(l) }()
	slog.Info("listening", "port", port)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Handler serves Vache's own endpoints and passes the rest to next
func Handler(next http.Handler) http.Handler {
	metrics := promhttp.Handler()
	next = observe(next)

	// No ServeMux: it redirects unclean paths, which must reach the upstream as is
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/vache/healthz":
			w.WriteHeader(http.StatusNoContent)
		case "/vache/metrics":
			metrics.ServeHTTP(w, r)
		case "/vache/openapi.yaml":
			w.Header().Set("Content-Type", "application/yaml")
			_, _ = w.Write(openAPI)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			elapsed := time.Since(start)
			result := sw.Header().Get(proxy.Header)
			duration.WithLabelValues(result, strconv.Itoa(sw.status)).Observe(elapsed.Seconds())
			slog.Debug("request",
				"method", r.Method, "path", r.URL.Path, "host", r.Host, "remote", r.RemoteAddr,
				"status", sw.status, "cache", result, "duration", elapsed)
		}()
		next.ServeHTTP(sw, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
