package cache

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"
	"maps"
	"net/http"
	"net/url"
	"slices"
)

// Key identifies a cacheable request
type Key struct {
	id    string
	elems HashElements
}

func (c *Cache) key(r *http.Request, elems HashElements) (Key, error) {
	h := sha256.New()
	write(h, r.Method, r.Host)

	urls := []*url.URL{r.URL}
	forwarded, err := c.forwardedURL(r)
	if err != nil {
		return Key{}, err
	}
	if forwarded != nil {
		// Hash both: the header alone would let a client poison another URL's entry
		urls = append(urls, forwarded)
	}
	for _, u := range urls {
		if elems.UsePath {
			write(h, u.EscapedPath())
		}
		writeMap(h, u.Query(), elems.QueryParams)
	}

	writeMap(h, r.Header, elems.Headers)
	if len(elems.Headers) > 0 {
		write(h, r.Header.Values("Accept-Encoding")...)
	}
	return Key{id: c.prefix + "-" + hex.EncodeToString(h.Sum(nil)), elems: elems}, nil
}

func (c *Cache) forwardedURL(r *http.Request) (*url.URL, error) {
	for _, name := range c.conf.ForwardingHeaders {
		if v := r.Header.Get(name); v != "" {
			u, err := url.ParseRequestURI(v)
			if err != nil {
				return nil, fmt.Errorf("parse %s: %w", name, err)
			}
			return u, nil
		}
	}
	return nil, nil
}

func writeMap(h hash.Hash, m map[string][]string, keys []string) {
	if len(keys) == 0 {
		keys = slices.Sorted(maps.Keys(m))
	}
	write(h, fmt.Sprint(len(keys)))
	for _, k := range keys {
		write(h, k)
		write(h, m[k]...)
	}
}

// write length-prefixes every value, so different inputs can't collide
func write(h hash.Hash, values ...string) {
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(len(values)))
	h.Write(n[:])
	for _, v := range values {
		binary.BigEndian.PutUint64(n[:], uint64(len(v)))
		h.Write(n[:])
		h.Write([]byte(v))
	}
}

func (e HashElements) covers(header string) bool {
	return len(e.Headers) == 0 || slices.Contains(e.Headers, http.CanonicalHeaderKey(header))
}

func (e HashElements) canonical() HashElements {
	headers := make([]string, len(e.Headers))
	for i, h := range e.Headers {
		headers[i] = http.CanonicalHeaderKey(h)
	}
	e.Headers = headers
	return e
}
