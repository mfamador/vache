// Package cacheimpl for the caches implementation
package cacheimpl

import (
	"time"

	"github.com/rs/zerolog/log"

	"github.com/dgraph-io/ristretto"
	"github.com/mfamador/vache/internal/model"
	"github.com/mfamador/vache/internal/repository"
)

type inMemory struct {
	cache *ristretto.Cache
}

func (i inMemory) Fetch(s string) (*model.Response, error) {
	value, found := i.cache.Get(s)
	if !found {
		return nil, nil
	}

	resp := value.(*model.Response)

	return resp, nil
}

func (i inMemory) Store(s string, response *model.Response, ttl time.Duration) bool {
	log.Debug().Msgf("Store in InMemory with the key: %s", s)
	return i.cache.SetWithTTL(s, response, 1, ttl)
}

// NewInMemory handles in memory cache
func NewInMemory() (repository.Cache, error) {
	cache, err := ristretto.NewCache(&ristretto.Config{
		NumCounters: 1e7,     // number of keys to track frequency of (10M).
		MaxCost:     1 << 30, // maximum cost of cache (1GB).
		BufferItems: 64,      // number of keys per Get buffer.
	})

	if err != nil {
		return nil, err
	}

	return &inMemory{
		cache: cache,
	}, nil
}
