// Package config loads the YAML config, with environment variable overrides
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jinzhu/configor"

	"github.com/mfamador/vache/internal/cache"
	"github.com/mfamador/vache/internal/proxy"
)

// Logger holds the log level and format
type Logger struct {
	Level  string `yaml:"level" default:"info"`
	Pretty bool   `yaml:"pretty"`
}

// Server holds the listener settings
type Server struct {
	Port int `yaml:"port" default:"8080"`
}

// Config is the whole application config
type Config struct {
	Logger Logger       `yaml:"logger"`
	Server Server       `yaml:"server"`
	Cache  cache.Config `yaml:"cache"`
	Proxy  proxy.Config `yaml:"proxy"`
}

// Load reads config.yaml from CONFIGOR_DIR, or from ./configs
func Load() (*Config, error) {
	dir := os.Getenv("CONFIGOR_DIR")
	if dir == "" {
		dir = "configs"
	}

	file := filepath.Join(dir, "config.yaml")
	if _, err := os.Stat(file); err != nil { //nolint:gosec // path set by the operator
		return nil, err
	}

	c := &Config{}
	// "-" means no prefix: SERVER_PORT, not CONFIGOR_SERVER_PORT
	if err := configor.New(&configor.Config{ENVPrefix: "-"}).Load(c, file); err != nil {
		return nil, fmt.Errorf("load %s: %w", file, err)
	}
	return c, c.validate()
}

func (c *Config) validate() error {
	var errs []error
	if !validPort(c.Server.Port) {
		errs = append(errs, fmt.Errorf("invalid server.port %d", c.Server.Port))
	}
	if !validPort(c.Proxy.Upstream.Port) {
		errs = append(errs, fmt.Errorf("invalid proxy.upstream.port %d", c.Proxy.Upstream.Port))
	}
	if p := c.Proxy.Upstream.Protocol; p != "http" && p != "https" {
		errs = append(errs, fmt.Errorf("invalid proxy.upstream.protocol %q", p))
	}
	if c.Proxy.Upstream.Host == "" {
		errs = append(errs, errors.New("proxy.upstream.host is required"))
	}
	return errors.Join(errs...)
}

func validPort(p int) bool { return p > 0 && p <= 65535 }
