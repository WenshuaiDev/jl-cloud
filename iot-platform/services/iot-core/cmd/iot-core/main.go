package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	controlv1 "github.com/WenshuaiDev/jl-cloud/iot-platform/controlapi/gen/go/iot/control/v1"
	"github.com/WenshuaiDev/jl-cloud/iot-platform/services/iot-core/internal/serverinfo"
	platformconfig "github.com/WenshuaiDev/jl-cloud/shared/platform/config"
	"github.com/WenshuaiDev/jl-cloud/shared/platform/logging"
	platformruntime "github.com/WenshuaiDev/jl-cloud/shared/platform/runtime"
	"github.com/WenshuaiDev/jl-cloud/shared/platform/httpkit"
	kratosgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
)

var gitCommit = "unknown"

type config struct {
	platformconfig.Base `yaml:",inline"`
	Kratos              struct {
		HTTPListen string `yaml:"http_listen"`
		GRPCListen string `yaml:"grpc_listen"`
	} `yaml:"kratos"`
}

type stoppable interface {
	Start(context.Context) error
	Stop(context.Context) error
}

func main() {
	configPath := flag.String("config", "configs/dev.yaml", "service configuration file")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("%s commit=%s\n", os.Args[0], gitCommit)
		return
	}
	var cfg config
	if err := platformconfig.Load(*configPath, &cfg); err != nil {
		fmt.Fprintf(os.Stderr, "load config: %v\n", err)
		os.Exit(2)
	}
	logger, err := logging.New(os.Stdout, cfg.Service.Name, cfg.Logging.Level, cfg.Logging.Format)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configure logging: %v\n", err)
		os.Exit(2)
	}

	admin, err := platformruntime.New(platformruntime.Config{
		ServiceName: cfg.Service.Name, Version: cfg.Service.Version, Listen: cfg.Admin.Listen,
		ShutdownTimeout: cfg.Admin.ShutdownTimeout.Duration(), EnablePprof: cfg.Admin.EnablePprof,
	}, logger)
	if err != nil {
		logger.Error("create runtime", "error", err)
		os.Exit(1)
	}
	admin.SetReady(true)

	svc := serverinfo.New(cfg.Service.Name, cfg.Service.Version, gitCommit, time.Now())
	httpSrv := kratoshttp.NewServer(
		kratoshttp.Address(cfg.Kratos.HTTPListen),
		kratoshttp.ErrorEncoder(httpkit.ErrorEncoder),
	)
	controlv1.RegisterServiceInfoServiceHTTPServer(httpSrv, svc)
	grpcSrv := kratosgrpc.NewServer(kratosgrpc.Address(cfg.Kratos.GRPCListen))
	controlv1.RegisterServiceInfoServiceServer(grpcSrv, svc)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 3)
	go func() { errCh <- admin.Run(ctx) }()
	go func() { errCh <- httpSrv.Start(ctx) }()
	go func() { errCh <- grpcSrv.Start(ctx) }()

	var runErr error
	select {
	case err := <-errCh:
		runErr = err
		stop()
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Admin.ShutdownTimeout.Duration())
	for _, srv := range []stoppable{httpSrv, grpcSrv} {
		if err := srv.Stop(shutdownCtx); err != nil && runErr == nil {
			runErr = err
		}
	}
	cancel()
	if runErr != nil {
		logger.Error("service exited", "error", runErr)
		os.Exit(1)
	}
}
