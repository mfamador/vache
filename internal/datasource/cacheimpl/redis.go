// Package cacheimpl for the caches implementation
package cacheimpl

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/go-redis/redis/v8"
	"github.com/mfamador/vache/internal/model"
	"github.com/mfamador/vache/internal/repository"
)

// RedisConfig contains the config options for a REDIS cluster server
type RedisConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
	Kind string `yaml:"kind"`
}

type redisc struct {
	cache redis.UniversalClient
}

func (i redisc) Fetch(s string) (*model.Response, error) {
	value, err := i.cache.Get(context.Background(), s).Result()
	if err != nil && err != redis.Nil {
		return nil, err
	}

	if err == redis.Nil {
		return nil, nil
	}

	resp := model.Response{}
	if err := json.Unmarshal([]byte(value), &resp); err != nil {
		log.Warn().Err(err).Msg("Failed to get unmarshal response")
		return nil, err
	}

	return &resp, nil
}

func (i redisc) Store(s string, response *model.Response, ttl time.Duration) bool {
	log.Debug().Msgf("Store in Redis with the key: %s", s)
	res := i.cache.Set(context.Background(), s, response, ttl)
	if res.Err() != nil {
		log.Error().Msgf("Failed to store response in Redis: %v", res.Err())
		return false
	}
	return true
}

// NewRedis handles cache supported in Redis
func NewRedis(conf *RedisConfig) repository.Cache {
	redisURL := fmt.Sprintf("%s:%d", conf.Host, conf.Port)
	opts := &redis.UniversalOptions{
		Addrs: []string{redisURL},
	}
	var client redis.UniversalClient
	if conf.Kind == "cluster" {
		client = redis.NewClusterClient(opts.Cluster())
	} else {
		client = redis.NewClient(opts.Simple())
	}
	return &redisc{
		cache: client,
	}
}
