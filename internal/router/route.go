package router

import "github.com/djbarcelos/koda-api/internal/proxy"

type Route struct {
	Path         string
	Targets      []string
	LoadBalancer *proxy.LoadBalancer
}
