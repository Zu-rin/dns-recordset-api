package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

// DefaultAPIConfigFile is read when API_CONFIG_FILE is not set. It may be absent.
const DefaultAPIConfigFile = "/etc/dnsaas/api-config.yaml"

// APIFileConfig is the API settings read from the YAML file at API_CONFIG_FILE.
type APIFileConfig struct {
	// AdminTenants are created or updated as admin tenants on startup.
	// Admin routes need an existing admin tenant, so the first one cannot be created through the API.
	AdminTenants []AdminTenantConfig `yaml:"admin_tenants"`
}

type AdminTenantConfig struct {
	ID          string `yaml:"id"`
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// LoadAPIFile reads and validates the API config file.
func LoadAPIFile(path string) (*APIFileConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}
	return ParseAPIFile(data)
}

func ParseAPIFile(data []byte) (*APIFileConfig, error) {
	var cfg APIFileConfig
	dec := yaml.NewDecoder(bytes.NewReader(data))
	// Reject unknown keys so that a misspelled key is not silently ignored
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *APIFileConfig) validate() error {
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
