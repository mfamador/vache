// Package cache for the caches implementation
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
	Servers []struct {
		Host string `yaml:"host"`
		Port int    `yaml:"port"`
	} `yaml:"servers"`
}

type redisc struct {
	cache *redis.Client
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
	res := i.cache.Set(context.Background(), s, response, ttl)
	if res.Err() != nil {
		log.Warn().
			Interface("response", response).
			Err(res.Err()).Msg("Failed to store response in REDIS")
		return false
	}

	return true
}

// NewRedis handles cache supported in Redis
func NewRedis(conf *RedisConfig) repository.Cache {
	redisURLs := make([]string, len(conf.Servers))
	for i, server := range conf.Servers {
		redisURLs[i] = fmt.Sprintf("%s:%d", server.Host, server.Port)
	}

	//cache := redis.NewClusterClient(&redis.ClusterOptions{
	//	Addrs: redisURLs,
	//})

	cache := redis.NewClient(&redis.Options{
		Addr: redisURLs[0],
	})

	return &redisc{
		cache: cache,
	}
}
