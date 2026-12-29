package cache

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func testConfig() Config {
	return Config{
		Methods: []string{http.MethodGet},
		TTL:     TTL{Success: 60, Error: 5},
		Hash:    Hash{Prefix: "test", HashElements: HashElements{UsePath: true, Headers: []string{"x-tenant"}}},
	}
}

func newCache(t *testing.T, conf Config) *Cache {
	t.Helper()
	c, err := New(conf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func redisConfig(t *testing.T, mr *miniredis.Miniredis) *RedisConfig {
	t.Helper()
	port, err := strconv.Atoi(mr.Port())
	if err != nil {
		t.Fatal(err)
	}
	return &RedisConfig{Host: mr.Host(), Port: port, Kind: "simple"}
}

func request(target string, headers ...string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, target, http.NoBody)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Add(headers[i], headers[i+1])
	}
	return r
}

func keyOf(t *testing.T, c *Cache, r *http.Request) string {
	t.Helper()
	k, ok := c.Key(r)
	if !ok {
		t.Fatalf("%s is not cacheable", r.URL)
	}
	return k.id
}

func TestKeyEquality(t *testing.T) {
	all := testConfig()
	all.Hash.Headers = nil
	noPath := testConfig()
	noPath.Hash.UsePath = false
	someParams := testConfig()
	someParams.Hash.QueryParams = []string{"id"}
	override := testConfig()
	override.Hash.Overrides = []Override{{OriginalPath: "/auth", HashElements: HashElements{Headers: []string{"X-Token"}}}}

	for name, tt := range map[string]struct {
		conf Config
		a, b *http.Request
		same bool
	}{
		"query order":            {testConfig(), request("/a?x=1&y=2"), request("/a?y=2&x=1"), true},
		"unlisted header":        {testConfig(), request("/a"), request("/a", "X-Other", "1"), true},
		"listed header":          {testConfig(), request("/a"), request("/a", "X-Tenant", "1"), false},
		"second header value":    {testConfig(), request("/a", "X-Tenant", "1"), request("/a", "X-Tenant", "1", "X-Tenant", "2"), false},
		"all headers":            {all, request("/a"), request("/a", "X-Other", "1"), false},
		"host":                   {testConfig(), request("http://one/a"), request("http://two/a"), false},
		"escaped slash":          {testConfig(), request("/a/b"), request("/a%2Fb"), false},
		"path and query shifted": {testConfig(), request("/a?b=cd"), request("/a?bc=d"), false},
		"path ignored":           {noPath, request("/a"), request("/b"), true},
		"unlisted param":         {someParams, request("/a?id=1&t=1"), request("/a?id=1&t=2"), true},
		"listed param":           {someParams, request("/a?id=1"), request("/a?id=2"), false},
		"override used":          {override, request("/auth", "X-Token", "1"), request("/auth", "X-Token", "2"), false},
		"override replaces":      {override, request("/auth", "X-Tenant", "1"), request("/auth", "X-Tenant", "2"), true},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCache(t, tt.conf)
			if got := keyOf(t, c, tt.a) == keyOf(t, c, tt.b); got != tt.same {
				t.Errorf("same key: %v, want %v", got, tt.same)
			}
		})
	}
}

func TestKeyRefusesRequests(t *testing.T) {
	conf := testConfig()
	conf.Exceptions = []string{"/metrics"}
	conf.ForwardingHeaders = []string{"X-Forwarded-Uri"}
	c := newCache(t, conf)

	for name, r := range map[string]*http.Request{
		"method":          httptest.NewRequest(http.MethodPost, "/a", http.NoBody),
		"exception":       request("/metrics?x=1"),
		"upgrade":         request("/a", "Upgrade", "websocket"),
		"authorization":   request("/a", "Authorization", "x"),
		"cookie":          request("/a", "Cookie", "a=b"),
		"bad forward uri": request("/a", "X-Forwarded-Uri", "not a uri"),
	} {
		if _, ok := c.Key(r); ok {
			t.Errorf("%s: cacheable", name)
		}
	}
}

func TestStorable(t *testing.T) {
	k := Key{elems: HashElements{Headers: []string{"X-Tenant"}}}
	for name, tt := range map[string]struct {
		status        int
		header, value string
		want          bool
	}{
		"plain":           {200, "", "", true},
		"not found":       {404, "", "", true},
		"max-age":         {200, "Cache-Control", "public, max-age=10", true},
		"vary encoding":   {200, "Vary", "Accept-Encoding", true},
		"vary hashed":     {200, "Vary", "x-tenant", true},
		"vary unhashed":   {200, "Vary", "Origin", false},
		"vary any":        {200, "Vary", "*", false},
		"no-store":        {200, "Cache-Control", "NO-STORE", false},
		"no-cache fields": {200, "Cache-Control", `no-cache="x"`, false},
		"private":         {200, "Cache-Control", "max-age=1,private", false},
		"set-cookie":      {200, "Set-Cookie", "a=b", false},
		"switching":       {101, "", "", false},
		"partial":         {206, "", "", false},
		"not modified":    {304, "", "", false},
	} {
		h := http.Header{}
		if tt.header != "" {
			h.Set(tt.header, tt.value)
		}
		if got := storable(k, &Response{StatusCode: tt.status, Header: h}); got != tt.want {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
}

func TestRedisExpiry(t *testing.T) {
	mr := miniredis.RunT(t)
	conf := testConfig()
	conf.Redis = redisConfig(t, mr)
	c := newCache(t, conf)

	for target, tt := range map[string]struct {
		status int
		ttl    time.Duration
	}{"/ok": {200, 60 * time.Second}, "/fail": {503, 5 * time.Second}} {
		k, _ := c.Key(request(target))
		c.Set(t.Context(), k, &Response{StatusCode: tt.status, Header: http.Header{"A": {"1", "2"}}, Body: []byte{0, 255}})
		if got := mr.TTL(k.id); got != tt.ttl {
			t.Errorf("%s: ttl %v, want %v", target, got, tt.ttl)
		}
		r := c.Get(t.Context(), k)
		if r == nil || r.StatusCode != tt.status || len(r.Header["A"]) != 2 || string(r.Body) != "\x00\xff" {
			t.Errorf("%s: got %+v", target, r)
		}
		mr.FastForward(tt.ttl)
		if c.Get(t.Context(), k) != nil {
			t.Errorf("%s: still cached", target)
		}
	}
}

func TestRedisHitFillsLocal(t *testing.T) {
	mr := miniredis.RunT(t)
	conf := testConfig()
	conf.Redis = redisConfig(t, mr)
	writer := newCache(t, conf)
	conf.Local, conf.LocalMaxMB = true, 1
	reader := newCache(t, conf)

	k, _ := writer.Key(request("/a"))
	writer.Set(t.Context(), k, &Response{StatusCode: 200, Body: []byte("x")})
	if reader.Get(t.Context(), k) == nil {
		t.Fatal("not in redis")
	}
	mr.FlushAll()
	for deadline := time.Now().Add(3 * time.Second); reader.Get(t.Context(), k) == nil; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("redis hit was not kept locally")
		}
	}
}

func TestCorruptRedisEntryIsAMiss(t *testing.T) {
	mr := miniredis.RunT(t)
	conf := testConfig()
	conf.Redis = redisConfig(t, mr)
	c := newCache(t, conf)

	k, _ := c.Key(request("/a"))
	if err := mr.Set(k.id, "{broken"); err != nil {
		t.Fatal(err)
	}
	if r := c.Get(t.Context(), k); r != nil {
		t.Errorf("got %+v", r)
	}
}

func TestLocalCacheIsBoundedBySize(t *testing.T) {
	conf := testConfig()
	conf.Local, conf.LocalMaxMB = true, 1
	c := newCache(t, conf)

	k, _ := c.Key(request("/big"))
	c.Set(t.Context(), k, &Response{StatusCode: 200, Body: make([]byte, 2<<20)})
	c.local.(*local).cache.Wait()
	if c.Get(t.Context(), k) != nil {
		t.Error("stored 2 MB in a 1 MB cache")
	}
}

func TestNoStores(t *testing.T) {
	c := newCache(t, testConfig())
	k, ok := c.Key(request("/a"))
	if !ok {
		t.Fatal("not cacheable")
	}
	c.Set(t.Context(), k, &Response{StatusCode: 200})
	if c.Get(t.Context(), k) != nil {
		t.Error("cached without a store")
	}
}

func TestUnresponsiveRedisDoesNotStall(t *testing.T) {
	// Accepts connections but never answers
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	conf := testConfig()
	conf.Redis = &RedisConfig{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port}
	c := newCache(t, conf)

	k, _ := c.Key(request("/a"))
	start := time.Now()
	if c.Get(t.Context(), k) != nil {
		t.Error("got a response")
	}
	if d := time.Since(start); d > 2*getTimeout {
		t.Errorf("took %v", d)
	}
}
