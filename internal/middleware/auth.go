package middleware

import (
	"context"
	"net/http"

	"github.com/djbarcelos/koda-api/internal/service"
)

var registry *service.Registry

func SetRegistry(r *service.Registry) {
	registry = r
}

func APIKeyAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if registry == nil {
			http.Error(w, "registry not configured", http.StatusInternalServerError)
			return
		}

		apiKey := r.Header.Get("X-API-Key")
		var tenant *service.Tenant

		if apiKey != "" {
			tenant = registry.GetTenant(apiKey)
			if tenant == nil {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
		} else {
			tenant = registry.GetPublicTenant()
		}

		ctx := r.Context()
		if tenant != nil {
			ctx = context.WithValue(ctx, "tenant", tenant)
			r = r.WithContext(ctx)
		}

		next.ServeHTTP(w, r)
	})
}
