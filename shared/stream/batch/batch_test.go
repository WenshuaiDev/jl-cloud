package batch

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func testConfig() Config {
	return Config{
		MaxItems:             3,
		MaxBytes:             6,
		FlushInterval:        20 * time.Millisecond,
		QueueCapacity:        3,
		ShutdownFlushTimeout: time.Second,
	}
}

func collectFlushes() (chan []string, FlushFunc[string]) {
	flushes := make(chan []string, 10)
	return flushes, func(_ context.Context, items []string) error {
		copied := append([]string(nil), items...)
		flushes <- copied
		return nil
	}
}

func TestAddAndTryAddBackpressure(t *testing.T) {
	flushes, flush := collectFlushes()
	b, err := New(testConfig(), func(s string) int { return len(s) }, flush, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- b.Run(ctx) }()

	if err := b.Add(ctx, "aa"); err != nil {
		t.Fatal(err)
	}
	if err := b.TryAdd("bb"); err != nil {
		t.Fatal(err)
	}
	if err := b.TryAdd("cc"); err != nil && !errors.Is(err, ErrQueueFull) {
		t.Fatal(err)
	}
	cancel()
	if err := <-runErr; err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-flushes:
		if len(got) == 0 {
			t.Fatal("empty final flush")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for final flush")
	}
}

func TestFlushByItemsBytesAndInterval(t *testing.T) {
	flushes, flush := collectFlushes()
	b, err := New(testConfig(), func(s string) int { return len(s) }, flush, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- b.Run(ctx) }()

	for _, item := range []string{"a", "b", "c"} {
		if err := b.Add(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case got := <-flushes:
		if len(got) != 3 {
			t.Fatalf("items flush len=%d", len(got))
		}
	case <-time.After(time.Second):
		t.Fatal("items trigger did not flush")
	}

	if err := b.Add(ctx, "ddd"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-flushes:
		if len(got) != 1 || got[0] != "ddd" {
			t.Fatalf("bytes flush got %v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("byte trigger did not flush")
	}

	if err := b.Add(ctx, "x"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-flushes:
		if len(got) != 1 || got[0] != "x" {
			t.Fatalf("interval flush got %v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("interval trigger did not flush")
	}
	cancel()
	if err := <-runErr; err != nil {
		t.Fatal(err)
	}
}

func TestFlushErrorPropagates(t *testing.T) {
	expected := errors.New("sink unavailable")
	cfg := testConfig()
	b, err := New(cfg, nil, func(context.Context, []string) error { return expected }, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	runErr := make(chan error, 1)
	go func() { runErr <- b.Run(ctx) }()
	for i := 0; i < cfg.MaxItems; i++ {
		if err := b.Add(ctx, "x"); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case err := <-runErr:
		if !errors.Is(err, expected) {
			t.Fatalf("err=%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for flush error")
	}
}

func TestConcurrentProducersRaceSafe(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]bool{}
	b, err := New(Config{MaxItems: 4, MaxBytes: 100, FlushInterval: time.Hour, QueueCapacity: 4, ShutdownFlushTimeout: time.Second}, nil,
		func(_ context.Context, items []string) error {
			mu.Lock()
			defer mu.Unlock()
			for _, item := range items {
				seen[item] = true
			}
			return nil
		}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- b.Run(ctx) }()
	var wg sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 30; i++ {
				_ = b.Add(ctx, string(rune(worker*1000+i)))
			}
		}(worker)
	}
	wg.Wait()
	cancel()
	if err := <-runErr; err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 120 {
		t.Fatalf("seen=%d", len(seen))
	}
}
