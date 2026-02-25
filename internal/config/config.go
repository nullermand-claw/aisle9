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

type ReservationsConfig struct {
	BaseURL    string `yaml:"base_url"`
	DelayMinMs int    `yaml:"delay_min_ms"`
	DelayMaxMs int    `yaml:"delay_max_ms"`
	TimeoutSec int    `yaml:"timeout_sec"`
	Workers    int    `yaml:"workers"`
}

type TheatersConfig struct {
	BaseURL    string `yaml:"base_url"`
	SitemapURL string `yaml:"sitemap_url"`
	DelayMinMs int    `yaml:"delay_min_ms"`
	DelayMaxMs int    `yaml:"delay_max_ms"`
	TimeoutSec int    `yaml:"timeout_sec"`
	Workers    int    `yaml:"workers"`
}

type Config struct {
	Database     string             `yaml:"database"`
	LogLevel     string             `yaml:"log_level"`
	LogDir       string             `yaml:"log_dir"`
	Showtimes    ShowtimesConfig    `yaml:"showtimes"`
	Reservations ReservationsConfig `yaml:"reservations"`
	Theaters     TheatersConfig     `yaml:"theaters"`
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
		Reservations: ReservationsConfig{
			BaseURL:    "https://www.fandango.com",
			DelayMinMs: 1000,
			DelayMaxMs: 3000,
			TimeoutSec: 30,
			Workers:    1,
		},
		Theaters: TheatersConfig{
			BaseURL:    "https://www.fandango.com",
			DelayMinMs: 1000,
			DelayMaxMs: 3000,
			TimeoutSec: 30,
			Workers:    2,
		},
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	return cfg, nil
}
