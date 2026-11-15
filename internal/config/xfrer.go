package config

type XFRerConfig struct {
	Database       DatabaseConfig
	Log            LogConfig
	ListenAddr     string   `env:"XFRER_LISTEN_ADDR" envDefault:":53"`
	AllowedClients []string `env:"XFRER_ALLOWED_CLIENTS" envSeparator:","`
}
