package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/djbarcelos/koda-api/internal/config"
	"github.com/djbarcelos/koda-api/internal/middleware"
	"github.com/djbarcelos/koda-api/internal/pipeline"
	"github.com/djbarcelos/koda-api/internal/proxy"
	"github.com/djbarcelos/koda-api/internal/service"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	p := proxy.New()
	registry := service.NewRegistry()

	tenantsPath := os.Getenv("TENANTS_FILE")
	if tenantsPath == "" {
		tenantsPath = "config/tenants.json"
	}
	if err := config.LoadIntoRegistry(registry, tenantsPath); err != nil {
		log.Fatalf("carregar tenants: %v", err)
	}

	middleware.SetRegistry(registry)

	pipelineHandler := middleware.Chain(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
		pipeline.InitRequestContext(),
		pipeline.ResolveRoute(registry),
		pipeline.ProxyStage(p),
	)

	rl := middleware.NewRateLimiter(100, 1*time.Minute)

	appHandler := middleware.Chain(
		pipelineHandler,
		middleware.Logging(),
		middleware.Metrics,
		middleware.APIKeyAuth,
		rl.Middleware(),
		middleware.Timeout(5*time.Second),
	)

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.Handle("/", appHandler)

	log.Println("gateway running on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
