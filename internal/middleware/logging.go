package middleware

import (
	"log"
	"net/http"
	"time"
)

func Logging() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			log.Printf("Incoming request: %s %s", r.Method, r.URL.Path)

			next.ServeHTTP(w, r)

			log.Printf("Completed in %v", time.Since(start))
		})
	}
}
