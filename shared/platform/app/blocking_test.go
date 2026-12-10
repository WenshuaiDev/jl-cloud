package app

import (
	"context"
	"errors"
	"testing"
	"time"
)

type blockingFuncs struct {
	start func(context.Context) error
	stop  func(context.Context) error
}

func (f blockingFuncs) Start(ctx context.Context) error { return f.start(ctx) }

func (f blockingFuncs) Stop(ctx context.Context) error { return f.stop(ctx) }

func newBlockingFuncs(start, stop func(context.Context) error) blockingFuncs {
	return blockingFuncs{start: start, stop: stop}
}

func TestBlockingAdapterStartWaitsForObservableReadiness(t *testing.T) {
	ready := make(chan struct{})
	startEntered := make(chan struct{})
	startRelease := make(chan struct{})
	start := func(context.Context) error {
		close(startEntered)
		<-startRelease
		return nil
	}
	stop := func(context.Context) error { return nil }
	adapter := NewBlockingAdapter(newBlockingFuncs(start, stop), ready)

	startDone := make(chan error, 1)
	go func() { startDone <- adapter.Start(context.Background()) }()
	select {
	case <-startEntered:
	case <-time.After(time.Second):
		t.Fatal("blocking start function was not invoked")
	}

	select {
	case err := <-startDone:
		t.Fatalf("Start returned before readiness: %v", err)
	case <-time.After(20 * time.Millisecond):
	}

	close(ready)
	select {
	case err := <-startDone:
		if err != nil {
			t.Fatalf("Start returned error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Start did not return after readiness")
	}
	close(startRelease)
	if err := adapter.Wait(); err != nil {
		t.Fatalf("Wait returned error: %v", err)
	}
}

func TestBlockingAdapterReturnsStartupError(t *testing.T) {
	boom := errors.New("start boom")
	ready := make(chan struct{})
	adapter := NewBlockingAdapter(
		newBlockingFuncs(
			func(context.Context) error { return boom },
			func(context.Context) error { return nil },
		),
		ready,
	)

	err := adapter.Start(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("Start error = %v, want %v", err, boom)
	}
}

func TestBlockingAdapterTreatsCleanStartupExitAsError(t *testing.T) {
	ready := make(chan struct{})
	adapter := NewBlockingAdapter(
		newBlockingFuncs(
			func(context.Context) error { return nil },
			func(context.Context) error { return nil },
		),
		ready,
	)

	err := adapter.Start(context.Background())
	if err == nil || err.Error() != "blocking service exited during startup" {
		t.Fatalf("Start error = %v, want startup exit error", err)
	}
}

func TestBlockingAdapterPropagatesRuntimeErrorThroughWait(t *testing.T) {
	boom := errors.New("runtime boom")
	ready := make(chan struct{})
	startEntered := make(chan struct{})
	startRelease := make(chan struct{})
	start := func(context.Context) error {
		close(startEntered)
		<-startRelease
		return boom
	}
	adapter := NewBlockingAdapter(newBlockingFuncs(start, func(context.Context) error { return nil }), ready)

	startDone := make(chan error, 1)
	go func() { startDone <- adapter.Start(context.Background()) }()
	<-startEntered
	close(ready)
	if err := <-startDone; err != nil {
		t.Fatalf("Start returned error: %v", err)
	}

	close(startRelease)
	if err := adapter.Wait(); !errors.Is(err, boom) {
		t.Fatalf("Wait error = %v, want %v", err, boom)
	}
}

func TestBlockingAdapterStopWaitsForInterruptedStartupToSettle(t *testing.T) {
	ready := make(chan struct{})
	startEntered := make(chan struct{})
	startRelease := make(chan struct{})
	start := func(context.Context) error {
		close(startEntered)
		<-startRelease
		return nil
	}
	stopCalled := make(chan struct{})
	stop := func(context.Context) error {
		close(stopCalled)
		return nil
	}
	adapter := NewBlockingAdapter(newBlockingFuncs(start, stop), ready)

	ctx, cancel := context.WithCancel(context.Background())
	startDone := make(chan error, 1)
	go func() { startDone <- adapter.Start(ctx) }()
	<-startEntered
	cancel()
	if err := <-startDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Start error = %v, want context canceled", err)
	}

	stopCtx, stopCancel := context.WithTimeout(context.Background(), time.Second)
	defer stopCancel()
	stopDone := make(chan error, 1)
	go func() { stopDone <- adapter.Stop(stopCtx) }()

	select {
	case <-stopCalled:
		t.Fatal("Stop invoked underlying service before startup became ready")
	case <-time.After(20 * time.Millisecond):
	}

	close(ready)
	select {
	case err := <-stopDone:
		if err != nil {
			t.Fatalf("Stop returned error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Stop did not return after startup settled")
	}
	close(startRelease)
}

func TestBlockingAdapterRejectsMissingReadinessChannel(t *testing.T) {
	adapter := NewBlockingAdapter(
		newBlockingFuncs(
			func(context.Context) error { return nil },
			func(context.Context) error { return nil },
		),
		nil,
	)
	if err := adapter.Start(context.Background()); err == nil {
		t.Fatal("Start accepted a nil readiness channel")
	}
}
