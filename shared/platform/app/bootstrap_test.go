package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	platformconfig "github.com/WenshuaiDev/jl-cloud/shared/platform/config"
	platformlogging "github.com/WenshuaiDev/jl-cloud/shared/platform/logging"
)

type bootstrapTestConfig struct {
	Logging bootstrapTestLoggingConfig `yaml:"logging"`
	Admin   bootstrapTestAdminConfig   `yaml:"admin"`
}

type bootstrapTestLoggingConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

type bootstrapTestAdminConfig struct {
	Listen          string                  `yaml:"listen"`
	ShutdownTimeout platformconfig.Duration `yaml:"shutdown_timeout"`
	EnablePprof     bool                    `yaml:"enable_pprof"`
}

func defaultBootstrapTestConfig() *bootstrapTestConfig {
	return &bootstrapTestConfig{
		Logging: bootstrapTestLoggingConfig{
			Level:  "info",
			Format: "json",
		},
		Admin: bootstrapTestAdminConfig{
			Listen:          "127.0.0.1:0",
			ShutdownTimeout: platformconfig.Duration(200 * time.Millisecond),
		},
	}
}

func (c *bootstrapTestConfig) Validate() error {
	return errors.Join(
		platformlogging.Validate(c.Logging.Level, c.Logging.Format),
		platformconfig.ValidateListenAddress("admin.listen", c.Admin.Listen),
		platformconfig.ValidatePositiveDuration("admin.shutdown_timeout", c.Admin.ShutdownTimeout),
	)
}

func (c *bootstrapTestConfig) Runtime() RuntimeConfig {
	return RuntimeConfig{
		LogLevel:             c.Logging.Level,
		LogFormat:            c.Logging.Format,
		AdminListen:          c.Admin.Listen,
		AdminShutdownTimeout: c.Admin.ShutdownTimeout.Duration(),
		AdminEnablePprof:     c.Admin.EnablePprof,
	}
}

func bootstrapTestDefinition() Definition[bootstrapTestConfig] {
	return Definition[bootstrapTestConfig]{
		ServiceName: "test-service",
		NewConfig:   defaultBootstrapTestConfig,
		Runtime:     (*bootstrapTestConfig).Runtime,
	}
}

func writeBootstrapConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newBootstrapInput(t *testing.T, configContent string, assemble Assembler[bootstrapTestConfig]) bootstrapInput[bootstrapTestConfig] {
	t.Helper()
	return bootstrapInput[bootstrapTestConfig]{
		Args:       []string{"test-service", "-config", writeBootstrapConfig(t, configContent)},
		Stdout:     io.Discard,
		Stderr:     io.Discard,
		Build:      BuildInfo{Version: "test-version", GitCommit: "test-commit"},
		Definition: bootstrapTestDefinition(),
		Assembler:  assemble,
	}
}

func TestParseCLIPrintsVersion(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	_, code, done := parseCLI(
		[]string{"test-service", "-version"},
		&stdout,
		&stderr,
		BuildInfo{Version: "1.2.3", GitCommit: "abc123"},
	)

	if !done {
		t.Fatal("parseCLI did not finish after -version")
	}
	if code != exitSuccess {
		t.Fatalf("exit code = %d, want %d", code, exitSuccess)
	}
	want := "test-service version=1.2.3 commit=abc123\n"
	if stdout.String() != want {
		t.Fatalf("version output = %q, want %q", stdout.String(), want)
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected stderr output %q", stderr.String())
	}
}

func TestParseCLIRequiresConfig(t *testing.T) {
	var stderr bytes.Buffer

	_, code, done := parseCLI([]string{"test-service"}, io.Discard, &stderr, BuildInfo{})

	if !done {
		t.Fatal("parseCLI did not finish without -config")
	}
	if code != exitConfigFailure {
		t.Fatalf("exit code = %d, want %d", code, exitConfigFailure)
	}
	if stderr.String() != "missing required -config flag\n" {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestParseCLIRejectsUnknownFlag(t *testing.T) {
	var stderr bytes.Buffer

	_, code, done := parseCLI([]string{"test-service", "-unknown"}, io.Discard, &stderr, BuildInfo{})

	if !done {
		t.Fatal("parseCLI did not finish for an unknown flag")
	}
	if code != exitConfigFailure {
		t.Fatalf("exit code = %d, want %d", code, exitConfigFailure)
	}
	if !strings.Contains(stderr.String(), "flag provided but not defined: -unknown") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestParseCLITreatsHelpAsSuccess(t *testing.T) {
	var stderr bytes.Buffer

	_, code, done := parseCLI([]string{"test-service", "-h"}, io.Discard, &stderr, BuildInfo{})

	if !done {
		t.Fatal("parseCLI did not finish for -h")
	}
	if code != exitSuccess {
		t.Fatalf("exit code = %d, want %d", code, exitSuccess)
	}
	if !strings.Contains(stderr.String(), "Usage of test-service") {
		t.Fatalf("stderr = %q, want usage output", stderr.String())
	}
}

func TestLoadServiceConfigMapsRuntimeConfig(t *testing.T) {
	path := writeBootstrapConfig(t, "logging:\n  level: debug\n  format: text\nadmin:\n  shutdown_timeout: 100ms\n  enable_pprof: true\n")

	cfg, runtimeCfg, bootstrapErr := loadServiceConfig(bootstrapTestDefinition(), path)

	if bootstrapErr != nil {
		t.Fatalf("loadServiceConfig returned error: %v", bootstrapErr.err)
	}
	if cfg.Logging.Level != "debug" || cfg.Logging.Format != "text" {
		t.Fatalf("unexpected logging config %+v", cfg.Logging)
	}
	if cfg.Admin.Listen != "127.0.0.1:0" {
		t.Fatalf("admin listen = %q, want preserved default", cfg.Admin.Listen)
	}
	if runtimeCfg.LogLevel != "debug" || runtimeCfg.LogFormat != "text" {
		t.Fatalf("unexpected runtime logging config %+v", runtimeCfg)
	}
	if runtimeCfg.AdminShutdownTimeout != 100*time.Millisecond {
		t.Fatalf("shutdown timeout = %v, want 100ms", runtimeCfg.AdminShutdownTimeout)
	}
	if !runtimeCfg.AdminEnablePprof {
		t.Fatal("runtime config did not enable pprof")
	}
}

func TestLoadServiceConfigClassifiesInvalidDefinitionAsRuntimeFailure(t *testing.T) {
	definition := bootstrapTestDefinition()
	definition.ServiceName = ""

	_, _, bootstrapErr := loadServiceConfig(definition, "unused.yaml")

	if bootstrapErr == nil {
		t.Fatal("loadServiceConfig accepted an invalid definition")
	}
	if bootstrapErr.code != exitRuntimeFailure {
		t.Fatalf("exit code = %d, want %d", bootstrapErr.code, exitRuntimeFailure)
	}
}

func TestLoadServiceConfigClassifiesLoadFailureAsConfigFailure(t *testing.T) {
	_, _, bootstrapErr := loadServiceConfig(bootstrapTestDefinition(), filepath.Join(t.TempDir(), "missing.yaml"))

	if bootstrapErr == nil {
		t.Fatal("loadServiceConfig accepted a missing config file")
	}
	if bootstrapErr.code != exitConfigFailure {
		t.Fatalf("exit code = %d, want %d", bootstrapErr.code, exitConfigFailure)
	}
}

func TestRunBootstrapAssemblesAndStopsCleanlyOnCancel(t *testing.T) {
	log := &eventLog{}
	component := newFakeService("component", log)
	var gotCfg *bootstrapTestConfig
	var gotDeps Deps
	assemble := func(_ context.Context, cfg *bootstrapTestConfig, deps Deps) ([]Component, error) {
		gotCfg = cfg
		gotDeps = deps
		return []Component{Named("component", component)}, nil
	}
	input := newBootstrapInput(t, "", assemble)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- runBootstrap(ctx, input) }()

	waitStarted(t, component)
	cancel()

	select {
	case code := <-done:
		if code != exitSuccess {
			t.Fatalf("exit code = %d, want %d", code, exitSuccess)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("runBootstrap did not return after cancel")
	}

	if gotCfg == nil {
		t.Fatal("assembler did not receive loaded config")
	}
	if gotCfg.Admin.Listen != "127.0.0.1:0" {
		t.Fatalf("assembler config admin listen = %q", gotCfg.Admin.Listen)
	}
	if gotDeps.Logger == nil {
		t.Fatal("assembler did not receive logger")
	}
	if gotDeps.Registry == nil {
		t.Fatal("assembler did not receive metrics registry")
	}
	if gotDeps.Build != input.Build {
		t.Fatalf("assembler build info = %+v, want %+v", gotDeps.Build, input.Build)
	}
	select {
	case <-component.stopCh:
	default:
		t.Fatal("component was not stopped")
	}
}

func TestRunBootstrapReportsAssemblerFailureAsRuntimeFailure(t *testing.T) {
	boom := errors.New("assemble boom")
	input := newBootstrapInput(t, "", func(context.Context, *bootstrapTestConfig, Deps) ([]Component, error) {
		return nil, boom
	})
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	input.Stdout = &stdout
	input.Stderr = &stderr

	code := runBootstrap(context.Background(), input)

	if code != exitRuntimeFailure {
		t.Fatalf("exit code = %d, want %d", code, exitRuntimeFailure)
	}
	if !strings.Contains(stdout.String(), "assemble service") || !strings.Contains(stdout.String(), "assemble boom") {
		t.Fatalf("stdout = %q, want assembler error log", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected stderr output %q", stderr.String())
	}
}

func TestRunBootstrapReportsConfigFailureBeforeLoggerStarts(t *testing.T) {
	input := newBootstrapInput(t, "unknown: true\n", nil)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	input.Stdout = &stdout
	input.Stderr = &stderr

	code := runBootstrap(context.Background(), input)

	if code != exitConfigFailure {
		t.Fatalf("exit code = %d, want %d", code, exitConfigFailure)
	}
	if !strings.Contains(stderr.String(), "load config") {
		t.Fatalf("stderr = %q, want config error", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("unexpected stdout output %q", stdout.String())
	}
}
