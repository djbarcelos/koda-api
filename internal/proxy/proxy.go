package proxy

import (
	"bytes"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
)

// responseRecorder intercepta a resposta do backend: grava status e corpo em buffer.
// Só repassa ao cliente quando Commit() é chamado (permite retry em 502).
type responseRecorder struct {
	http.ResponseWriter
	statusCode int
	header     http.Header
	body       *bytes.Buffer
	committed  bool
}

func newResponseRecorder(w http.ResponseWriter) *responseRecorder {
	return &responseRecorder{
		ResponseWriter: w,
		statusCode:     http.StatusOK,
		header:         make(http.Header),
		body:           &bytes.Buffer{},
	}
}

func (r *responseRecorder) Header() http.Header {
	return r.header
}

func (r *responseRecorder) WriteHeader(code int) {
	if r.committed {
		return
	}
	r.statusCode = code
}

func (r *responseRecorder) Write(b []byte) (int, error) {
	if r.statusCode == 0 {
		r.statusCode = http.StatusOK
	}
	return r.body.Write(b)
}

// Commit envia status, headers e corpo para o ResponseWriter real.
func (r *responseRecorder) Commit() {
	if r.committed {
		return
	}
	r.committed = true
	for k, v := range r.header {
		for _, vv := range v {
			r.ResponseWriter.Header().Add(k, vv)
		}
	}
	r.ResponseWriter.WriteHeader(r.statusCode)
	r.ResponseWriter.Write(r.body.Bytes())
}

// StatusCode retorna o status gravado (ex.: 502 quando o backend falhou).
func (r *responseRecorder) StatusCode() int {
	if r.statusCode == 0 {
		return http.StatusOK
	}
	return r.statusCode
}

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

// Forward com retry: se o backend responder 5xx (ex.: 502), tenta o próximo target.
func (p *Proxy) Forward(lbTargets []string, lb *LoadBalancer, w http.ResponseWriter, r *http.Request) error {
	tried := map[string]bool{}
	for i := 0; i < len(lbTargets); i++ {
		target := lb.Next()
		if target == "" || tried[target] {
			continue
		}

		tried[target] = true

		proxy, err := p.getProxy(target)
		if err != nil {
			lb.MarkFail(target)
			continue
		}

		rec := newResponseRecorder(w)
		proxy.ServeHTTP(rec, r)

		if rec.StatusCode() >= 500 {
			lb.MarkFail(target)
			continue
		}

		rec.Commit()
		lb.MarkSuccess(target)
		return nil
	}

	// Todos os targets falharam; envia última resposta de erro se houver
	http.Error(w, "all services unavailable", http.StatusServiceUnavailable)
	return nil
}
