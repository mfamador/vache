package cache

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
)

type store interface {
	get(ctx context.Context, id string) (*Response, error)
	set(ctx context.Context, id string, r *Response, ttl time.Duration) error
	close() error
}

// Cache looks up and stores responses, locally first and then in Redis
type Cache struct {
	conf      Config
	prefix    string
	elems     HashElements
	overrides map[string]HashElements
	local     store
	redis     store
}

// New creates a Cache
func New(conf Config) (*Cache, error) {
	c := &Cache{
		conf:      conf,
		prefix:    conf.Hash.Prefix,
		elems:     conf.Hash.canonical(),
		overrides: make(map[string]HashElements, len(conf.Hash.Overrides)),
	}
	for _, o := range conf.Hash.Overrides {
		c.overrides[o.OriginalPath] = o.canonical()
	}

	if conf.Local {
		l, err := newLocal(conf.LocalMaxMB << 20)
		if err != nil {
			return nil, err
		}
		c.local = l
	}
	if conf.Redis != nil {
		c.redis = newRedis(conf.Redis)
	}
	if c.local == nil && c.redis == nil {
		slog.Warn("no local cache and no redis: nothing will be cached")
	}
	return c, nil
}

// Close releases the stores
func (c *Cache) Close() {
	for _, s := range []store{c.local, c.redis} {
		if s != nil {
			if err := s.close(); err != nil {
				slog.Warn("close cache", "err", err)
			}
		}
	}
}

// Key returns the request's cache key, or false if it must not be cached
func (c *Cache) Key(r *http.Request) (Key, bool) {
	if !slices.Contains(c.conf.Methods, r.Method) ||
		slices.Contains(c.conf.Exceptions, r.URL.Path) ||
		r.Header.Get("Upgrade") != "" {
		return Key{}, false
	}

	elems, ok := c.overrides[r.URL.Path]
	if !ok {
		elems = c.elems
	}
	// Credentials outside the key would share one user's response with others
	for _, h := range []string{"Authorization", "Cookie"} {
		if r.Header.Get(h) != "" && !elems.covers(h) {
			return Key{}, false
		}
	}

	k, err := c.key(r, elems)
	if err != nil {
		slog.Debug("no cache key", "err", err)
		return Key{}, false
	}
	return k, true
}

// Get returns the cached response, or nil
func (c *Cache) Get(ctx context.Context, k Key) *Response {
	if c.local != nil {
		if r, _ := c.local.get(ctx, k.id); r != nil {
			return r
		}
	}
	if c.redis == nil {
		return nil
	}

	r, err := c.redis.get(ctx, k.id)
	if err != nil {
		slog.Warn("redis get", "err", err)
		return nil
	}
	if r != nil && c.local != nil {
		if ttl := time.Until(r.ExpiresAt); ttl > 0 {
			_ = c.local.set(ctx, k.id, r, ttl)
		}
	}
	return r
}

// Set stores the response, if it is cacheable
func (c *Cache) Set(ctx context.Context, k Key, r *Response) {
	ttl := c.ttl(r.StatusCode)
	if ttl <= 0 || !storable(k, r) {
		return
	}
	r.ExpiresAt = time.Now().Add(ttl)

	if c.local != nil {
		_ = c.local.set(ctx, k.id, r, ttl)
	}
	if c.redis != nil {
		if err := c.redis.set(ctx, k.id, r, ttl); err != nil {
			slog.Warn("redis set", "err", err)
		}
	}
}

func (c *Cache) ttl(status int) time.Duration {
	if status >= http.StatusBadRequest {
		return time.Duration(c.conf.TTL.Error) * time.Second
	}
	return time.Duration(c.conf.TTL.Success) * time.Second
}

func storable(k Key, r *Response) bool {
	switch {
	case r.StatusCode < http.StatusOK,
		r.StatusCode == http.StatusPartialContent,
		r.StatusCode == http.StatusNotModified,
		r.Header.Get("Set-Cookie") != "":
		return false
	}

	for _, d := range tokens(r.Header, "Cache-Control") {
		name, _, _ := strings.Cut(d, "=")
		if name == "no-store" || name == "no-cache" || name == "private" {
			return false
		}
	}
	for _, h := range tokens(r.Header, "Vary") {
		if h == "*" || (h != "accept-encoding" && !k.elems.covers(h)) {
			return false
		}
	}
	return true
}

func tokens(h http.Header, name string) []string {
	var out []string
	for _, v := range h.Values(name) {
		for t := range strings.SplitSeq(v, ",") {
			if t = strings.ToLower(strings.TrimSpace(t)); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}
