package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadAPIPrecedence(t *testing.T) {
	path := writeFile(t, `
http_addr: ":9000"
database:
  host: db.example
  user: file-user
dns:
  secondary_servers: ["10.0.0.1:53"]
admin_tenants:
  - id: 00000000-0000-7000-8000-000000000001
    name: admin
`)
	t.Setenv("API_CONFIG_FILE", path)
	t.Setenv("DB_USER", "env-user")
	t.Setenv("DB_PASSWORD", "secret")
	t.Setenv("DNS_SECONDARY_SERVERS", "10.0.0.2:53,10.0.0.3:53")

	cfg, loaded, err := LoadAPI()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if loaded != path {
		t.Errorf("loaded file = %q, want %q", loaded, path)
	}
	// file overrides defaults
	if cfg.HTTPAddr != ":9000" || cfg.Database.Host != "db.example" || len(cfg.AdminTenants) != 1 {
		t.Errorf("file values not applied: %+v", cfg)
	}
	// defaults stay when neither file nor env sets them
	if cfg.Database.Port != 5432 || cfg.Log.Format != "json" {
		t.Errorf("defaults not kept: %+v", cfg)
	}
	// env overrides file
	if cfg.Database.User != "env-user" || cfg.Database.Password != "secret" {
		t.Errorf("env values not applied: %+v", cfg.Database)
	}
	if got := cfg.DNS.SecondaryServers; len(got) != 2 || got[0] != "10.0.0.2:53" {
		t.Errorf("secondary servers = %v", got)
	}
}

func TestLoadMissingFile(t *testing.T) {
	cfg := &XFRerConfig{ListenAddr: ":53"}
	loaded, err := load(cfg, "TEST_CONFIG_FILE", filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil || loaded != "" || cfg.ListenAddr != ":53" {
		t.Errorf("default file missing: cfg=%+v loaded=%q err=%v", cfg, loaded, err)
	}

	t.Setenv("API_CONFIG_FILE", filepath.Join(t.TempDir(), "missing.yaml"))
	if _, _, err := LoadAPI(); err == nil {
		t.Error("explicit missing file: expected error")
	}
}

func TestLoadAPIInvalid(t *testing.T) {
	cases := map[string]string{
		"unknown key":    "admin_tenant:\n  - id: 00000000-0000-7000-8000-000000000001\n    name: a\n",
		"bad id":         "admin_tenants:\n  - id: abc\n    name: admin\n",
		"missing name":   "admin_tenants:\n  - id: 00000000-0000-7000-8000-000000000001\n",
		"duplicate id":   "admin_tenants:\n  - id: 00000000-0000-7000-8000-000000000001\n    name: a\n  - id: 00000000-0000-7000-8000-000000000001\n    name: b\n",
		"bad log level":  "log:\n  level: verbose\n",
		"bad log format": "log:\n  format: xml\n",
		"bad port":       "database:\n  port: 0\n",
		"bad catalog":    "dns:\n  catalog_zone: \"a..b\"\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("API_CONFIG_FILE", writeFile(t, content))
			if _, _, err := LoadAPI(); err == nil {
				t.Error("expected error")
			}
		})
	}
}

func TestLoadXFRer(t *testing.T) {
	path := writeFile(t, `
listen_addr: ":1053"
allowed_clients: ["10.0.0.1"]
`)
	t.Setenv("XFRER_CONFIG_FILE", path)
	t.Setenv("XFRER_LISTEN_ADDR", ":2053")

	cfg, _, err := LoadXFRer()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ListenAddr != ":2053" || len(cfg.AllowedClients) != 1 || cfg.Database.Host != "localhost" {
		t.Errorf("unexpected config: %+v", cfg)
	}
}

func TestLoadEmptyEnvKeepsFileValue(t *testing.T) {
	t.Setenv("XFRER_CONFIG_FILE", writeFile(t, "database:\n  host: db.example\n"))
	t.Setenv("DB_HOST", "")
	cfg, _, err := LoadXFRer()
	if err != nil || cfg.Database.Host != "db.example" {
		t.Errorf("host = %q, err = %v", cfg.Database.Host, err)
	}
}

// The example files document the defaults, so loading them must give the same config as loading nothing.
func TestExampleFilesMatchDefaults(t *testing.T) {
	t.Setenv("API_CONFIG_FILE", "../../deploy/config/api-config.example.yaml")
	api, _, err := LoadAPI()
	if err != nil {
		t.Fatalf("api example: %v", err)
	}
	wantAPI := &APIConfig{HTTPAddr: ":8080", Database: DefaultDatabaseConfig(), Log: DefaultLogConfig(),
		DNS: APIDNSConfig{CatalogZone: DefaultCatalogZone}}
	if !reflect.DeepEqual(normalize(api), wantAPI) {
		t.Errorf("api example differs from defaults:\n got %+v\nwant %+v", api, wantAPI)
	}

	t.Setenv("XFRER_CONFIG_FILE", "../../deploy/config/xfrer-config.example.yaml")
	xfrer, _, err := LoadXFRer()
	if err != nil {
		t.Fatalf("xfrer example: %v", err)
	}
	wantXFRer := &XFRerConfig{ListenAddr: ":53", CatalogZone: DefaultCatalogZone, Database: DefaultDatabaseConfig(), Log: DefaultLogConfig()}
	if len(xfrer.AllowedClients) == 0 {
		xfrer.AllowedClients = nil
	}
	if !reflect.DeepEqual(xfrer, wantXFRer) {
		t.Errorf("xfrer example differs from defaults:\n got %+v\nwant %+v", xfrer, wantXFRer)
	}
}

// normalize treats empty lists in the file the same as unset ones.
func normalize(c *APIConfig) *APIConfig {
	if len(c.DNS.SecondaryServers) == 0 {
		c.DNS.SecondaryServers = nil
	}
	if len(c.AdminTenants) == 0 {
		c.AdminTenants = nil
	}
	return c
}

func TestCatalogZoneIsNormalized(t *testing.T) {
	t.Setenv("XFRER_CONFIG_FILE", writeFile(t, "catalog_zone: Catalog.Example.Internal\n"))
	cfg, _, err := LoadXFRer()
	if err != nil || cfg.CatalogZone != "catalog.example.internal." {
		t.Errorf("catalog zone = %q, err = %v", cfg.CatalogZone, err)
	}
}
