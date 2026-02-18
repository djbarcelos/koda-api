package main

import (
	"log"
	"net/http"
	"time"

	"github.com/djbarcelos/koda-api/internal/middleware"
	"github.com/djbarcelos/koda-api/internal/proxy"
	"github.com/djbarcelos/koda-api/internal/router"
)

func main() {
	r := router.New()
	p := proxy.New()

	finalHandler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {

		route := r.Match(req.URL.Path)
		if route == nil {
			http.Error(w, "route not found", http.StatusNotFound)
			return
		}

		// 🔥 Agora o LoadBalancer controla retry
		err := p.Forward(route.LoadBalancer.Next(), w, req)
		if err != nil {
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
	})

	rl := middleware.NewRateLimiter(100, 1*time.Minute)

	handler := middleware.Chain(
		finalHandler,
		middleware.Logging(),
		middleware.Timeout(5*time.Second),
		rl.Middleware(),
	)

	log.Println("Gateway running on :8080")
	log.Fatal(http.ListenAndServe(":8080", handler))
}
