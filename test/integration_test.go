//go:build integration

// Package test runs the real binary against a real Redis
package test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "vache")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "vache")
	if out, err := exec.Command("go", "build", "-o", binary, "../cmd/vache").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type env struct {
	upstream *httptest.Server
	calls    atomic.Int32
	redis    *redis.Client
	prefix   string
}

func setup(t *testing.T) *env {
	t.Helper()
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		t.Fatal("REDIS_ADDR is not set, run make integration")
	}
	e := &env{prefix: fmt.Sprintf("it-%d", time.Now().UnixNano()), redis: redis.NewClient(&redis.Options{Addr: addr})}
	t.Cleanup(func() { _ = e.redis.Close() })
	e.upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.calls.Add(1)
		if r.URL.Path == "/missing" {
			w.WriteHeader(http.StatusNotFound)
		}
		_, _ = io.WriteString(w, r.URL.RequestURI())
	}))
	t.Cleanup(e.upstream.Close)
	return e
}

func (e *env) keys(t *testing.T) []string {
	t.Helper()
	keys, err := e.redis.Keys(t.Context(), e.prefix+"-*").Result()
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

type instance struct {
	cmd *exec.Cmd
	url string
}

func (e *env) start(t *testing.T, vars ...string) *instance {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	l.Close()

	up, _ := url.Parse(e.upstream.URL)
	host, redisPort, err := net.SplitHostPort(os.Getenv("REDIS_ADDR"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary)
	cmd.Env = append(append(os.Environ(),
		"CONFIGOR_DIR=../configs", "SERVER_PORT="+port, "CACHE_HASH_PREFIX="+e.prefix,
		"PROXY_UPSTREAM_HOST="+up.Hostname(), "PROXY_UPSTREAM_PORT="+up.Port(),
		"CACHE_REDIS_HOST="+host, "CACHE_REDIS_PORT="+redisPort), vars...)
	cmd.Stderr = t.Output()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})

	i := &instance{cmd: cmd, url: "http://127.0.0.1:" + port}
	eventually(t, "the binary to start", func() bool {
		resp, err := http.Get(i.url + "/vache/healthz")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusNoContent
	})
	return i
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func (i *instance) get(t *testing.T, path string) (status int, cache, body string) {
	t.Helper()
	// A fixed Host, so every instance computes the same key
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, i.url+path, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "api.example"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("X-Vache"), string(b)
}

func TestInstancesShareRedis(t *testing.T) {
	e := setup(t)
	one, two := e.start(t), e.start(t)

	if _, cache, _ := one.get(t, "/a?x=1"); cache != "miss" {
		t.Fatalf("first request: %q", cache)
	}
	eventually(t, "the redis entry", func() bool { return len(e.keys(t)) == 1 })

	status, cache, body := two.get(t, "/a?x=1")
	if status != http.StatusOK || cache != "hit" || body != "/a?x=1" {
		t.Errorf("second instance: %d %q %q", status, cache, body)
	}
	if e.calls.Load() != 1 {
		t.Errorf("upstream calls: %d", e.calls.Load())
	}
}

func TestEntriesExpire(t *testing.T) {
	e := setup(t)
	v := e.start(t, "CACHE_TTL_SUCCESS=1", "CACHE_TTL_ERROR=0")

	v.get(t, "/a")
	eventually(t, "a hit", func() bool { _, cache, _ := v.get(t, "/a"); return cache == "hit" })
	eventually(t, "the expiry", func() bool { _, cache, _ := v.get(t, "/a"); return cache == "miss" })

	v.get(t, "/missing")
	time.Sleep(100 * time.Millisecond)
	if status, cache, _ := v.get(t, "/missing"); status != http.StatusNotFound || cache != "miss" {
		t.Errorf("errors with a 0 TTL: %d %q", status, cache)
	}
}

func TestRedisOnly(t *testing.T) {
	e := setup(t)
	v := e.start(t, "CACHE_LOCAL=false")

	v.get(t, "/a")
	eventually(t, "a hit", func() bool { _, cache, _ := v.get(t, "/a"); return cache == "hit" })
	if err := e.redis.Del(context.Background(), e.keys(t)...).Err(); err != nil {
		t.Fatal(err)
	}
	if _, cache, _ := v.get(t, "/a"); cache != "miss" {
		t.Errorf("after the delete: %q", cache)
	}
}

func TestServesWithoutRedis(t *testing.T) {
	e := setup(t)
	v := e.start(t, "CACHE_REDIS_PORT=1")

	if status, _, body := v.get(t, "/a"); status != http.StatusOK || body != "/a" {
		t.Errorf("%d %q", status, body)
	}
	eventually(t, "a local hit", func() bool { _, cache, _ := v.get(t, "/a"); return cache == "hit" })
}

func TestSigtermExitsCleanly(t *testing.T) {
	e := setup(t)
	v := e.start(t)
	if err := v.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := v.cmd.Wait(); err != nil {
		t.Error(err)
	}
}

func TestInvalidConfigFails(t *testing.T) {
	cmd := exec.Command(binary)
	cmd.Env = append(os.Environ(), "CONFIGOR_DIR=../configs", "SERVER_PORT=99999")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "invalid server.port") {
		t.Errorf("%v: %s", err, out)
	}
}
