package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	platformconfig "github.com/WenshuaiDev/jl-cloud/shared/platform/config"
	"github.com/WenshuaiDev/jl-cloud/shared/platform/logging"
	platformruntime "github.com/WenshuaiDev/jl-cloud/shared/platform/runtime"
)

var gitCommit = "unknown"

func main() {
	configPath := flag.String("config", "configs/dev.yaml", "service configuration file")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("%s commit=%s\n", os.Args[0], gitCommit)
		return
	}
	var cfg platformconfig.Base
	if err := platformconfig.Load(*configPath, &cfg); err != nil {
		fmt.Fprintf(os.Stderr, "load config: %v\n", err)
		os.Exit(2)
	}

	logger, err := logging.New(os.Stdout, cfg.Service.Name, cfg.Logging.Level, cfg.Logging.Format)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configure logging: %v\n", err)
		os.Exit(2)
	}
	server, err := platformruntime.New(platformruntime.Config{
		ServiceName:     cfg.Service.Name,
		Version:         cfg.Service.Version,
		Listen:          cfg.Admin.Listen,
		ShutdownTimeout: cfg.Admin.ShutdownTimeout.Duration(),
		EnablePprof:     cfg.Admin.EnablePprof,
	}, logger)
	if err != nil {
		logger.Error("create runtime", "error", err)
		os.Exit(1)
	}
	server.SetReady(true)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := server.Run(ctx); err != nil {
		logger.Error("service exited", "error", err)
		os.Exit(1)
	}
}
