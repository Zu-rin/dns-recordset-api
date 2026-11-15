package config

type APIConfig struct {
	Database    DatabaseConfig
	Log         LogConfig
	HTTPAddr    string   `env:"HTTP_ADDR" envDefault:":8080"`
	Secondaries []string `env:"DNS_SECONDARY_SERVERS" envSeparator:","`
}
