package cache

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Past this, asking the upstream is the better bet
const getTimeout = 500 * time.Millisecond

type redisStore struct {
	client redis.UniversalClient
}

func newRedis(conf *RedisConfig) *redisStore {
	return &redisStore{client: redis.NewUniversalClient(&redis.UniversalOptions{
		Addrs:                 []string{net.JoinHostPort(conf.Host, strconv.Itoa(conf.Port))},
		IsClusterMode:         conf.Kind == "cluster",
		DialTimeout:           500 * time.Millisecond,
		ReadTimeout:           500 * time.Millisecond,
		WriteTimeout:          500 * time.Millisecond,
		DialerRetries:         1,
		MaxRetries:            -1,
		ContextTimeoutEnabled: true,
	})}
}

func (s *redisStore) get(ctx context.Context, id string) (*Response, error) {
	ctx, cancel := context.WithTimeout(ctx, getTimeout)
	defer cancel()
	b, err := s.client.Get(ctx, id).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r := &Response{}
	if err := json.Unmarshal(b, r); err != nil {
		return nil, err
	}
	return r, nil
}

func (s *redisStore) set(ctx context.Context, id string, r *Response, ttl time.Duration) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, id, b, ttl).Err()
}

func (s *redisStore) close() error { return s.client.Close() }
