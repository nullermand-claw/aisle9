package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type ShowtimesConfig struct {
	BaseURL    string `yaml:"base_url"`
	ZipCode    string `yaml:"zip_code"`
	Date       string `yaml:"date"`
	Limit      int    `yaml:"limit"`
	DelayMinMs int    `yaml:"delay_min_ms"`
	DelayMaxMs int    `yaml:"delay_max_ms"`
}

type Config struct {
	Database  string          `yaml:"database"`
	LogDir    string          `yaml:"log_dir"`
	Showtimes ShowtimesConfig `yaml:"showtimes"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}

	cfg := &Config{
		Database: "db/aisle9.db",
		LogDir:   "logs",
		Showtimes: ShowtimesConfig{
			BaseURL:    "https://www.fandango.com",
			ZipCode:    "10022",
			Limit:      10000,
			DelayMinMs: 500,
			DelayMaxMs: 1000,
		},
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	return cfg, nil
}
