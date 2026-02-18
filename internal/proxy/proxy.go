package proxy

import (
	"bytes"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
)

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

func (r *responseRecorder) StatusCode() int {
	if r.statusCode == 0 {
		return http.StatusOK
	}
	return r.statusCode
}

type ServiceAuth struct {
	Type       string
	Token      string
	HeaderName string
}

type Proxy struct {
	transport   *http.Transport
	proxies     map[string]*httputil.ReverseProxy
	serviceAuth map[string]*ServiceAuth
	mu          sync.RWMutex
}

func New() *Proxy {
	return &Proxy{
		transport: &http.Transport{
			MaxIdleConns:        200,
			MaxIdleConnsPerHost: 100,
		},
		proxies:     make(map[string]*httputil.ReverseProxy),
		serviceAuth: make(map[string]*ServiceAuth),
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

		req2 := r.Clone(r.Context())

		p.mu.RLock()
		if auth, ok := p.serviceAuth[target]; ok {
			switch auth.Type {
			case "Bearer":
				req2.Header.Set("Authorization", "Bearer "+auth.Token)
			case "Basic":
				req2.Header.Set("Authorization", "Basic "+auth.Token)
			case "ApiKey":
				req2.Header.Set(auth.HeaderName, auth.Token)
			}
		}
		p.mu.RUnlock()

		rec := newResponseRecorder(w)
		proxy.ServeHTTP(rec, req2)

		if rec.StatusCode() >= 500 {
			lb.MarkFail(target)
			continue
		}

		rec.Commit()
		lb.MarkSuccess(target)
		return nil
	}

	http.Error(w, "all services unavailable", http.StatusServiceUnavailable)
	return nil
}
