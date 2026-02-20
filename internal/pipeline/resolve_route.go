package pipeline

import (
	"context"
	"net/http"

	"github.com/djbarcelos/koda-api/internal/service"
)

func ResolveRoute(registry *service.Registry) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            ctx := r.Context()
            reqCtx, _ := ctx.Value(RequestContextKey).(*RequestContext)
            if reqCtx == nil {
                reqCtx = &RequestContext{}
            }
            var targets []string
            if reqCtx.Tenant != nil {
                targets, _ = reqCtx.Tenant.Routes[r.URL.Path]
            }
            if len(targets) == 0 {
                targets = registry.GetRouteByPath(r.URL.Path)
            }
            if len(targets) == 0 {
                http.Error(w, "route not found", http.StatusNotFound)
                return
            }
            reqCtx.Targets = targets
            reqCtx.Resolved = true
            ctx = context.WithValue(ctx, RequestContextKey, reqCtx)
            next.ServeHTTP(w, r.WithContext(ctx))
        })
    }
}