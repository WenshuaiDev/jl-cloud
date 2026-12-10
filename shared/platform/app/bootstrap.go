package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	platformconfig "github.com/WenshuaiDev/jl-cloud/shared/platform/config"
	"github.com/WenshuaiDev/jl-cloud/shared/platform/logging"
	"github.com/WenshuaiDev/jl-cloud/shared/platform/runtime"
	"github.com/prometheus/client_golang/prometheus"
)

const (
	exitSuccess        = 0
	exitRuntimeFailure = 1
	exitConfigFailure  = 2
)

// BuildInfo carries build-time metadata injected by the main package.
type BuildInfo struct {
	Version   string
	GitCommit string
}

// Deps are the platform-provided dependencies available to assemblers.
type Deps struct {
	Logger   *slog.Logger
	Build    BuildInfo
	Registry *prometheus.Registry
}

// Assembler wires service-specific components together manually. It must
// clean up anything it partially built when returning an error. Components
// start in slice order and stop in reverse order.
type Assembler[C any] func(ctx context.Context, cfg *C, deps Deps) ([]Component, error)

// RuntimeConfig is the operational input required by the platform bootstrap.
// It is not a configuration-file schema; each service owns the schema that
// produces these values.
type RuntimeConfig struct {
	LogLevel             string
	LogFormat            string
	AdminListen          string
	AdminShutdownTimeout time.Duration
	AdminEnablePprof     bool
}

// Definition describes how the platform bootstrap loads and interprets one
// service's configuration without owning that service's configuration schema.
type Definition[C any] struct {
	ServiceName string
	NewConfig   func() *C
	Runtime     func(*C) RuntimeConfig
}

func (d Definition[C]) validate() error {
	if d.ServiceName == "" {
		return fmt.Errorf("service name is required")
	}
	if d.NewConfig == nil {
		return fmt.Errorf("new config function is required")
	}
	if d.Runtime == nil {
		return fmt.Errorf("runtime config function is required")
	}
	return nil
}

type bootstrapInput[C any] struct {
	Args       []string
	Stdout     io.Writer
	Stderr     io.Writer
	Build      BuildInfo
	Definition Definition[C]
	Assembler  Assembler[C]
}

type bootstrapError struct {
	code      int
	operation string
	err       error
}

func newBootstrapError(code int, operation string, err error) *bootstrapError {
	return &bootstrapError{code: code, operation: operation, err: err}
}

func reportBootstrapError(stderr io.Writer, logger *slog.Logger, bootstrapErr *bootstrapError) int {
	if logger != nil {
		logger.Error(bootstrapErr.operation, "error", bootstrapErr.err)
	} else {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", bootstrapErr.operation, bootstrapErr.err)
	}
	return bootstrapErr.code
}

// Main is the standard service entrypoint. It adapts process arguments,
// standard streams, and operating-system signals into the service bootstrap
// pipeline. The pipeline loads the service-owned configuration once, builds
// the platform runtime, invokes the assembler, and supervises the resulting
// components until shutdown or a component failure.
//
// The returned exit code follows the service convention: 0 clean exit or
// -version, 1 runtime failure, 2 configuration failure. Services call it as:
//
//	func main() {
//		os.Exit(platformapp.Main[serviceapp.Config](
//			platformapp.BuildInfo{Version: version, GitCommit: gitCommit},
//			serviceapp.Definition,
//			serviceapp.Assemble,
//		))
//	}
func Main[C any](build BuildInfo, definition Definition[C], assemble Assembler[C]) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return runBootstrap(ctx, bootstrapInput[C]{
		Args:       os.Args,
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
		Build:      build,
		Definition: definition,
		Assembler:  assemble,
	})
}

func runBootstrap[C any](ctx context.Context, in bootstrapInput[C]) int {
	cli, code, done := parseCLI(in.Args, in.Stdout, in.Stderr, in.Build)
	if done {
		return code
	}

	cfg, runtimeCfg, bootstrapErr := loadServiceConfig(in.Definition, cli.configPath)
	if bootstrapErr != nil {
		return reportBootstrapError(in.Stderr, nil, bootstrapErr)
	}

	logger, bootstrapErr := buildLogger(in.Stdout, in.Definition.ServiceName, runtimeCfg)
	if bootstrapErr != nil {
		return reportBootstrapError(in.Stderr, nil, bootstrapErr)
	}

	admin, bootstrapErr := buildAdminRuntime(in.Definition.ServiceName, in.Build, runtimeCfg, logger)
	if bootstrapErr != nil {
		return reportBootstrapError(in.Stderr, logger, bootstrapErr)
	}

	components, bootstrapErr := assembleComponents(ctx, in.Assembler, cfg, Deps{
		Logger:   logger,
		Build:    in.Build,
		Registry: admin.Registry(),
	})
	if bootstrapErr != nil {
		return reportBootstrapError(in.Stderr, logger, bootstrapErr)
	}

	return runApp(ctx, admin, components, runtimeCfg.AdminShutdownTimeout, logger)
}

func loadServiceConfig[C any](definition Definition[C], path string) (*C, RuntimeConfig, *bootstrapError) {
	if err := definition.validate(); err != nil {
		return nil, RuntimeConfig{}, newBootstrapError(exitRuntimeFailure, "invalid service definition", err)
	}

	cfg := definition.NewConfig()
	if cfg == nil {
		return nil, RuntimeConfig{}, newBootstrapError(
			exitRuntimeFailure,
			"invalid service definition",
			fmt.Errorf("new config function returned nil"),
		)
	}
	if err := platformconfig.Load(path, cfg); err != nil {
		return nil, RuntimeConfig{}, newBootstrapError(exitConfigFailure, "load config", err)
	}
	return cfg, definition.Runtime(cfg), nil
}

func buildLogger(out io.Writer, serviceName string, runtimeCfg RuntimeConfig) (*slog.Logger, *bootstrapError) {
	logger, err := logging.New(out, serviceName, runtimeCfg.LogLevel, runtimeCfg.LogFormat)
	if err != nil {
		return nil, newBootstrapError(exitConfigFailure, "configure logging", err)
	}
	return logger, nil
}

func buildAdminRuntime(serviceName string, build BuildInfo, runtimeCfg RuntimeConfig, logger *slog.Logger) (*runtime.Server, *bootstrapError) {
	admin, err := runtime.New(runtime.Config{
		ServiceName:     serviceName,
		Version:         build.Version,
		Listen:          runtimeCfg.AdminListen,
		ShutdownTimeout: runtimeCfg.AdminShutdownTimeout,
		EnablePprof:     runtimeCfg.AdminEnablePprof,
	}, logger)
	if err != nil {
		return nil, newBootstrapError(exitRuntimeFailure, "create runtime", err)
	}
	return admin, nil
}

func assembleComponents[C any](ctx context.Context, assemble Assembler[C], cfg *C, deps Deps) ([]Component, *bootstrapError) {
	if assemble == nil {
		return nil, nil
	}
	components, err := assemble(ctx, cfg, deps)
	if err != nil {
		return nil, newBootstrapError(exitRuntimeFailure, "assemble service", err)
	}
	return components, nil
}

func runApp(ctx context.Context, admin *runtime.Server, components []Component, shutdownTimeout time.Duration, logger *slog.Logger) int {
	a := New(Config{
		Admin:           admin,
		Components:      components,
		ShutdownTimeout: shutdownTimeout,
	}, logger)
	if err := a.Run(ctx); err != nil {
		logger.Error("service exited", "error", err)
		return exitRuntimeFailure
	}
	return exitSuccess
}
