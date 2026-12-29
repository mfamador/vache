// Package cache decides what is cacheable and stores responses locally and in Redis
package cache

// Config holds the cache settings
type Config struct {
	Local             bool         `yaml:"local"`
	LocalMaxMB        int64        `yaml:"localMaxMB" default:"256"`
	Redis             *RedisConfig `yaml:"redis"`
	Exceptions        []string     `yaml:"exceptions"`
	Methods           []string     `yaml:"methods"`
	TTL               TTL          `yaml:"ttl"`
	ForwardingHeaders []string     `yaml:"forwardingHeaders"`
	Hash              Hash         `yaml:"hash"`
}

// TTL holds the time to live in seconds; 0 disables caching
type TTL struct {
	Success int `yaml:"success"`
	Error   int `yaml:"error"`
}

// Hash configures how cache keys are computed
type Hash struct {
	Prefix       string `yaml:"prefix" default:"app"`
	HashElements `yaml:",inline"`
	Overrides    []Override `yaml:"overrides"`
}

// Override replaces the hash elements for one path
type Override struct {
	OriginalPath string `yaml:"originalPath"`
	HashElements `yaml:",inline"`
}

// HashElements are the request parts in the key; empty lists mean all of them
type HashElements struct {
	UsePath     bool     `yaml:"usePath"`
	Headers     []string `yaml:"headers"`
	QueryParams []string `yaml:"queryParams"`
}

// RedisConfig holds the Redis address; Kind is "cluster" or "simple"
type RedisConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
	Kind string `yaml:"kind"`
}
