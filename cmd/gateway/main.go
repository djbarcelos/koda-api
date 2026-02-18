package main

import (
	"log"
	"net/http"
	"time"

	"github.com/djbarcelos/koda-api/internal/middleware"
	"github.com/djbarcelos/koda-api/internal/proxy"
	"github.com/djbarcelos/koda-api/internal/service"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	// 🔹 Inicializa Proxy
	p := proxy.New()

	// 🔹 Inicializa Registry Multi-Tenant
	registry := service.NewRegistry()
	registry.AddTenant(&service.Tenant{
		Name:      "ClienteA",
		APIKeys:   []string{"123456"},
		Routes:    map[string][]string{"/payments": {"http://localhost:9001", "http://localhost:9002"}},
		RateLimit: 100,
	})
	registry.AddTenant(&service.Tenant{
		Name:      "ClienteB",
		APIKeys:   []string{"abcdef"},
		Routes:    map[string][]string{"/orders": {"http://localhost:9101", "http://localhost:9102"}},
		RateLimit: 50,
	})

	// 🔹 Tenant público (sem APIKeys) - rotas acessíveis sem autenticação
	registry.AddTenant(&service.Tenant{
		Name:      "Public",
		APIKeys:   []string{}, // Array vazio = sem autenticação necessária
		Routes:    map[string][]string{"/public": {"http://localhost:9001"}},
		RateLimit: 200,
	})

	// 🔹 Informa o middleware sobre o registry
	middleware.SetRegistry(registry)

	// 🔹 Final Handler (proxy)
	finalHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var targets []string

		// Tenta pegar tenant do context (setado pelo APIKeyAuth)
		if tenant, ok := req.Context().Value("tenant").(*service.Tenant); ok && tenant != nil {
			// Busca rota do tenant autenticado
			var exists bool
			targets, exists = tenant.Routes[req.URL.Path]
			if !exists || len(targets) == 0 {
				http.Error(w, "route not found", http.StatusNotFound)
				return
			}
		} else {
			// Se não há tenant, busca rota pública (sem autenticação)
			targets = registry.GetRouteByPath(req.URL.Path)
			if len(targets) == 0 {
				http.Error(w, "route not found", http.StatusNotFound)
				return
			}
		}

		// Forward via Proxy + LoadBalancer
		err := p.Forward(targets, proxy.NewLoadBalancer(targets), w, req)
		if err != nil {
			http.Error(w, "all services unavailable", http.StatusServiceUnavailable)
			return
		}
	})

	// 🔹 RateLimiter por tenant (pode evoluir para usar tenant.RateLimit)
	rl := middleware.NewRateLimiter(100, 1*time.Minute)

	// 🔹 Middleware chain (rotas de negócio)
	appHandler := middleware.Chain(
		finalHandler,
		middleware.Logging(),  // log de todas as requisições
		middleware.Metrics,    // métricas Prometheus
		middleware.APIKeyAuth, // autentica e define tenant
		middleware.Timeout(5*time.Second),
		rl.Middleware(),
	)

	// 🔹 Mux: /metrics expõe Prometheus (sem auth); demais rotas → app
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.Handle("/", appHandler)

	log.Println("Multi-Tenant Gateway running on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
