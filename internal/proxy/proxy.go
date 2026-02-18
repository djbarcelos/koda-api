package proxy

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"time"
)

type Proxy struct {
	transport *http.Transport
	proxies   map[string]*httputil.ReverseProxy
	mu        sync.RWMutex
}

func New() *Proxy {
	return &Proxy{
		transport: &http.Transport{
			MaxIdleConns:        200,
			MaxIdleConnsPerHost: 100,
			IdleConnTimeout:     90 * time.Second,
		},
		proxies: make(map[string]*httputil.ReverseProxy),
	}
}

func (p *Proxy) getProxy(target string) (*httputil.ReverseProxy, error) {
	p.mu.RLock()
	proxy, exists := p.proxies[target]
	p.mu.RUnlock()

	if exists {
		return proxy, nil
	}

	// Criar novo proxy
	targetURL, err := url.Parse(target)
	if err != nil {
		return nil, err
	}

	newProxy := httputil.NewSingleHostReverseProxy(targetURL)
	newProxy.Transport = p.transport

	newProxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "service unavailable", http.StatusBadGateway)
	}

	newProxy.ModifyResponse = func(resp *http.Response) error {
		resp.Header.Set("X-Gateway", "Go-Gateway")
		return nil
	}

	p.mu.Lock()
	p.proxies[target] = newProxy
	p.mu.Unlock()

	return newProxy, nil
}

func (p *Proxy) Forward(target string, w http.ResponseWriter, r *http.Request) error {
	proxy, err := p.getProxy(target)
	if err != nil {
		return err
	}

	proxy.ServeHTTP(w, r)
	return nil
}
