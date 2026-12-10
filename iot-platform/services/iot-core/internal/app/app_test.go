package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	controlv1 "github.com/WenshuaiDev/jl-cloud/iot-platform/controlapi/gen/go/iot/control/v1"
	platformapp "github.com/WenshuaiDev/jl-cloud/shared/platform/app"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func freeTCPAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return addr
}

func serviceInfoHTTPReady(addr string) error {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://%s/internal/iot/v1/service-info", addr), nil)
	if err != nil {
		return err
	}
	req.Close = true
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP status = %d", resp.StatusCode)
	}
	return nil
}

func serviceInfoGRPCReady(ctx context.Context, client controlv1.ServiceInfoServiceClient) error {
	ctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	_, err := client.GetServiceInfo(ctx, &controlv1.GetServiceInfoRequest{})
	return err
}

func TestAssembledComponentsStartAndStopCleanly(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Kratos.HTTPListen = freeTCPAddr(t)
	cfg.Kratos.GRPCListen = freeTCPAddr(t)

	components, err := Assemble(context.Background(), cfg, platformapp.Deps{
		Logger: testLogger(),
		Build:  platformapp.BuildInfo{Version: "test-version", GitCommit: "test-commit"},
	})
	if err != nil {
		t.Fatalf("Assemble returned error: %v", err)
	}
	if len(components) != 2 {
		t.Fatalf("component count = %d, want 2", len(components))
	}

	supervisor := platformapp.New(platformapp.Config{
		Components:      components,
		ShutdownTimeout: 2 * time.Second,
	}, testLogger())
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() { runDone <- supervisor.Run(ctx) }()

	conn, err := grpc.NewClient(cfg.Kratos.GRPCListen, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	grpcClient := controlv1.NewServiceInfoServiceClient(conn)

	deadline := time.Now().Add(2 * time.Second)
	var httpErr, grpcErr error
	for {
		httpErr = serviceInfoHTTPReady(cfg.Kratos.HTTPListen)
		grpcErr = serviceInfoGRPCReady(context.Background(), grpcClient)
		if httpErr == nil && grpcErr == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("services did not become ready: http=%v grpc=%v", httpErr, grpcErr)
		}
		time.Sleep(10 * time.Millisecond)
	}

	cancel()
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("Run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("supervisor did not stop")
	}
}

func TestAssembleRejectsOccupiedHTTPListenAddress(t *testing.T) {
	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = blocker.Close() }()

	cfg := DefaultConfig()
	cfg.Kratos.HTTPListen = blocker.Addr().String()
	cfg.Kratos.GRPCListen = freeTCPAddr(t)
	if _, err := Assemble(context.Background(), cfg, platformapp.Deps{Logger: testLogger()}); err == nil {
		t.Fatal("Assemble accepted an occupied HTTP listen address")
	}
}
