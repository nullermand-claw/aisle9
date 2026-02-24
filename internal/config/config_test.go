package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(`
database: db/test.db
log_dir: test_logs
showtimes:
  zip_code: "90210"
  delay_min_ms: 200
`), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Database != "db/test.db" {
		t.Errorf("Database = %q", cfg.Database)
	}
	if cfg.LogDir != "test_logs" {
		t.Errorf("LogDir = %q", cfg.LogDir)
	}
	if cfg.Showtimes.ZipCode != "90210" {
		t.Errorf("ZipCode = %q", cfg.Showtimes.ZipCode)
	}
	if cfg.Showtimes.DelayMinMs != 200 {
		t.Errorf("DelayMinMs = %d", cfg.Showtimes.DelayMinMs)
	}
	// Check defaults
	if cfg.Showtimes.Limit != 10000 {
		t.Errorf("Limit default = %d, want 10000", cfg.Showtimes.Limit)
	}
	if cfg.Showtimes.DelayMaxMs != 1000 {
		t.Errorf("DelayMaxMs default = %d, want 1000", cfg.Showtimes.DelayMaxMs)
	}
}

func TestLoadDefaults(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Database != "db/aisle9.db" {
		t.Errorf("default Database = %q", cfg.Database)
	}
	if cfg.Showtimes.BaseURL != "https://www.fandango.com" {
		t.Errorf("default BaseURL = %q", cfg.Showtimes.BaseURL)
	}
}
