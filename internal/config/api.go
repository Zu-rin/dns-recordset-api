package config

type APIConfig struct {
	Database    DatabaseConfig
	Log         LogConfig
	HTTPAddr    string   `env:"HTTP_ADDR" envDefault:":8080"`
	Secondaries []string `env:"DNS_SECONDARY_SERVERS" envSeparator:","`
	// Path to the YAML config file (see APIFileConfig). DefaultAPIConfigFile is used when empty.
	ConfigFile string `env:"API_CONFIG_FILE"`
}
