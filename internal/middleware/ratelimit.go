package middleware

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/djbarcelos/koda-api/internal/service"
)

type client struct {
	count     int
	limit     int
	resetTime time.Time
}

type RateLimiter struct {
	defaultLimit int
	window       time.Duration
	clients      map[string]*client
	mu           sync.Mutex
}

func NewRateLimiter(defaultLimit int, window time.Duration) *RateLimiter {
	rl := &RateLimiter{
		defaultLimit: defaultLimit,
		window:       window,
		clients:      make(map[string]*client),
	}

	go rl.cleanup()

	return rl
}

func (rl *RateLimiter) cleanup() {
	for {
		time.Sleep(time.Minute)
		rl.mu.Lock()
		now := time.Now()
		for key, c := range rl.clients {
			if now.After(c.resetTime) {
				delete(rl.clients, key)
			}
		}
		rl.mu.Unlock()
	}
}

func (rl *RateLimiter) getOrCreate(key string, limit int) *client {
	c, exists := rl.clients[key]
	if !exists || time.Now().After(c.resetTime) {
		c = &client{
			count:     0,
			limit:     limit,
			resetTime: time.Now().Add(rl.window),
		}
		rl.clients[key] = c
	}
	return c
}

func (rl *RateLimiter) Middleware() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var key string
			limit := rl.defaultLimit

			if tenant, _ := r.Context().Value("tenant").(*service.Tenant); tenant != nil && len(tenant.APIKeys) > 0 {
				key = "tenant:" + tenant.Name
				if tenant.RateLimit > 0 {
					limit = tenant.RateLimit
				}
			} else {
				ip, _, _ := net.SplitHostPort(r.RemoteAddr)
				if ip == "" {
					ip = r.RemoteAddr
				}
				key = "ip:" + ip
			}

			rl.mu.Lock()
			c := rl.getOrCreate(key, limit)
			if c.count >= c.limit {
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
