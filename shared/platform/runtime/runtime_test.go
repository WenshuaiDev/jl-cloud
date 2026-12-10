package runtime

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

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

func newTestServer(t *testing.T, addr string) *Server {
	t.Helper()
	server, err := New(Config{
		ServiceName:     "test-service",
		Listen:          addr,
		ShutdownTimeout: time.Second,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return server
}

func getStatus(t *testing.T, url string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Close = true
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func TestServerStartReturnsAfterAcceptLoopStartsAndStopsCleanly(t *testing.T) {
	addr := freeTCPAddr(t)
	server := newTestServer(t, addr)

	if err := server.Start(context.Background()); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}
	if status := getStatus(t, fmt.Sprintf("http://%s/healthz", addr)); status != http.StatusOK {
		t.Fatalf("healthz status = %d, want %d", status, http.StatusOK)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := server.Stop(ctx); err != nil {
		t.Fatalf("Stop returned error: %v", err)
	}
	if err := server.Wait(); err != nil {
		t.Fatalf("Wait returned error: %v", err)
	}
}

func TestServerReadyzFollowsReadyFlag(t *testing.T) {
	addr := freeTCPAddr(t)
	server := newTestServer(t, addr)
	if err := server.Start(context.Background()); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}

	if status := getStatus(t, fmt.Sprintf("http://%s/readyz", addr)); status != http.StatusServiceUnavailable {
		t.Fatalf("readyz status before ready = %d, want %d", status, http.StatusServiceUnavailable)
	}
	server.SetReady(true)
	if status := getStatus(t, fmt.Sprintf("http://%s/readyz", addr)); status != http.StatusOK {
		t.Fatalf("readyz status after ready = %d, want %d", status, http.StatusOK)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := server.Stop(ctx); err != nil {
		t.Fatalf("Stop returned error: %v", err)
	}
	if err := server.Wait(); err != nil {
		t.Fatalf("Wait returned error: %v", err)
	}
}

func TestServerStartReturnsListenError(t *testing.T) {
	addr := freeTCPAddr(t)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	server := newTestServer(t, addr)
	if err := server.Start(context.Background()); err == nil {
		t.Fatal("Start accepted an occupied listen address")
	}
}
