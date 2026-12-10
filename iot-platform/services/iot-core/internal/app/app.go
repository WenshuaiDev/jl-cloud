// Package app assembles the iot-core service components with manual
// dependency injection, keeping the cmd entrypoint thin.
package app

import (
	"context"
	"fmt"
	"net"
	"time"

	controlv1 "github.com/WenshuaiDev/jl-cloud/iot-platform/controlapi/gen/go/iot/control/v1"
	"github.com/WenshuaiDev/jl-cloud/iot-platform/services/iot-core/internal/serverinfo"
	platformapp "github.com/WenshuaiDev/jl-cloud/shared/platform/app"
	"github.com/WenshuaiDev/jl-cloud/shared/platform/httpkit"
	"github.com/WenshuaiDev/jl-cloud/shared/platform/netkit"
	kratosgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
)

func Assemble(_ context.Context, cfg *Config, deps platformapp.Deps) ([]platformapp.Component, error) {
	svc := serverinfo.New(serviceName, deps.Build.Version, deps.Build.GitCommit, time.Now())

	httpProbe, err := listenProbe(cfg.Kratos.HTTPListen)
	if err != nil {
		return nil, fmt.Errorf("prebind kratos HTTP listener: %w", err)
	}
	httpSrv := kratoshttp.NewServer(
		kratoshttp.Address(cfg.Kratos.HTTPListen),
		kratoshttp.Listener(httpProbe),
		kratoshttp.ErrorEncoder(httpkit.ErrorEncoder),
	)
	controlv1.RegisterServiceInfoServiceHTTPServer(httpSrv, svc)
	if _, err := httpSrv.Endpoint(); err != nil {
		_ = httpProbe.Close()
		return nil, fmt.Errorf("resolve kratos HTTP endpoint: %w", err)
	}

	grpcProbe, err := listenProbe(cfg.Kratos.GRPCListen)
	if err != nil {
		_ = httpProbe.Close()
		return nil, fmt.Errorf("prebind kratos gRPC listener: %w", err)
	}
	grpcSrv := kratosgrpc.NewServer(
		kratosgrpc.Address(cfg.Kratos.GRPCListen),
		kratosgrpc.Listener(grpcProbe),
	)
	controlv1.RegisterServiceInfoServiceServer(grpcSrv, svc)
	if _, err := grpcSrv.Endpoint(); err != nil {
		_ = httpProbe.Close()
		_ = grpcProbe.Close()
		return nil, fmt.Errorf("resolve kratos gRPC endpoint: %w", err)
	}

	return []platformapp.Component{
		platformapp.Named("kratos-http", platformapp.NewBlockingAdapter(httpSrv, httpProbe.Ready())),
		platformapp.Named("kratos-grpc", platformapp.NewBlockingAdapter(grpcSrv, grpcProbe.Ready())),
	}, nil
}

func listenProbe(address string) (*netkit.ListenerProbe, error) {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	return netkit.NewListenerProbe(listener), nil
}
