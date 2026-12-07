package config

// DefaultXFRerConfigFile is read when XFRER_CONFIG_FILE is not set. It may be absent.
const DefaultXFRerConfigFile = "/etc/dnsaas/xfrer-config.yaml"

type XFRerConfig struct {
	ListenAddr string `yaml:"listen_addr" env:"XFRER_LISTEN_ADDR"`
	// Clients allowed to query XFRer. All clients are allowed when empty.
	AllowedClients []string       `yaml:"allowed_clients" env:"XFRER_ALLOWED_CLIENTS" envSeparator:","`
	Database       DatabaseConfig `yaml:"database"`
	Log            LogConfig      `yaml:"log"`
}

// LoadXFRer builds the XFRer config from defaults, the config file and environment variables, in that order of precedence.
// It returns the path of the config file read, or "" when the default file does not exist.
func LoadXFRer() (*XFRerConfig, string, error) {
	cfg := &XFRerConfig{
		ListenAddr: ":53",
		Database:   DefaultDatabaseConfig(),
		Log:        DefaultLogConfig(),
	}
	path, err := load(cfg, "XFRER_CONFIG_FILE", DefaultXFRerConfigFile)
	if err != nil {
		return nil, "", err
	}
	if err := cfg.Database.validate(); err != nil {
		return nil, "", err
	}
	if err := cfg.Log.validate(); err != nil {
		return nil, "", err
	}
	return cfg, path, nil
}
