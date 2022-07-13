// Package service for the services
package service

import (
	"crypto/sha256"
	"fmt"
	"hash"
	"net/http"
	"net/url"
	"sort"
	"time"

	"github.com/mfamador/vache/internal/datasource/cacheimpl"

	"github.com/mfamador/vache/internal/model"
	"github.com/mfamador/vache/internal/repository"
	"github.com/rs/zerolog/log"
)

// CacheConfig contains the Cache service config options
type CacheConfig struct {
	Local      bool                   `yaml:"local"`
	Redis      *cacheimpl.RedisConfig `yaml:"redis"`
	Exceptions []string               `yaml:"exceptions"`
	Methods    []string               `yaml:"methods"`
	TTL        struct {
		Success int `yaml:"success"`
		Error   int `yaml:"error"`
	} `yaml:"ttl"`
	ForwardingHeaders []string `yaml:"forwardingHeaders"`
	Hash              struct {
		Prefix       string `yaml:"prefix" default:"app"`
		HashElements `yaml:",inline"`
		Overrides    []struct {
			OriginalPath string `yaml:"originalPath"`
			HashElements `yaml:",inline"`
		} `yaml:"overrides"`
	} `yaml:"hash"`
}

// HashElements details the elements used for computing a request hash key
type HashElements struct {
	UsePath     bool     `yaml:"usePath"`
	Headers     []string `yaml:"headers"`
	QueryParams []string `yaml:"queryParams"`
}

// Cache defines a cache service
type Cache interface {
	GetCachedResponse(*http.Request) (string, *model.Response, error)
	Store(string, *model.Response) bool
	Skip(*http.Request) bool
}

type cache struct {
	local             bool
	prefix            string
	inMemory          repository.Cache
	redis             repository.Cache
	hashElements      HashElements
	ttlSuccess        time.Duration
	ttlError          time.Duration
	exceptions        []string
	methods           []string
	overrides         map[string]HashElements
	forwardingHeaders []string
}

// NewCache creates a new Configs service
func NewCache(conf *CacheConfig) (Cache, error) {
	var (
		inMemory repository.Cache
		err      error
	)

	if conf.Local {
		inMemory, err = cacheimpl.NewInMemory()
		if err != nil {
			return nil, err
		}
	} else {
		log.Debug().Msg("no local cache will be used")
	}

	c := &cache{
		local:             conf.Local,
		prefix:            conf.Hash.Prefix,
		inMemory:          inMemory,
		hashElements:      conf.Hash.HashElements,
		ttlSuccess:        time.Duration(conf.TTL.Success) * time.Second,
		ttlError:          time.Duration(conf.TTL.Error) * time.Second,
		exceptions:        conf.Exceptions,
		methods:           conf.Methods,
		forwardingHeaders: conf.ForwardingHeaders,
	}

	for i, v := range c.hashElements.Headers {
		c.hashElements.Headers[i] = http.CanonicalHeaderKey(v)
	}

	c.overrides = make(map[string]HashElements)
	for _, v := range conf.Hash.Overrides {
		for i, h := range v.HashElements.Headers {
			v.HashElements.Headers[i] = http.CanonicalHeaderKey(h)
		}
		c.overrides[v.OriginalPath] = v.HashElements
	}

	log.Debug().Interface("conf", conf).Msg("NewCache")

	if conf.Redis != nil {
		c.redis = cacheimpl.NewRedis(conf.Redis)
	}

	return c, nil
}

func (c *cache) GetCachedResponse(r *http.Request) (string, *model.Response, error) {
	key, err := c.keyFromRequest(r)
	if err != nil {
		log.Warn().Err(err).Msg("Error creating key")
		return key, nil, err
	}

	// We have the key to the cache, let's get it!
	cachedResponse, cerr := c.getFromCache(key)
	if cerr != nil {
		log.Err(cerr).Msgf("Failed to get cached value: %v", cerr)
	}
	return key, cachedResponse, cerr
}

func (c *cache) getFromCache(s string) (*model.Response, error) {
	if c.local {
		log.Debug().Msgf("Get from local cache the key %s", s)
		resp, err := c.inMemory.Fetch(s)
		if err != nil {
			return nil, err
		}
		if resp != nil {
			log.Debug().Msg("Cached local response")
			return resp, err
		}
	}
	if c.redis != nil {
		log.Debug().Msgf("Get from redis cache the key %s", s)
		redisResp, err := c.redis.Fetch(s)
		if err != nil {
			return nil, err
		}
		if redisResp != nil {
			// store locally
			if c.local {
				c.inMemory.Store(s, redisResp, c.getTTL(redisResp.StatusCode))
			}
			log.Debug().Msg("Cached Redis response")
			return redisResp, nil
		}
	}
	log.Debug().Msg("No cached response")
	return nil, nil
}

// keyFromRequest returns the cache key for a request
// Key is the SHA-256 hash of the Method, Host, Path, Query fields and
// configured headers
// represented in lowercase hexadecimal string
func (c *cache) keyFromRequest(req *http.Request) (string, error) {
	return c.getKey(req, c.getHashElements(req))
}

func (c *cache) getURL(req *http.Request) (*url.URL, error) {
	for _, v := range c.forwardingHeaders {
		val := req.Header.Get(v)
		if val != "" {
			log.Debug().Str("val", val).Msg("Change to new URL")
			return url.Parse(fmt.Sprintf("http://%s%s", req.URL.Host, val))
		}
	}

	return req.URL, nil
}

func (c *cache) getKey(req *http.Request, elems HashElements) (string, error) {
	reqURL, err := c.getURL(req)
	if err != nil {
		return "", err
	}

	h := sha256.New()

	if _, err := h.Write([]byte(req.Method)); err != nil {
		return "", err
	}

	if _, err := h.Write([]byte(req.Host)); err != nil {
		return "", err
	}

	if elems.UsePath {
		if _, err := h.Write([]byte(reqURL.Path)); err != nil {
			return "", err
		}
	}

	queryMap := map[string][]string(reqURL.Query())
	if err := hashWriteMap(h, queryMap, elems.QueryParams); err != nil {
		return "", err
	}

	headerMap := map[string][]string(req.Header)
	if err := hashWriteMap(h, headerMap, elems.Headers); err != nil {
		return "", err
	}

	key := fmt.Sprintf("%x", h.Sum(nil))

	log.Debug().
		Str("key", key).
		Interface("elems", elems).
		Str("method", req.Method).
		Str("host", req.Host).
		Str("originalPath", req.URL.Path).
		Str("originalQuery", req.URL.RawQuery).
		Str("path", reqURL.Path).
		Str("query", reqURL.RawQuery).
		Interface("headers", req.Header).
		Msg("keyFromRequest")

	return fmt.Sprintf("%s-%s-", c.prefix, key), nil
}

func hashWriteMap(h hash.Hash, m map[string][]string, keys []string) error {
	if len(keys) == 0 {
		// If we want all the keys, we have to sort them first, so we get the same
		// hash all every time
		keys = make([]string, len(m))
		i := 0
		for k := range m {
			keys[i] = k
			i++
		}

		sort.Strings(keys)
	}

	for _, k := range keys {
		v, ok := m[k]
		if ok {
			val := fmt.Sprintf("%s=%s", k, v[0])
			if _, err := h.Write([]byte(val)); err != nil {
				return err
			}
		}
	}

	return nil
}

func (c *cache) getHashElements(req *http.Request) HashElements {
	el, ok := c.overrides[req.URL.Path]
	if ok {
		return el
	}

	return c.hashElements
}

// Store caches a response locally and in Redis
func (c *cache) Store(s string, response *model.Response) bool {
	log.Debug().Msg("Store the Response")
	ttl := c.getTTL(response.StatusCode)
	log.Debug().Msgf("With the TTL %f", ttl.Seconds())
	if c.redis != nil && !c.redis.Store(s, response, ttl) {
		return false
	}

	return c.inMemory.Store(s, response, ttl)
}

func (c *cache) getTTL(statusCode int) time.Duration {
	if statusCode >= http.StatusBadRequest {
		return c.ttlError
	}

	return c.ttlSuccess
}

// Skip determines if a request should skip the cache altogether
func (c *cache) Skip(req *http.Request) bool {
	vached := contains(req.Method, c.methods) && !contains(req.RequestURI, c.exceptions)

	log.Debug().
		Str("request", req.RequestURI).
		Interface("methods", c.methods).
		Interface("exceptions", c.exceptions).
		Bool("methods", contains(req.Method, c.methods)).
		Bool("exceptions", !contains(req.RequestURI, c.exceptions)).
		Bool("vached", vached).
		Msg("Skip")

	return !vached
}

func contains(str string, slice []string) bool {
	for _, p := range slice {
		if p == str {
			return true
		}
	}
	return false
}
