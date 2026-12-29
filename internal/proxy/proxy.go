// Package proxy forwards requests to the upstream, through the cache
package proxy

import (
	"bytes"
	"context"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"time"

	"github.com/mfamador/vache/internal/cache"
)

const (
	// Header tells clients how the cache handled the request
	Header = "X-Vache"

	statusHit     = "hit"
	statusMiss    = "miss"
	statusSkipped = "skipped"

	maxBody      = 10 << 20
	storeTimeout = 2 * time.Second
)

// Config holds the proxy settings
type Config struct {
	Upstream Upstream `yaml:"upstream"`
}

// Upstream is where requests are forwarded to
type Upstream struct {
	Protocol string `yaml:"protocol"`
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
}

type handler struct {
	cache *cache.Cache
	proxy *httputil.ReverseProxy
}

// New returns the caching reverse proxy
func New(conf Config, c *cache.Cache) http.Handler {
	target := &url.URL{
		Scheme: conf.Upstream.Protocol,
		Host:   net.JoinHostPort(conf.Upstream.Host, strconv.Itoa(conf.Upstream.Port)),
	}
	return &handler{
		cache: c,
		proxy: &httputil.ReverseProxy{Rewrite: rewrite(target), ErrorHandler: upstreamError},
	}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key, ok := h.cache.Key(r)
	if !ok {
		w.Header().Set(Header, statusSkipped)
		h.proxy.ServeHTTP(w, r)
		return
	}

	if resp := h.cache.Get(r.Context(), key); resp != nil {
		maps.Copy(w.Header(), resp.Header)
		w.Header().Set(Header, statusHit)
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(resp.Body) //nolint:gosec // a proxy relays the upstream body
		return
	}

	w.Header().Set(Header, statusMiss)
	rec := &recorder{ResponseWriter: w}
	h.proxy.ServeHTTP(rec, r)

	if resp := rec.response(); resp != nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), storeTimeout)
		go func() {
			defer cancel()
			h.cache.Set(ctx, key, resp)
		}()
	}
}

func rewrite(target *url.URL) func(*httputil.ProxyRequest) {
	return func(pr *httputil.ProxyRequest) {
		pr.SetURL(target)
		// Keep what an ingress in front already set
		pr.Out.Header["X-Forwarded-For"] = pr.In.Header["X-Forwarded-For"]
		pr.SetXForwarded()
		for _, name := range []string{"X-Forwarded-Host", "X-Forwarded-Proto"} {
			if v := pr.In.Header.Get(name); v != "" {
				pr.Out.Header.Set(name, v)
			}
		}
	}
}

func upstreamError(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("upstream request failed", "path", r.URL.Path, "err", err)
	if rec, ok := w.(*recorder); ok {
		rec.discard = true
	}
	w.WriteHeader(http.StatusBadGateway)
}

// recorder copies the response while it is sent to the client
type recorder struct {
	http.ResponseWriter
	status  int
	header  http.Header
	body    bytes.Buffer
	discard bool
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 && status >= http.StatusOK {
		r.status = status
		r.header = r.Header().Clone()
		r.header.Del(Header)
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}
	if r.body.Len()+len(b) > maxBody {
		r.discard = true
		r.body = bytes.Buffer{}
	}
	if !r.discard {
		r.body.Write(b)
	}
	return r.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach Flush and Hijack
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *recorder) response() *cache.Response {
	if r.discard || r.status == 0 {
		return nil
	}
	return &cache.Response{StatusCode: r.status, Header: r.header, Body: r.body.Bytes()}
}
