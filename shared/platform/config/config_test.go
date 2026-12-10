package config

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type defaultsTestConfig struct {
	Enabled bool     `yaml:"enabled"`
	Name    string   `yaml:"name"`
	Timeout Duration `yaml:"timeout"`
	Count   int      `yaml:"count"`
}

type nestedDefaultsTestConfig struct {
	Logging nestedDefaultsTestLogging `yaml:"logging"`
}

type nestedDefaultsTestLogging struct {
	Level   string `yaml:"level"`
	Format  string `yaml:"format"`
	Enabled bool   `yaml:"enabled"`
}

type envTestConfig struct {
	Name    string   `yaml:"name" env:"JL_CONFIG_TEST_NAME"`
	Timeout Duration `yaml:"timeout" env:"JL_CONFIG_TEST_TIMEOUT"`
	Brokers []string `yaml:"brokers" env:"JL_CONFIG_TEST_BROKERS"`
	Debug   bool     `yaml:"debug" env:"JL_CONFIG_TEST_DEBUG"`
}

type invalidEnvTestConfig struct {
	Workers int `yaml:"workers" env:"JL_CONFIG_TEST_WORKERS"`
}

type pointerSectionTestConfig struct {
	Section *pointerSectionTestSection `yaml:"section"`
}

type pointerSectionTestSection struct {
	Name string `yaml:"name" env:"JL_CONFIG_TEST_POINTER_SECTION_NAME"`
}

var errRequiredTestValue = errors.New("required is required")

type validatingTestConfig struct {
	Required string `yaml:"required"`
}

func (c *validatingTestConfig) Validate() error {
	if c.Required == "" {
		return errRequiredTestValue
	}
	return nil
}

func writeTestConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadMergesYAMLIntoDefaults(t *testing.T) {
	cfg := defaultsTestConfig{
		Enabled: true,
		Name:    "default",
		Timeout: Duration(5 * time.Second),
		Count:   5,
	}
	path := writeTestConfig(t, "enabled: false\ntimeout: 100ms\ncount: 0\n")

	if err := Load(path, &cfg); err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.Enabled {
		t.Fatal("explicit false did not override default true")
	}
	if cfg.Name != "default" {
		t.Fatalf("Name = %q, want default", cfg.Name)
	}
	if cfg.Timeout.Duration() != 100*time.Millisecond {
		t.Fatalf("Timeout = %v, want 100ms", cfg.Timeout.Duration())
	}
	if cfg.Count != 0 {
		t.Fatalf("Count = %d, want explicit zero", cfg.Count)
	}
}

func TestLoadPreservesNestedDefaultsForAbsentFields(t *testing.T) {
	cfg := nestedDefaultsTestConfig{
		Logging: nestedDefaultsTestLogging{
			Level:   "info",
			Format:  "json",
			Enabled: true,
		},
	}
	path := writeTestConfig(t, "logging:\n  format: text\n  enabled: false\n")

	if err := Load(path, &cfg); err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.Logging.Level != "info" {
		t.Fatalf("Level = %q, want preserved default", cfg.Logging.Level)
	}
	if cfg.Logging.Format != "text" {
		t.Fatalf("Format = %q, want yaml override", cfg.Logging.Format)
	}
	if cfg.Logging.Enabled {
		t.Fatal("explicit false did not override nested default true")
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	var cfg struct {
		Known string `yaml:"known"`
	}
	path := writeTestConfig(t, "unknown: true\n")

	err := Load(path, &cfg)
	if err == nil {
		t.Fatal("Load accepted an unknown field")
	}
	if !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("error %q does not identify the unknown field", err)
	}
}

func TestLoadAppliesExplicitEnvironmentOverrides(t *testing.T) {
	t.Setenv("JL_CONFIG_TEST_NAME", "env-name")
	t.Setenv("JL_CONFIG_TEST_TIMEOUT", "250ms")
	t.Setenv("JL_CONFIG_TEST_BROKERS", "kafka-a:9092, kafka-b:9092")
	t.Setenv("JL_CONFIG_TEST_DEBUG", "true")
	cfg := envTestConfig{}
	path := writeTestConfig(t, "name: file-name\ntimeout: 1s\nbrokers: [file:9092]\ndebug: false\n")

	if err := Load(path, &cfg); err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.Name != "env-name" {
		t.Fatalf("Name = %q, want env override", cfg.Name)
	}
	if cfg.Timeout.Duration() != 250*time.Millisecond {
		t.Fatalf("Timeout = %v, want 250ms", cfg.Timeout.Duration())
	}
	if !slices.Equal(cfg.Brokers, []string{"kafka-a:9092", "kafka-b:9092"}) {
		t.Fatalf("Brokers = %v", cfg.Brokers)
	}
	if !cfg.Debug {
		t.Fatal("Debug env override was not applied")
	}
}

func TestEnvironmentParseErrorOmitsRawValue(t *testing.T) {
	t.Setenv("JL_CONFIG_TEST_WORKERS", "not-an-integer")
	var cfg invalidEnvTestConfig
	path := writeTestConfig(t, "workers: 4\n")

	err := Load(path, &cfg)
	if err == nil {
		t.Fatal("Load accepted an invalid integer environment override")
	}
	if !strings.Contains(err.Error(), "workers") || !strings.Contains(err.Error(), "JL_CONFIG_TEST_WORKERS") {
		t.Fatalf("error %q does not identify field and environment variable", err)
	}
	if strings.Contains(err.Error(), "not-an-integer") {
		t.Fatalf("error %q leaks the raw environment value", err)
	}
}

func TestEnvironmentOverrideAllocatesNilStructSection(t *testing.T) {
	t.Setenv("JL_CONFIG_TEST_POINTER_SECTION_NAME", "from-env")
	var cfg pointerSectionTestConfig
	path := writeTestConfig(t, "")

	if err := Load(path, &cfg); err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.Section == nil {
		t.Fatal("environment override did not allocate nil section")
	}
	if cfg.Section.Name != "from-env" {
		t.Fatalf("Section.Name = %q", cfg.Section.Name)
	}
}

func TestLoadInvokesValidator(t *testing.T) {
	var cfg validatingTestConfig
	path := writeTestConfig(t, "")

	err := Load(path, &cfg)
	if !errors.Is(err, errRequiredTestValue) {
		t.Fatalf("Load error = %v, want wrapped validation error", err)
	}
}

func TestLoadRejectsMultipleDocuments(t *testing.T) {
	var cfg map[string]any
	path := writeTestConfig(t, "first: 1\n---\nsecond: 2\n")

	err := Load(path, &cfg)
	if err == nil || !strings.Contains(err.Error(), "multiple YAML documents") {
		t.Fatalf("Load error = %v, want multiple document rejection", err)
	}
}

func TestValidateListenAddress(t *testing.T) {
	for _, value := range []string{"127.0.0.1:8080", ":8080", "localhost:8080"} {
		if err := ValidateListenAddress("test.listen", value); err != nil {
			t.Fatalf("ValidateListenAddress(%q) returned error: %v", value, err)
		}
	}
	for _, value := range []string{"", "127.0.0.1", "127.0.0.1:"} {
		if err := ValidateListenAddress("test.listen", value); err == nil {
			t.Fatalf("ValidateListenAddress(%q) accepted invalid address", value)
		}
	}
}
