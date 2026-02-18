package router

import (
	"strings"

	"github.com/djbarcelos/koda-api/internal/proxy"
)

type Router struct {
	routes []Route
}

func New() *Router {
	paymentsTargets := []string{
		"http://localhost:9001",
		"http://localhost:9002",
	}

	return &Router{
		routes: []Route{
			{
				Path:         "/payments",
				Targets:      paymentsTargets,
				LoadBalancer: proxy.NewLoadBalancer(paymentsTargets),
			},
		},
	}
}


func (r *Router) Match(path string) *Route {
	for _, route := range r.routes {
		if strings.HasPrefix(path, route.Path) {
			return &route
		}
	}
	return nil
}
