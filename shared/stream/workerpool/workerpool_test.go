package workerpool

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestTrySubmitBackpressure(t *testing.T) {
	p, err := New(context.Background(), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	block := make(chan struct{})
	started := make(chan struct{})
	if err := p.TrySubmit(func(context.Context) error {
		close(started)
		<-block
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := p.TrySubmit(func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := p.TrySubmit(func(context.Context) error { return nil }); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("err=%v", err)
	}
	close(block)
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if err := p.TrySubmit(func(context.Context) error { return nil }); !errors.Is(err, ErrClosed) {
		t.Fatalf("err=%v", err)
	}
}

func TestSubmitBlocksAndJobsRun(t *testing.T) {
	p, err := New(context.Background(), 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	count := 0
	for i := 0; i < 20; i++ {
		if err := p.Submit(context.Background(), func(context.Context) error {
			mu.Lock()
			count++
			mu.Unlock()
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if count != 20 {
		t.Fatalf("count=%d", count)
	}
}

func TestErrorAndPanicArePropagated(t *testing.T) {
	expected := errors.New("job failed")
	p, err := New(context.Background(), 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.TrySubmit(func(context.Context) error { return expected }); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); !errors.Is(err, expected) {
		t.Fatalf("err=%v", err)
	}

	p, err = New(context.Background(), 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.TrySubmit(func(context.Context) error { panic("boom") }); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err == nil {
		t.Fatal("expected panic error")
	}
}

func TestSubmitRespectsCallerContext(t *testing.T) {
	p, err := New(context.Background(), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	block := make(chan struct{})
	started := make(chan struct{})
	defer close(block)
	_ = p.TrySubmit(func(context.Context) error {
		close(started)
		<-block
		return nil
	})
	<-started
	_ = p.TrySubmit(func(context.Context) error { return nil })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := p.Submit(ctx, func(context.Context) error { return nil }); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err=%v", err)
	}
}
