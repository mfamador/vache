package proxy_test

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"

	"github.com/mfamador/vache/internal/cache"
	"github.com/mfamador/vache/internal/proxy"
	"github.com/mfamador/vache/internal/server"
)

func baseConfig() cache.Config {
	return cache.Config{
		Local:      true,
		LocalMaxMB: 16,
		Methods:    []string{http.MethodGet, http.MethodHead},
		Exceptions: []string{"/private"},
		TTL:        cache.TTL{Success: 60, Error: 60},
		Hash: cache.Hash{Prefix: "test", HashElements: cache.HashElements{
			UsePath: true, Headers: []string{"X-Tenant"},
		}},
	}
}

func startVache(t *testing.T, conf cache.Config, upstreamURL string) string {
	t.Helper()
	u, err := url.Parse(upstreamURL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	c, err := cache.New(conf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	p := proxy.New(proxy.Config{Upstream: proxy.Upstream{Protocol: u.Scheme, Host: u.Hostname(), Port: port}}, c)
	srv := httptest.NewServer(server.Handler(p))
	t.Cleanup(srv.Close)
	return srv.URL
}

func startUpstream(t *testing.T, h http.HandlerFunc) (string, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &calls
}

func do(t *testing.T, method, target string, headers ...string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, target, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(b)
}

func result(t *testing.T, target string, headers ...string) string {
	t.Helper()
	resp, _ := do(t, http.MethodGet, target, headers...)
	return resp.Header.Get(proxy.Header)
}

// The store is asynchronous
func waitForHit(t *testing.T, target string, headers ...string) {
	t.Helper()
	var requests int
	var slowest time.Duration
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		start := time.Now()
		got := result(t, target, headers...)
		requests++
		slowest = max(slowest, time.Since(start))
		if got == "hit" {
			return
		}
	}
	t.Fatalf("%s never became a hit: %d requests, slowest %v", target, requests, slowest)
}

func neverHits(t *testing.T, target string, headers ...string) {
	t.Helper()
	for range 5 {
		if got := result(t, target, headers...); got == "hit" {
			t.Fatalf("%s was served from the cache", target)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestHitServesTheSameResponse(t *testing.T) {
	t.Parallel()
	up, _ := startUpstream(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Add("X-Multi", "a")
		w.Header().Add("X-Multi", "b")
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, "hello")
	})
	v := startVache(t, baseConfig(), up)

	if got := result(t, v+"/a"); got != "miss" {
		t.Fatalf("first request: %q", got)
	}
	waitForHit(t, v+"/a")

	resp, body := do(t, http.MethodGet, v+"/a")
	if resp.StatusCode != http.StatusAccepted || body != "hello" || len(resp.Header.Values("X-Multi")) != 2 {
		t.Errorf("got %d %q %v", resp.StatusCode, body, resp.Header)
	}
	if got := resp.Header.Values(proxy.Header); len(got) != 1 || got[0] != "hit" {
		t.Errorf("X-Vache: %v", got)
	}
}

func TestKeySeparatesRequests(t *testing.T) {
	t.Parallel()
	up, _ := startUpstream(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	conf := baseConfig()
	conf.ForwardingHeaders = []string{"X-Forwarded-Uri"}
	v := startVache(t, conf, up)
	waitForHit(t, v+"/a?x=1", "X-Tenant", "one")

	for name, req := range map[string][]string{
		"path":            {"/b?x=1", "X-Tenant", "one"},
		"query":           {"/a?x=2", "X-Tenant", "one"},
		"repeated query":  {"/a?x=1&x=2", "X-Tenant", "one"},
		"hashed header":   {"/a?x=1", "X-Tenant", "two"},
		"accept-encoding": {"/a?x=1", "X-Tenant", "one", "Accept-Encoding", "br"},
		"forged forward":  {"/evil", "X-Tenant", "one", "X-Forwarded-Uri", "/a?x=1"},
	} {
		if got := result(t, v+req[0], req[1:]...); got != "miss" {
			t.Errorf("%s: got %q, want miss", name, got)
		}
	}
	if got := result(t, v+"/a?x=1", "X-Tenant", "one", "X-Other", "z"); got != "hit" {
		t.Errorf("unhashed header changed the key: %q", got)
	}
}

func TestSkippedRequests(t *testing.T) {
	t.Parallel()
	up, calls := startUpstream(t, func(http.ResponseWriter, *http.Request) {})
	v := startVache(t, baseConfig(), up)

	for name, req := range map[string][]string{
		"exception":     {"/private?x=1"},
		"authorization": {"/a", "Authorization", "Bearer x"},
		"cookie":        {"/a", "Cookie", "session=x"},
	} {
		if got := result(t, v+req[0], req[1:]...); got != "skipped" {
			t.Errorf("%s: got %q, want skipped", name, got)
		}
	}
	if resp, _ := do(t, http.MethodPost, v+"/a"); resp.Header.Get(proxy.Header) != "skipped" {
		t.Error("POST was not skipped")
	}
	if calls.Load() != 4 {
		t.Errorf("upstream calls: %d", calls.Load())
	}
}

func TestCredentialsInTheKeyAreCached(t *testing.T) {
	t.Parallel()
	up, _ := startUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("Authorization"))
	})
	conf := baseConfig()
	conf.Hash.Headers = []string{"authorization"}
	v := startVache(t, conf, up)

	waitForHit(t, v+"/a", "Authorization", "one")
	if _, body := do(t, http.MethodGet, v+"/a", "Authorization", "two"); body != "two" {
		t.Errorf("got the response of %q", body)
	}
}

func TestUncacheableResponses(t *testing.T) {
	t.Parallel()
	for name, h := range map[string]http.HandlerFunc{
		"set-cookie":   func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Set-Cookie", "a=b") },
		"no-store":     func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Cache-Control", "max-age=1, No-Store") },
		"private":      func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Cache-Control", "private") },
		"vary":         func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Vary", "Accept-Encoding, Origin") },
		"not modified": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotModified) },
		"too big":      func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, strings.Repeat("x", 11<<20)) },
	} {
		t.Run(name, func(t *testing.T) {
			up, _ := startUpstream(t, h)
			neverHits(t, startVache(t, baseConfig(), up)+"/a")
		})
	}
}

func TestZeroTTLDisablesCaching(t *testing.T) {
	t.Parallel()
	up, _ := startUpstream(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	conf := baseConfig()
	conf.TTL.Error = 0
	neverHits(t, startVache(t, conf, up)+"/a")
}

func TestUpstreamDownIsNotCached(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	v := startVache(t, baseConfig(), srv.URL)

	if resp, _ := do(t, http.MethodGet, v+"/a"); resp.StatusCode != http.StatusBadGateway {
		t.Errorf("status %d", resp.StatusCode)
	}
	neverHits(t, v+"/a")
}

func TestRedisIsSharedBetweenInstances(t *testing.T) {
	t.Parallel()
	mr := miniredis.RunT(t)
	port, err := strconv.Atoi(mr.Port())
	if err != nil {
		t.Fatal(err)
	}
	up, calls := startUpstream(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	conf := baseConfig()
	conf.Redis = &cache.RedisConfig{Host: mr.Host(), Port: port, Kind: "simple"}

	redisOnly := conf
	redisOnly.Local = false
	// Same Host header, so both instances compute the same key
	waitForHit(t, startVache(t, redisOnly, up)+"/a", "X-Tenant", "one")
	if len(mr.Keys()) != 1 || mr.TTL(mr.Keys()[0]) <= 0 {
		t.Fatalf("redis keys: %v", mr.Keys())
	}

	mr.Close()
	before := calls.Load()
	if resp, body := do(t, http.MethodGet, startVache(t, conf, up)+"/a"); resp.StatusCode != http.StatusOK || body != "ok" {
		t.Errorf("redis down: %d %q", resp.StatusCode, body)
	}
	if calls.Load() != before+1 {
		t.Error("redis down: upstream not called")
	}
}

func TestForwardedHeadersAndHost(t *testing.T) {
	t.Parallel()
	up, _ := startUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Host+"|"+r.Header.Get("X-Forwarded-Proto")+"|"+r.Header.Get("X-Forwarded-For"))
	})
	v := startVache(t, baseConfig(), up)

	_, body := do(t, http.MethodGet, v+"/private", "X-Forwarded-Proto", "https", "X-Forwarded-For", "192.0.2.1")
	if want := strings.TrimPrefix(up, "http://") + "|https|192.0.2.1, 127.0.0.1"; body != want {
		t.Errorf("got %q, want %q", body, want)
	}
}

func TestOwnEndpoints(t *testing.T) {
	t.Parallel()
	up, calls := startUpstream(t, func(http.ResponseWriter, *http.Request) {})
	v := startVache(t, baseConfig(), up)

	if resp, _ := do(t, http.MethodGet, v+"/vache/healthz"); resp.StatusCode != http.StatusNoContent {
		t.Errorf("healthz: %d", resp.StatusCode)
	}
	do(t, http.MethodGet, v+"//unclean/../path")
	if _, body := do(t, http.MethodGet, v+"/vache/metrics"); !strings.Contains(body, "vache_request_duration_seconds_count") {
		t.Error("metric missing")
	}
	if _, body := do(t, http.MethodGet, v+"/vache/openapi.yaml"); !strings.HasPrefix(body, "openapi:") {
		t.Error("spec missing")
	}
	if calls.Load() != 1 {
		t.Errorf("upstream calls: %d", calls.Load())
	}
}

func TestStreamingIsNotBuffered(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	up, _ := startUpstream(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "first\n")
		_ = http.NewResponseController(w).Flush()
		<-release
	})
	v := startVache(t, baseConfig(), up)

	resp, err := http.Get(v + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	line := make(chan string, 1)
	go func() {
		s, _ := bufio.NewReader(resp.Body).ReadString('\n')
		line <- s
	}()
	select {
	case got := <-line:
		if got != "first\n" {
			t.Errorf("got %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Error("first event held back")
	}
	close(release)
}

func TestUpgradedConnections(t *testing.T) {
	t.Parallel()
	up, _ := startUpstream(t, func(w http.ResponseWriter, _ *http.Request) {
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: echo\r\n\r\n")
		_ = rw.Flush()
		s, _ := rw.ReadString('\n')
		_, _ = rw.WriteString(s)
		_ = rw.Flush()
	})
	v := startVache(t, baseConfig(), up)

	conn, err := net.DialTimeout("tcp", strings.TrimPrefix(v, "http://"), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	_, _ = io.WriteString(conn, "GET /ws HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: echo\r\n\r\n")
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("%v %v", resp, err)
	}
	_, _ = io.WriteString(conn, "ping\n")
	if got, _ := br.ReadString('\n'); got != "ping\n" {
		t.Errorf("got %q", got)
	}
}

func TestTruncatedResponseIsNotCached(t *testing.T) {
	t.Parallel()
	up, _ := startUpstream(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "partial")
	})
	v := startVache(t, baseConfig(), up)

	for range 5 {
		resp, err := http.Get(v + "/a")
		if err == nil {
			if resp.Header.Get(proxy.Header) == "hit" {
				t.Error("truncated response served from the cache")
			}
			resp.Body.Close()
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestHeadAndGetAreCachedSeparately(t *testing.T) {
	t.Parallel()
	up, _ := startUpstream(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") })
	v := startVache(t, baseConfig(), up)

	do(t, http.MethodHead, v+"/a")
	time.Sleep(50 * time.Millisecond)
	resp, _ := do(t, http.MethodHead, v+"/a")
	if resp.Header.Get(proxy.Header) != "hit" || resp.ContentLength != 5 {
		t.Errorf("HEAD: %q, length %d", resp.Header.Get(proxy.Header), resp.ContentLength)
	}
	if resp, body := do(t, http.MethodGet, v+"/a"); resp.Header.Get(proxy.Header) != "miss" || body != "hello" {
		t.Errorf("GET: %q %q", resp.Header.Get(proxy.Header), body)
	}
}

func TestConcurrentRequests(t *testing.T) {
	t.Parallel()
	up, _ := startUpstream(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, r.URL.Path) })
	v := startVache(t, baseConfig(), up)

	var wg sync.WaitGroup
	for i := range 200 {
		wg.Go(func() {
			path := "/" + strconv.Itoa(i%5)
			resp, err := http.Get(v + path)
			if err != nil {
				t.Error(err)
				return
			}
			defer resp.Body.Close()
			if b, _ := io.ReadAll(resp.Body); string(b) != path {
				t.Errorf("%s got %q", path, b)
			}
		})
	}
	wg.Wait()
}
