// Package config loads/saves non-secret settings for syphocli. Secrets (password and
// cached session) live in the macOS Keychain, not here.
package config

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Config holds non-secret user settings.
type Config struct {
	Server       string `yaml:"server"`                // e.g. https://photos.example.com
	User         string `yaml:"user"`                  // default account name
	DefaultSpace string `yaml:"default_space"`         // "personal" | "shared"
	WebAPIRoot   string `yaml:"webapi_root,omitempty"` // override WebAPI base path (default /webapi/)
}

// Path returns the config file location (~/.config/syphocli/config.yaml).
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "syphocli", "config.yaml"), nil
}

// Load reads the config, returning a zero-value Config if the file does not exist.
func Load() (Config, error) {
	var cfg Config
	p, err := Path()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// Save writes the config, creating the directory as needed.
func Save(cfg Config) error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}
