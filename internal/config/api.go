package config

import (
	"fmt"

	"github.com/google/uuid"
)

// DefaultAPIConfigFile is read when API_CONFIG_FILE is not set. It may be absent.
const DefaultAPIConfigFile = "/etc/dnsaas/api-config.yaml"

type APIConfig struct {
	HTTPAddr string         `yaml:"http_addr" env:"HTTP_ADDR"`
	Database DatabaseConfig `yaml:"database"`
	Log      LogConfig      `yaml:"log"`
	DNS      APIDNSConfig   `yaml:"dns"`
	// AdminTenants are created or updated as admin tenants on startup.
	// Admin routes need an existing admin tenant, so the first one cannot be created through the API.
	AdminTenants []AdminTenantConfig `yaml:"admin_tenants"`
}

type APIDNSConfig struct {
	// Secondaries that receive DNS NOTIFY. NOTIFY is disabled when empty.
	SecondaryServers []string `yaml:"secondary_servers" env:"DNS_SECONDARY_SERVERS" envSeparator:","`
	// Catalog zone that lists all active zones. Must match catalog_zone of XFRer.
	CatalogZone string `yaml:"catalog_zone" env:"DNS_CATALOG_ZONE"`
}

type AdminTenantConfig struct {
	ID          string `yaml:"id"`
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// LoadAPI builds the API config from defaults, the config file and environment variables, in that order of precedence.
// It returns the path of the config file read, or "" when the default file does not exist.
func LoadAPI() (*APIConfig, string, error) {
	cfg := &APIConfig{
		HTTPAddr: ":8080",
		Database: DefaultDatabaseConfig(),
		Log:      DefaultLogConfig(),
		DNS:      APIDNSConfig{CatalogZone: DefaultCatalogZone},
	}
	path, err := load(cfg, "API_CONFIG_FILE", DefaultAPIConfigFile)
	if err != nil {
		return nil, "", err
	}
	if err := cfg.validate(); err != nil {
		return nil, "", err
	}
	return cfg, path, nil
}

func (c *APIConfig) validate() error {
	if err := c.Database.validate(); err != nil {
		return err
	}
	if err := c.Log.validate(); err != nil {
		return err
	}
	catalog, err := normalizeCatalogZone(c.DNS.CatalogZone)
	if err != nil {
		return fmt.Errorf("dns.catalog_zone: %w", err)
	}
	c.DNS.CatalogZone = catalog

	ids := map[string]bool{}
	names := map[string]bool{}
	for i, t := range c.AdminTenants {
		if _, err := uuid.Parse(t.ID); err != nil {
			return fmt.Errorf("admin_tenants[%d]: invalid id %q", i, t.ID)
		}
		if t.Name == "" {
			return fmt.Errorf("admin_tenants[%d]: name is required", i)
		}
		if ids[t.ID] || names[t.Name] {
			return fmt.Errorf("admin_tenants[%d]: duplicate id or name", i)
		}
		ids[t.ID], names[t.Name] = true, true
	}
	return nil
}
