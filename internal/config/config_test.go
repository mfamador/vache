package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadShippedConfigWithEnvOverrides(t *testing.T) {
	t.Setenv("CONFIGOR_DIR", "../../configs")
	t.Setenv("SERVER_PORT", "9090")
	t.Setenv("PROXY_UPSTREAM_PORT", "3000")
	t.Setenv("CACHE_REDIS_HOST", "redis.example")

	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Server.Port != 9090 || c.Proxy.Upstream.Port != 3000 || c.Cache.Redis.Host != "redis.example" {
		t.Errorf("env overrides ignored: %+v", c)
	}
	if c.Cache.TTL.Success != 3600 || !c.Cache.Hash.UsePath {
		t.Errorf("file values ignored: %+v", c.Cache)
	}
}

func TestLoadRejectsInvalidConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CONFIGOR_DIR", dir)
	if _, err := Load(); err == nil {
		t.Error("missing file accepted")
	}

	yaml := "proxy: {upstream: {port: 70000, host: localhost, protocol: ftp}}\n"
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Error("invalid upstream accepted")
	}
}
