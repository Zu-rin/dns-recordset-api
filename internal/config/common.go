package config

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/miekg/dns"
)

// DefaultCatalogZone is the catalog zone name used when none is configured.
// .internal is reserved for private use, so it never collides with a tenant zone on the Internet.
const DefaultCatalogZone = "catalog.dnsaas.internal."

// normalizeCatalogZone returns the name as a lowercase FQDN. API and XFRer must use the same name.
func normalizeCatalogZone(name string) (string, error) {
	fqdn := dns.Fqdn(strings.ToLower(strings.TrimSpace(name)))
	if _, ok := dns.IsDomainName(fqdn); !ok || fqdn == "." {
		return "", fmt.Errorf("invalid catalog zone name %q", name)
	}
	return fqdn, nil
}

type DatabaseConfig struct {
	Driver   string `yaml:"driver" env:"DB_DRIVER"`
	Host     string `yaml:"host" env:"DB_HOST"`
	Port     int    `yaml:"port" env:"DB_PORT"`
	User     string `yaml:"user" env:"DB_USER"`
	Password string `yaml:"password" env:"DB_PASSWORD"`
	DBName   string `yaml:"name" env:"DB_NAME"`
	SSLMode  string `yaml:"ssl_mode" env:"DB_SSL_MODE"`
	MaxConns int    `yaml:"max_conns" env:"DB_MAX_CONNS"`
	MaxIdle  int    `yaml:"max_idle_conns" env:"DB_MAX_IDLE_CONNS"`
}

func DefaultDatabaseConfig() DatabaseConfig {
	return DatabaseConfig{
		Driver:   "postgres",
		Host:     "localhost",
		Port:     5432,
		User:     "dnsaas",
		DBName:   "dnsaas",
		SSLMode:  "disable",
		MaxConns: 25,
		MaxIdle:  5,
	}
}

func (c DatabaseConfig) validate() error {
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("database.port: invalid port %d", c.Port)
	}
	return nil
}

type LogConfig struct {
	Level  string `yaml:"level" env:"LOG_LEVEL"`   // debug, info, warn, error
	Format string `yaml:"format" env:"LOG_FORMAT"` // json, text
}

func DefaultLogConfig() LogConfig {
	return LogConfig{Level: "info", Format: "json"}
}

func (c LogConfig) validate() error {
	var level slog.Level
	if err := level.UnmarshalText([]byte(c.Level)); err != nil {
		return fmt.Errorf("log.level: %w", err)
	}
	if c.Format != "json" && c.Format != "text" {
		return fmt.Errorf("log.format: must be json or text, got %q", c.Format)
	}
	return nil
}

// NewLogger builds a logger writing to stdout. The config must have passed validation.
func (c LogConfig) NewLogger() *slog.Logger {
	var level slog.Level
	_ = level.UnmarshalText([]byte(c.Level))
	opts := &slog.HandlerOptions{Level: level}
	if c.Format == "text" {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}
