package pipeline

import "github.com/djbarcelos/koda-api/internal/service"

type RequestContext struct {
	Tenant   *service.Tenant
	Targets  []string
	Resolved bool
}

type contextKey string
const RequestContextKey contextKey = "koda.request"