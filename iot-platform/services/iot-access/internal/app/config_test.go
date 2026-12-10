package app

import (
	"testing"
	"time"

	platformconfig "github.com/WenshuaiDev/jl-cloud/shared/platform/config"
)

func TestDevConfigLoads(t *testing.T) {
	cfg := DefaultConfig()
	if err := platformconfig.Load("../../configs/dev.yaml", cfg); err != nil {
		t.Fatalf("load dev config: %v", err)
	}
	if cfg.Admin.Listen != "127.0.0.1:18081" {
		t.Fatalf("admin listen = %q", cfg.Admin.Listen)
	}
	runtimeCfg := cfg.Runtime()
	if runtimeCfg.LogLevel != "info" || runtimeCfg.LogFormat != "json" {
		t.Fatalf("unexpected logging runtime config %+v", runtimeCfg)
	}
	if runtimeCfg.AdminShutdownTimeout != 5*time.Second {
		t.Fatalf("admin shutdown timeout = %v", runtimeCfg.AdminShutdownTimeout)
	}
	if !runtimeCfg.AdminEnablePprof {
		t.Fatal("dev config did not enable pprof")
	}
}

func TestEnvironmentOverridesDevConfig(t *testing.T) {
	t.Setenv("IOT_ACCESS_ADMIN_LISTEN", "127.0.0.1:0")
	t.Setenv("IOT_ACCESS_LOG_LEVEL", "debug")
	t.Setenv("IOT_ACCESS_ADMIN_ENABLE_PPROF", "false")
	cfg := DefaultConfig()

	if err := platformconfig.Load("../../configs/dev.yaml", cfg); err != nil {
		t.Fatalf("load dev config: %v", err)
	}
	if cfg.Admin.Listen != "127.0.0.1:0" {
		t.Fatalf("admin listen = %q", cfg.Admin.Listen)
	}
	if cfg.Logging.Level != "debug" {
		t.Fatalf("log level = %q", cfg.Logging.Level)
	}
	if cfg.Admin.EnablePprof {
		t.Fatal("pprof env override did not disable pprof")
	}
}
