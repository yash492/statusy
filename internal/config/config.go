package config

import (
	"fmt"
	"log"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	PostgresDB PostgresDBConfig `mapstructure:"postgresdb"`
	// Interval in seconds
	ScrappingInterval int        `mapstructure:"scrapping_interval"`
	ServerPort        int        `mapstructure:"server_port"` //:8081
	Auth              AuthConfig `mapstructure:"auth"`

	Notifications NotificationsConfig `mapstructure:"notifications"`
}

type NotificationsConfig struct {
	// AllowPrivateAddresses lets notifications reach this machine and private
	// networks, for a webhook receiver of your own. Default false.
	AllowPrivateAddresses bool `mapstructure:"allow_private_addresses"`
}

type AuthConfig struct {
	// SecureCookies keeps the session cookie off plain HTTP. Default true.
	SecureCookies bool `mapstructure:"secure_cookies"`
	// SessionDuration is how long after login a session expires. Default 168h.
	SessionDuration time.Duration `mapstructure:"session_duration"`
	// RootURL is where users reach Statusy, such as https://status.example.com.
	// Passkeys need it, and are off without it.
	RootURL string `mapstructure:"root_url"`
}

type PostgresDBConfig struct {
	ReadDB  DBConfig `mapstructure:"read"`
	WriteDB DBConfig `mapstructure:"write"`
}

type DBConfig struct {
	Host     string `mapstructure:"host"`
	Port     uint   `mapstructure:"port"`
	Password string `mapstructure:"password"`
	Database string `mapstructure:"database"`
	User     string `mapstructure:"user"`
}

func LoadConfig(filePath string) Config {
	path := "./config"
	if filePath != "" {
		path = filePath
	}

	viper.AddConfigPath(path)
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AutomaticEnv()
	viper.SetDefault("auth.secure_cookies", true)
	viper.SetDefault("auth.session_duration", 7*24*time.Hour)
	err := viper.ReadInConfig()
	if err != nil {
		log.Fatalf("failed to read config file: %s", err.Error())
	}
	var cfg Config
	err = viper.Unmarshal(&cfg)
	if err != nil {
		log.Fatalf("failed to unmarshal the config: %s", err.Error())
	}

	return cfg
}

func (d DBConfig) String() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s", d.User, d.Password, d.Host, d.Port, d.Database)
}
