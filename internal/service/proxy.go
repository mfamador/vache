// Package services has proxy services
package service

import (
	"fmt"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/mfamador/vache/internal/model"
	"net/url"
)

// ProxyConfig contains the Proxy config options
type ProxyConfig struct {
	Upstream Upstream `yaml:"upstream"`
}

// Upstream defines an upstream target
type Upstream struct {
	Protocol string `yaml:"protocol"`
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
}

// URL returns a url.URL object for this upstream
func (u Upstream) URL() (*url.URL, error) {
	return url.Parse(fmt.Sprintf("%s://%s:%d", u.Protocol, u.Host, u.Port))
}

// Proxy defines a proxy service
type Proxy interface {
	Request(c echo.Context) (*model.Response, error)
}

type proxy struct {
	proxyHandler echo.HandlerFunc
	URL          *url.URL
}

// NewProxy creates a new Configs service
func NewProxy(conf *ProxyConfig) (Proxy, error) {
	upstream := conf.Upstream
	u, err := upstream.URL()
	if err != nil {
		return nil, err
	}

	target := middleware.ProxyTarget{URL: u}
	balancer := middleware.NewRoundRobinBalancer([]*middleware.ProxyTarget{&target})

	return &proxy{
		URL:          u,
		proxyHandler: middleware.Proxy(balancer)(noop),
	}, nil
}

// Request proxies an HTTP request
func (h proxy) Request(c echo.Context) (*model.Response, error) {
	// If we don't have the vached value, something is wrong, so just forward
	// the request
	// If vached is false, then we don't want to cache it, so just forward the
	// request
	if c.Get("vached") == nil || !c.Get("vached").(bool) {
		return nil, h.proxyHandler(c)
	}

	req := c.Request()
	req.Host = h.URL.Host
	req.URL.Host = h.URL.Host
	req.URL.Scheme = h.URL.Scheme
	c.SetRequest(req)

	rp := &model.Response{}
	err := middleware.BodyDump(ResponseStorer(rp))(h.proxyHandler)(c)

	return rp, err
}

// ResponseStorer stores response information in a `model.Response`
func ResponseStorer(rp *model.Response) func(echo.Context, []byte, []byte) {
	return func(c echo.Context, reqBody, resBody []byte) {
		rp.StatusCode = c.Response().Status
		rp.Header = c.Response().Writer.Header()
		rp.Body = resBody
	}
}

func noop(c echo.Context) error { return nil }
