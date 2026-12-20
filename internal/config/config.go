package config

import (
	"fmt"
	"strings"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Redis    RedisConfig
	JWT      JWTConfig
	S3       S3Config
	RabbitMQ RabbitMQConfig
	OAuth    OAuthConfig
}

type ServerConfig struct {
	Port string
	Env  string
	// TrustedProxies are the reverse proxies whose X-Forwarded-For is believed.
	// Empty (the default) trusts none.
	TrustedProxies []string
}

type DatabaseConfig struct {
	DSN             string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime int // seconds
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

type JWTConfig struct {
	AccessSecret string
	AccessTTL    int // minutes
	RefreshTTL   int // days
}

type S3Config struct {
	Endpoint string
	// PublicEndpoint is the store's address as clients see it, used only to
	// sign upload and download URLs. Empty means the same as Endpoint.
	PublicEndpoint  string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	Region          string
	KeySecret       string
}

type RabbitMQConfig struct {
	URL string
}

type OAuthConfig struct {
	GoogleClientID     string
	GoogleClientSecret string
	GoogleCallbackURL  string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath(".")

	if err := viper.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("reading config.yaml: %w", err)
	}

	viper.AutomaticEnv()
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	cfg := &Config{
		Server: ServerConfig{
			Port:           viper.GetString("server.port"),
			Env:            viper.GetString("server.env"),
			TrustedProxies: splitList(viper.GetStringSlice("server.trusted_proxies")),
		},
		Database: DatabaseConfig{
			DSN:             viper.GetString("database.dsn"),
			MaxOpenConns:    viper.GetInt("database.max_open_conns"),
			MaxIdleConns:    viper.GetInt("database.max_idle_conns"),
			ConnMaxLifetime: viper.GetInt("database.conn_max_lifetime"),
		},
		Redis: RedisConfig{
			Addr:     viper.GetString("redis.addr"),
			Password: viper.GetString("redis.password"),
			DB:       viper.GetInt("redis.db"),
		},
		JWT: JWTConfig{
			AccessSecret: viper.GetString("jwt.access_secret"),
			AccessTTL:    viper.GetInt("jwt.access_ttl"),
			RefreshTTL:   viper.GetInt("jwt.refresh_ttl"),
		},
		S3: S3Config{
			Endpoint:        viper.GetString("s3.endpoint"),
			PublicEndpoint:  viper.GetString("s3.public_endpoint"),
			AccessKeyID:     viper.GetString("s3.access_key_id"),
			SecretAccessKey: viper.GetString("s3.secret_access_key"),
			Bucket:          viper.GetString("s3.bucket"),
			Region:          viper.GetString("s3.region"),
			KeySecret:       viper.GetString("s3.key_secret"),
		},
		RabbitMQ: RabbitMQConfig{
			URL: viper.GetString("rabbitmq.url"),
		},
		OAuth: OAuthConfig{
			GoogleClientID:     viper.GetString("oauth.google_client_id"),
			GoogleClientSecret: viper.GetString("oauth.google_client_secret"),
			GoogleCallbackURL:  viper.GetString("oauth.google_callback_url"),
		},
	}

	if err := validate(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

func validate(cfg *Config) error {
	if cfg.Database.DSN == "" {
		return fmt.Errorf("DATABASE_DSN is required")
	}
	if err := checkSecret("JWT_ACCESS_SECRET", cfg.JWT.AccessSecret); err != nil {
		return err
	}
	return checkSecret("S3_KEY_SECRET", cfg.S3.KeySecret)
}

// splitList accepts a yaml list or an env var such as
// SERVER_TRUSTED_PROXIES="10.0.0.0/8,192.168.1.10" (commas or spaces).
func splitList(items []string) []string {
	var out []string
	for _, item := range items {
		out = append(out, strings.FieldsFunc(item, func(r rune) bool { return r == ',' || r == ' ' })...)
	}
	return out
}

// minSecretLen is 32 because both secrets key HMAC-SHA256, whose output is 32
// bytes; a shorter key is the easiest part to guess offline.
const minSecretLen = 32

// checkSecret refuses to start with a missing, short or .env.example secret.
// The example values are public, so anyone could sign tokens with them. The
// error never includes the value.
func checkSecret(name, value string) error {
	switch {
	case value == "":
		return fmt.Errorf("%s is required", name)
	case strings.HasPrefix(value, "change-me"):
		return fmt.Errorf("%s is still the .env.example placeholder: generate one with `openssl rand -hex 32`", name)
	case len(value) < minSecretLen:
		return fmt.Errorf("%s must be at least %d characters: generate one with `openssl rand -hex 32`", name, minSecretLen)
	}
	return nil
}
