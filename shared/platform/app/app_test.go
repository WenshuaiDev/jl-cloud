package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	platformruntime "github.com/WenshuaiDev/jl-cloud/shared/platform/runtime"
)

type eventLog struct {
	mu     sync.Mutex
	events []string
}

func (l *eventLog) add(event string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, event)
}

func (l *eventLog) starts() []string {
	return l.withPrefix("start:")
}

func (l *eventLog) stops() []string {
	return l.withPrefix("stop:")
}

func (l *eventLog) withPrefix(prefix string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []string
	for _, e := range l.events {
		if strings.HasPrefix(e, prefix) {
			out = append(out, e)
		}
	}
	return out
}

type fakeService struct {
	name      string
	log       *eventLog
	stopCh    chan struct{}
	started   chan struct{}
	exitCh    chan error
	stopOnce  sync.Once
	startOnce sync.Once
	exitOnce  sync.Once

	startDelay      time.Duration
	startGate       <-chan struct{}
	stopGate        <-chan struct{}
	startErr        error
	stopErr         error
	exitImmediately bool
	exitErr         error
}

func newFakeService(name string, log *eventLog) *fakeService {
	return &fakeService{
		name:    name,
		log:     log,
		stopCh:  make(chan struct{}),
		started: make(chan struct{}),
		exitCh:  make(chan error, 1),
	}
}

func (f *fakeService) Start(ctx context.Context) error {
	f.log.add("start:" + f.name)
	f.startOnce.Do(func() { close(f.started) })

	if f.startGate != nil {
		select {
		case <-f.startGate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if f.startDelay > 0 {
		timer := time.NewTimer(f.startDelay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if f.startErr != nil {
		return f.startErr
	}
	if f.exitImmediately {
		f.finish(f.exitErr)
	}
	return nil
}

func (f *fakeService) Wait() error {
	return <-f.exitCh
}

func (f *fakeService) Stop(ctx context.Context) error {
	f.log.add("stop:" + f.name)
	f.stopOnce.Do(func() { close(f.stopCh) })
	if f.stopGate != nil {
		select {
		case <-f.stopGate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.finish(nil)
	return f.stopErr
}

func (f *fakeService) finish(err error) {
	f.exitOnce.Do(func() { f.exitCh <- err })
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func waitStarted(t *testing.T, services ...*fakeService) {
	t.Helper()
	for _, f := range services {
		select {
		case <-f.started:
		case <-time.After(2 * time.Second):
			t.Fatalf("component %q did not start", f.name)
		}
	}
}

func runAsync(app *App, ctx context.Context) chan error {
	runDone := make(chan error, 1)
	go func() { runDone <- app.Run(ctx) }()
	return runDone
}

func waitRun(t *testing.T, runDone <-chan error) error {
	t.Helper()
	select {
	case err := <-runDone:
		return err
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
		return nil
	}
}

func TestRunStartsInOrderAndStopsInReverseOrderOnCancel(t *testing.T) {
	log := &eventLog{}
	a := newFakeService("a", log)
	b := newFakeService("b", log)
	c := newFakeService("c", log)
	app := New(Config{
		Components:      []Component{Named("a", a), Named("b", b), Named("c", c)},
		ShutdownTimeout: 2 * time.Second,
	}, testLogger())

	ctx, cancel := context.WithCancel(context.Background())
	runDone := runAsync(app, ctx)

	waitStarted(t, a, b, c)
	cancel()

	if err := waitRun(t, runDone); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	wantStarts := []string{"start:a", "start:b", "start:c"}
	if got := log.starts(); !slices.Equal(got, wantStarts) {
		t.Fatalf("start order = %v, want %v", got, wantStarts)
	}
	wantStops := []string{"stop:c", "stop:b", "stop:a"}
	if got := log.stops(); !slices.Equal(got, wantStops) {
		t.Fatalf("stop order = %v, want %v", got, wantStops)
	}
}

func TestRunPropagatesComponentRuntimeError(t *testing.T) {
	log := &eventLog{}
	a := newFakeService("a", log)
	b := newFakeService("b", log)
	c := newFakeService("c", log)
	boom := errors.New("boom")
	app := New(Config{
		Components:      []Component{Named("a", a), Named("b", b), Named("c", c)},
		ShutdownTimeout: 2 * time.Second,
	}, testLogger())

	runDone := runAsync(app, context.Background())
	waitStarted(t, a, b, c)
	b.finish(boom)

	err := waitRun(t, runDone)
	if !errors.Is(err, boom) {
		t.Fatalf("Run error = %v, want wrapped %v", err, boom)
	}
	if !strings.Contains(err.Error(), `"b"`) {
		t.Fatalf("Run error %v does not name the failing component", err)
	}
	wantStops := []string{"stop:c", "stop:b", "stop:a"}
	if got := log.stops(); !slices.Equal(got, wantStops) {
		t.Fatalf("stop order = %v, want %v", got, wantStops)
	}
}

func TestRunPropagatesStartupErrorAndDoesNotStartLaterComponents(t *testing.T) {
	log := &eventLog{}
	a := newFakeService("a", log)
	b := newFakeService("b", log)
	c := newFakeService("c", log)
	boom := errors.New("startup boom")
	b.startErr = boom
	app := New(Config{
		Components:      []Component{Named("a", a), Named("b", b), Named("c", c)},
		ShutdownTimeout: 2 * time.Second,
	}, testLogger())

	err := app.Run(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("Run error = %v, want wrapped %v", err, boom)
	}
	select {
	case <-c.started:
		t.Fatal("component after startup failure was started")
	default:
	}
	wantStops := []string{"stop:b", "stop:a"}
	if got := log.stops(); !slices.Equal(got, wantStops) {
		t.Fatalf("stop order = %v, want %v", got, wantStops)
	}
}

func TestRunPropagatesComponentExitDuringStartup(t *testing.T) {
	log := &eventLog{}
	a := newFakeService("a", log)
	a.exitImmediately = true
	b := newFakeService("b", log)
	app := New(Config{
		Components:      []Component{Named("a", a), Named("b", b)},
		ShutdownTimeout: 2 * time.Second,
	}, testLogger())

	err := app.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), `"a" exited unexpectedly`) {
		t.Fatalf("Run error = %v, want unexpected exit", err)
	}
}

func TestRunTreatsUnexpectedCleanExitAsError(t *testing.T) {
	log := &eventLog{}
	a := newFakeService("a", log)
	app := New(Config{
		Components:      []Component{Named("a", a)},
		ShutdownTimeout: 2 * time.Second,
	}, testLogger())

	runDone := runAsync(app, context.Background())
	waitStarted(t, a)
	a.finish(nil)

	err := waitRun(t, runDone)
	if err == nil || !strings.Contains(err.Error(), "exited unexpectedly") {
		t.Fatalf("Run error = %v, want unexpected exit error", err)
	}
}

func TestRunAggregatesRuntimeAndStopErrors(t *testing.T) {
	log := &eventLog{}
	a := newFakeService("a", log)
	b := newFakeService("b", log)
	boom := errors.New("runtime boom")
	stopBoom := errors.New("stop boom")
	b.stopErr = stopBoom
	app := New(Config{
		Components:      []Component{Named("a", a), Named("b", b)},
		ShutdownTimeout: 2 * time.Second,
	}, testLogger())

	runDone := runAsync(app, context.Background())
	waitStarted(t, a, b)
	a.finish(boom)

	err := waitRun(t, runDone)
	if !errors.Is(err, boom) {
		t.Fatalf("Run error = %v, want runtime error %v", err, boom)
	}
	if !errors.Is(err, stopBoom) {
		t.Fatalf("Run error = %v, want stop error %v", err, stopBoom)
	}
}

func TestRunAggregatesMultipleStopErrors(t *testing.T) {
	log := &eventLog{}
	a := newFakeService("a", log)
	b := newFakeService("b", log)
	stopA := errors.New("stop a boom")
	stopB := errors.New("stop b boom")
	a.stopErr = stopA
	b.stopErr = stopB
	app := New(Config{
		Components:      []Component{Named("a", a), Named("b", b)},
		ShutdownTimeout: 2 * time.Second,
	}, testLogger())

	ctx, cancel := context.WithCancel(context.Background())
	runDone := runAsync(app, ctx)
	waitStarted(t, a, b)
	cancel()

	err := waitRun(t, runDone)
	if !errors.Is(err, stopA) || !errors.Is(err, stopB) {
		t.Fatalf("Run error = %v, want both stop errors", err)
	}
}

func TestRunHandlesCancelDuringStartupAsGracefulShutdown(t *testing.T) {
	log := &eventLog{}
	a := newFakeService("a", log)
	b := newFakeService("b", log)
	bStartGate := make(chan struct{})
	b.startGate = bStartGate
	c := newFakeService("c", log)
	app := New(Config{
		Components:      []Component{Named("a", a), Named("b", b), Named("c", c)},
		ShutdownTimeout: 2 * time.Second,
	}, testLogger())

	ctx, cancel := context.WithCancel(context.Background())
	runDone := runAsync(app, ctx)
	waitStarted(t, a, b)
	cancel()

	if err := waitRun(t, runDone); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	select {
	case <-c.started:
		t.Fatal("component after canceled startup was started")
	default:
	}
	wantStops := []string{"stop:b", "stop:a"}
	if got := log.stops(); !slices.Equal(got, wantStops) {
		t.Fatalf("stop order = %v, want %v", got, wantStops)
	}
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

func readyzStatus(addr string) (int, error) {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://%s/readyz", addr), nil)
	if err != nil {
		return 0, err
	}
	req.Close = true
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}

func waitReadyzStatus(t *testing.T, addr string, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		status, err := readyzStatus(addr)
		if err == nil && status == want {
			return
		}
		lastErr = err
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("readyz did not become %d, last error = %v", want, lastErr)
}

func TestRunMarksReadyOnlyAfterAllComponentsStartAndNotReadyBeforeShutdown(t *testing.T) {
	log := &eventLog{}
	component := newFakeService("component", log)
	startGate := make(chan struct{})
	stopGate := make(chan struct{})
	component.startGate = startGate
	component.stopGate = stopGate

	adminAddr := freeTCPAddr(t)
	admin, err := platformruntime.New(platformruntime.Config{
		ServiceName:     "test-service",
		Listen:          adminAddr,
		ShutdownTimeout: time.Second,
	}, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	app := New(Config{
		Admin:           admin,
		Components:      []Component{Named("component", component)},
		ShutdownTimeout: 2 * time.Second,
	}, testLogger())

	ctx, cancel := context.WithCancel(context.Background())
	runDone := runAsync(app, ctx)
	waitStarted(t, component)
	waitReadyzStatus(t, adminAddr, http.StatusServiceUnavailable)

	close(startGate)
	waitReadyzStatus(t, adminAddr, http.StatusOK)

	cancel()
	waitReadyzStatus(t, adminAddr, http.StatusServiceUnavailable)
	close(stopGate)

	if err := waitRun(t, runDone); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
}

func TestNewDefaultsComponentNames(t *testing.T) {
	log := &eventLog{}
	f := newFakeService("x", log)
	app := New(Config{
		Components:      []Component{{Service: f}},
		ShutdownTimeout: time.Second,
	}, testLogger())
	if app.cfg.Components[0].Name == "" {
		t.Fatal("empty component name was not defaulted")
	}
}
