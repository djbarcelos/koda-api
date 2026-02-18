package proxy

import (
	"net/http"
	"sync"
	"time"
)

type target struct {
	url          string
	healthy      bool
	failCount    int
	lastFailTime time.Time
}

type LoadBalancer struct {
	targets []*target
	current int
	mu      sync.Mutex
	client  *http.Client

	// Config CircuitBreaker
	failThreshold int
	resetTimeout  time.Duration
}

func NewLoadBalancer(urls []string) *LoadBalancer {
	var targets []*target
	for _, u := range urls {
		targets = append(targets, &target{
			url:     u,
			healthy: true,
		})
	}

	lb := &LoadBalancer{
		targets:       targets,
		client:        &http.Client{Timeout: 2 * time.Second},
		failThreshold: 3,                // 3 falhas consecutivas → desliga
		resetTimeout:  10 * time.Second, // depois de 10s tenta reativar
	}

	go lb.healthCheck()

	return lb
}

func (lb *LoadBalancer) Next() string {
	lb.mu.Lock()
	defer lb.mu.Unlock()

	if len(lb.targets) == 0 {
		return ""
	}

	start := lb.current

	for {
		t := lb.targets[lb.current]
		lb.current = (lb.current + 1) % len(lb.targets)

		if t.healthy {
			return t.url
		}

		if lb.current == start {
			break
		}
	}

	return ""
}

func (lb *LoadBalancer) MarkFail(url string) {
	lb.mu.Lock()
	defer lb.mu.Unlock()

	for _, t := range lb.targets {
		if t.url == url {
			t.failCount++
			t.lastFailTime = time.Now()
			if t.failCount >= lb.failThreshold {
				t.healthy = false
			}
		}
	}
}

func (lb *LoadBalancer) MarkSuccess(url string) {
	lb.mu.Lock()
	defer lb.mu.Unlock()

	for _, t := range lb.targets {
		if t.url == url {
			t.failCount = 0
			t.healthy = true
		}
	}
}

func (lb *LoadBalancer) healthCheck() {
	ticker := time.NewTicker(5 * time.Second)

	for range ticker.C {
		lb.mu.Lock()
		for _, t := range lb.targets {
			if !t.healthy && time.Since(t.lastFailTime) > lb.resetTimeout {
				t.healthy = true
				t.failCount = 0
			}

			resp, err := lb.client.Get(t.url)
			if err != nil || resp.StatusCode >= 500 {
				t.healthy = false
				t.failCount++
				t.lastFailTime = time.Now()
			} else {
				t.healthy = true
				t.failCount = 0
			}
		}
		lb.mu.Unlock()
	}
}
