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
	if cfg.Admin.Listen != "127.0.0.1:18082" {
		t.Fatalf("admin listen = %q", cfg.Admin.Listen)
	}
	if cfg.Kratos.HTTPListen != "127.0.0.1:18182" || cfg.Kratos.GRPCListen != "127.0.0.1:18183" {
		t.Fatalf("unexpected kratos config %+v", cfg.Kratos)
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
	t.Setenv("IOT_CORE_ADMIN_LISTEN", "127.0.0.1:0")
	t.Setenv("IOT_CORE_LOG_LEVEL", "debug")
	t.Setenv("IOT_CORE_ADMIN_ENABLE_PPROF", "false")
	t.Setenv("IOT_CORE_KRATOS_HTTP_LISTEN", "127.0.0.1:18000")
	t.Setenv("IOT_CORE_KRATOS_GRPC_LISTEN", "127.0.0.1:18001")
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
	if cfg.Kratos.HTTPListen != "127.0.0.1:18000" || cfg.Kratos.GRPCListen != "127.0.0.1:18001" {
		t.Fatalf("unexpected kratos config %+v", cfg.Kratos)
	}
}

func TestValidateRejectsMissingListenAddresses(t *testing.T) {
	cfg := DefaultConfig()
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate accepted missing listen addresses")
	}
}
