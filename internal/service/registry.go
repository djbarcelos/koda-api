package service

import "sync"

type Tenant struct {
	Name      string
	APIKeys   []string
	Routes    map[string][]string // path → targets
	RateLimit int
}

type Registry struct {
	tenants map[string]*Tenant
	mu      sync.RWMutex
}

func NewRegistry() *Registry {
	return &Registry{
		tenants: make(map[string]*Tenant),
	}
}

func (r *Registry) AddTenant(t *Tenant) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tenants[t.Name] = t
}

func (r *Registry) GetTenant(apiKey string) *Tenant {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, t := range r.tenants {
		for _, key := range t.APIKeys {
			if key == apiKey {
				return t
			}
		}
	}
	return nil
}
