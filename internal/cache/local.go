package cache

import (
	"context"
	"time"

	"github.com/dgraph-io/ristretto/v2"
)

type local struct {
	cache *ristretto.Cache[string, *Response]
}

func newLocal(maxBytes int64) (*local, error) {
	c, err := ristretto.NewCache(&ristretto.Config[string, *Response]{
		NumCounters: 1e6,
		MaxCost:     maxBytes,
		BufferItems: 64,
	})
	if err != nil {
		return nil, err
	}
	return &local{cache: c}, nil
}

func (l *local) get(_ context.Context, id string) (*Response, error) {
	r, _ := l.cache.Get(id)
	return r, nil
}

func (l *local) set(_ context.Context, id string, r *Response, ttl time.Duration) error {
	l.cache.SetWithTTL(id, r, r.size(), ttl)
	return nil
}

func (l *local) close() error {
	l.cache.Close()
	return nil
}
