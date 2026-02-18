package middleware

import (
	"net"
	"net/http"
	"sync"
	"time"
)

type client struct {
	count     int
	resetTime time.Time
}

type RateLimiter struct {
	limit   int
	window  time.Duration
	clients map[string]*client
	mu      sync.Mutex
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	rl := &RateLimiter{
		limit:   limit,
		window:  window,
		clients: make(map[string]*client),
	}

	go rl.cleanup()

	return rl
}

func (rl *RateLimiter) cleanup() {
	for {
		time.Sleep(time.Minute)
		rl.mu.Lock()
		now := time.Now()
		for ip, c := range rl.clients {
			if now.After(c.resetTime) {
				delete(rl.clients, ip)
			}
		}
		rl.mu.Unlock()
	}
}

func (rl *RateLimiter) Middleware() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			ip, _, _ := net.SplitHostPort(r.RemoteAddr)

			rl.mu.Lock()
			c, exists := rl.clients[ip]

			if !exists || time.Now().After(c.resetTime) {
				c = &client{
					count:     0,
					resetTime: time.Now().Add(rl.window),
				}
				rl.clients[ip] = c
			}

			if c.count >= rl.limit {
				rl.mu.Unlock()
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}

			c.count++
			rl.mu.Unlock()

			next.ServeHTTP(w, r)
		})
	}
}
