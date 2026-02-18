package proxy

import (
	"net/http"
	"sync"
	"time"
)

type target struct {
	url     string
	healthy bool
}

type LoadBalancer struct {
	targets []*target
	current int
	mu      sync.Mutex
	client  *http.Client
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
		targets: targets,
		client: &http.Client{
			Timeout: 2 * time.Second,
		},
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

func (lb *LoadBalancer) healthCheck() {
	ticker := time.NewTicker(5 * time.Second)

	for range ticker.C {
		lb.mu.Lock()
		for _, t := range lb.targets {
			resp, err := lb.client.Get(t.url)
			if err != nil || resp.StatusCode >= 500 {
				t.healthy = false
			} else {
				t.healthy = true
			}
		}
		lb.mu.Unlock()
	}
}
