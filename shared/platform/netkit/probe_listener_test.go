package netkit

import (
	"net"
	"testing"
	"time"
)

func TestListenerProbeReadyWhenAcceptLoopStarts(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	probe := NewListenerProbe(listener)
	defer func() { _ = probe.Close() }()

	select {
	case <-probe.Ready():
		t.Fatal("ready closed before Accept was called")
	default:
	}

	acceptDone := make(chan error, 1)
	go func() {
		conn, err := probe.Accept()
		if err == nil {
			_ = conn.Close()
		}
		acceptDone <- err
	}()

	select {
	case <-probe.Ready():
	case <-time.After(time.Second):
		t.Fatal("ready did not close after Accept was called")
	}

	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	if err := <-acceptDone; err != nil {
		t.Fatalf("Accept returned error: %v", err)
	}
}
