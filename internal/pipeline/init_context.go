package pipeline

import (
	"context"
	"net/http"

	"github.com/djbarcelos/koda-api/internal/service"
)

func InitRequestContext() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqCtx := &RequestContext{}
			if tenant, ok := r.Context().Value("tenant").(*service.Tenant); ok && tenant != nil {
				reqCtx.Tenant = tenant
			}
			ctx := context.WithValue(r.Context(), RequestContextKey, reqCtx)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
