package pipeline

import (
	"net/http"

	"github.com/djbarcelos/koda-api/internal/proxy"
)

func ProxyStage(p *proxy.Proxy) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqCtx, _ := r.Context().Value(RequestContextKey).(*RequestContext)
			if reqCtx == nil || !reqCtx.Resolved || len(reqCtx.Targets) == 0 {
				http.Error(w, "route not found", http.StatusNotFound)
				return
			}
			lb := proxy.NewLoadBalancer(reqCtx.Targets)
			if err := p.Forward(reqCtx.Targets, lb, w, r); err != nil {
				http.Error(w, "all services unavailable", http.StatusServiceUnavailable)
				return
			}
		})
	}
}
