package config

import (
	"bufio"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func validConfig() *Config {
	return &Config{
		Database: DatabaseConfig{DSN: "postgres://x"},
		JWT:      JWTConfig{AccessSecret: strings.Repeat("a", 32)},
		S3:       S3Config{KeySecret: strings.Repeat("b", 32)},
	}
}

func TestValidate_AcceptsStrongSecrets(t *testing.T) {
	require.NoError(t, validate(validConfig()))
}

// A25: weak secrets stop the boot, and the error doesn't print them.
func TestValidate_RejectsWeakSecrets(t *testing.T) {
	for _, weak := range []string{"", "short-secret", strings.Repeat("a", 31), "change-me-" + strings.Repeat("x", 40)} {
		for name, set := range map[string]func(*Config){
			"JWT_ACCESS_SECRET": func(c *Config) { c.JWT.AccessSecret = weak },
			"S3_KEY_SECRET":     func(c *Config) { c.S3.KeySecret = weak },
		} {
			cfg := validConfig()
			set(cfg)
			err := validate(cfg)
			require.ErrorContains(t, err, name, "value %q", weak)
			if weak != "" {
				require.NotContains(t, err.Error(), weak)
			}
		}
	}
}

// Whatever .env.example says, copying it unedited must not give a running app.
func TestValidate_RejectsTheExampleFile(t *testing.T) {
	f, err := os.Open("../../.env.example")
	require.NoError(t, err)
	defer f.Close()
	checked := 0
	for sc := bufio.NewScanner(f); sc.Scan(); {
		name, value, _ := strings.Cut(sc.Text(), "=")
		if name == "JWT_ACCESS_SECRET" || name == "S3_KEY_SECRET" {
			require.Error(t, checkSecret(name, value))
			checked++
		}
	}
	require.Equal(t, 2, checked)
}
