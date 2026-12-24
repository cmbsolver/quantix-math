package config

import (
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	config := defaultConfig()
	if config.DBPath != "./quantix.duckdb" {
		t.Fatalf("database path = %q, want ./quantix.duckdb", config.DBPath)
	}
}

func TestApplyEnvironment(t *testing.T) {
	t.Setenv("QUANTIX_DB_PATH", "/data/quantix.duckdb")

	config := defaultConfig()
	config.applyEnvironment()
	if config.DBPath != "/data/quantix.duckdb" {
		t.Fatalf("environment did not override database path: %q", config.DBPath)
	}
}
