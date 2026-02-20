package config

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/djbarcelos/koda-api/internal/service"
)

type TenantConfig struct {
	Name      string              `json:"name"`
	APIKeys   []string            `json:"api_keys"`
	Routes    map[string][]string `json:"routes"`
	RateLimit int                 `json:"rate_limit"`
}

func LoadFromFile(path string) ([]*service.Tenant, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ler arquivo de tenants: %w", err)
	}

	var wrapper struct {
		Tenants []TenantConfig `json:"tenants"`
	}
	if err := json.Unmarshal(data, &wrapper); err == nil {
		return toTenants(wrapper.Tenants), nil
	}

	var list []TenantConfig
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("parsear JSON de tenants: %w", err)
	}
	return toTenants(list), nil
}

func toTenants(cfgs []TenantConfig) []*service.Tenant {
	out := make([]*service.Tenant, len(cfgs))
	for i := range cfgs {
		out[i] = &service.Tenant{
			Name:      cfgs[i].Name,
			APIKeys:   cfgs[i].APIKeys,
			Routes:    cfgs[i].Routes,
			RateLimit: cfgs[i].RateLimit,
		}
	}
	return out
}

func LoadIntoRegistry(registry *service.Registry, path string) error {
	tenants, err := LoadFromFile(path)
	if err != nil {
		return err
	}
	for _, t := range tenants {
		registry.AddTenant(t)
	}
	return nil
}
