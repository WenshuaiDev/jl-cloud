package serverinfo

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	controlv1 "github.com/WenshuaiDev/jl-cloud/iot-platform/controlapi/gen/go/iot/control/v1"
	"github.com/WenshuaiDev/jl-cloud/shared/platform/httpkit"
	kratosgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func startServer(t *testing.T, srv interface {
	Start(context.Context) error
	Stop(context.Context) error
}) {
	t.Helper()
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Start(context.Background()) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := srv.Stop(ctx); err != nil {
			t.Errorf("stop server: %v", err)
		}
		if err := <-errCh; err != nil {
			t.Errorf("server exited with error: %v", err)
		}
	})
}

func TestServiceInfoHTTPAndGRPC(t *testing.T) {
	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	svc := New("iot-core", "dev", "test-commit", started)

	httpLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	httpSrv := kratoshttp.NewServer(
		kratoshttp.Listener(httpLis),
		kratoshttp.ErrorEncoder(httpkit.ErrorEncoder),
	)
	controlv1.RegisterServiceInfoServiceHTTPServer(httpSrv, svc)
	startServer(t, httpSrv)

	grpcLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	grpcSrv := kratosgrpc.NewServer(kratosgrpc.Listener(grpcLis))
	controlv1.RegisterServiceInfoServiceServer(grpcSrv, svc)
	startServer(t, grpcSrv)

	deadline := time.Now().Add(2 * time.Second)
	var body []byte
	for {
		resp, err := http.Get(fmt.Sprintf("http://%s/internal/iot/v1/service-info", httpLis.Addr()))
		if err == nil {
			body, err = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if err == nil && resp.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("HTTP service did not become ready: %v body=%s", err, body)
		}
		time.Sleep(10 * time.Millisecond)
	}
	var httpPayload map[string]any
	if err := json.Unmarshal(body, &httpPayload); err != nil {
		t.Fatalf("invalid HTTP JSON %q: %v", body, err)
	}
	if httpPayload["serviceName"] != "iot-core" || httpPayload["serviceVersion"] != "dev" {
		t.Fatalf("unexpected HTTP payload %v", httpPayload)
	}

	conn, err := grpc.NewClient(grpcLis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	grpcResp, err := controlv1.NewServiceInfoServiceClient(conn).GetServiceInfo(ctx, &controlv1.GetServiceInfoRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if grpcResp.GetServiceName() != "iot-core" || grpcResp.GetGitCommit() != "test-commit" || grpcResp.GetStartedAt().AsTime().Unix() != started.Unix() {
		t.Fatalf("unexpected gRPC response %+v", grpcResp)
	}
}
