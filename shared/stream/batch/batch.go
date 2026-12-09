// Package batch provides a bounded, backpressure-aware batching primitive.
package batch

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"
)

var ErrQueueFull = errors.New("batch queue is full")

type FlushFunc[T any] func(context.Context, []T) error

type Observer interface {
	Enqueued(depth int)
	QueueFull(depth int)
	Flushed(items int, bytes int)
	FlushFailed(items int, bytes int)
}

type Config struct {
	MaxItems             int
	MaxBytes             int
	FlushInterval        time.Duration
	QueueCapacity        int
	ShutdownFlushTimeout time.Duration
}

func (c Config) validate() error {
	if c.MaxItems <= 0 {
		return fmt.Errorf("MaxItems must be positive")
	}
	if c.MaxBytes < 0 {
		return fmt.Errorf("MaxBytes must not be negative")
	}
	if c.FlushInterval <= 0 {
		return fmt.Errorf("FlushInterval must be positive")
	}
	if c.QueueCapacity <= 0 {
		return fmt.Errorf("QueueCapacity must be positive")
	}
	if c.ShutdownFlushTimeout <= 0 {
		return fmt.Errorf("ShutdownFlushTimeout must be positive")
	}
	return nil
}

type Batcher[T any] struct {
	cfg      Config
	sizeOf   func(T) int
	flush    FlushFunc[T]
	observer Observer
	queue    chan T
	flushing atomic.Int32
}

func New[T any](cfg Config, sizeOf func(T) int, flush FlushFunc[T], observer Observer) (*Batcher[T], error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if flush == nil {
		return nil, fmt.Errorf("flush function is required")
	}
	if sizeOf == nil {
		sizeOf = func(T) int { return 1 }
	}
	return &Batcher[T]{
		cfg:      cfg,
		sizeOf:   sizeOf,
		flush:    flush,
		observer: observer,
		queue:    make(chan T, cfg.QueueCapacity),
	}, nil
}

// Add enqueues item, blocking when the bounded queue is full. Producers must
// be stopped before Run's context is canceled; ownership of producer lifecycle
// deliberately remains with the caller.
func (b *Batcher[T]) Add(ctx context.Context, item T) error {
	select {
	case b.queue <- item:
		if b.observer != nil {
			b.observer.Enqueued(len(b.queue))
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// TryAdd enqueues item or returns ErrQueueFull immediately.
func (b *Batcher[T]) TryAdd(item T) error {
	select {
	case b.queue <- item:
		if b.observer != nil {
			b.observer.Enqueued(len(b.queue))
		}
		return nil
	default:
		if b.observer != nil {
			b.observer.QueueFull(len(b.queue))
		}
		return ErrQueueFull
	}
}

func (b *Batcher[T]) QueueDepth() int { return len(b.queue) }

// Run consumes the queue until ctx is canceled. Flush errors are returned and
// are never silently dropped. On cancellation, Run drains items already in the
// bounded queue and performs one final flush with ShutdownFlushTimeout.
func (b *Batcher[T]) Run(ctx context.Context) error {
	if !b.flushing.CompareAndSwap(0, 1) {
		return fmt.Errorf("batcher is already running")
	}
	defer b.flushing.Store(0)

	timer := time.NewTimer(b.cfg.FlushInterval)
	defer timer.Stop()

	items := make([]T, 0, b.cfg.MaxItems)
	bytes := 0

	flushWith := func(flushCtx context.Context) error {
		if len(items) == 0 {
			return nil
		}
		out := items
		outBytes := bytes
		items = make([]T, 0, b.cfg.MaxItems)
		bytes = 0
		if err := b.flush(flushCtx, out); err != nil {
			if b.observer != nil {
				b.observer.FlushFailed(len(out), outBytes)
			}
			return err
		}
		if b.observer != nil {
			b.observer.Flushed(len(out), outBytes)
		}
		return nil
	}

	resetTimer := func() {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(b.cfg.FlushInterval)
	}

	for {
		select {
		case item := <-b.queue:
			size := b.sizeOf(item)
			if size < 0 {
				return fmt.Errorf("sizeOf returned negative size")
			}
			if b.cfg.MaxBytes > 0 && len(items) > 0 && bytes+size > b.cfg.MaxBytes {
				if err := flushWith(ctx); err != nil {
					return err
				}
				resetTimer()
			}
			items = append(items, item)
			bytes += size
			if len(items) >= b.cfg.MaxItems || (b.cfg.MaxBytes > 0 && bytes >= b.cfg.MaxBytes) {
				if err := flushWith(ctx); err != nil {
					return err
				}
				resetTimer()
			}
		case <-timer.C:
			if err := flushWith(ctx); err != nil {
				return err
			}
			resetTimer()
		case <-ctx.Done():
			for {
				select {
				case item := <-b.queue:
					items = append(items, item)
					bytes += b.sizeOf(item)
				default:
					flushCtx, cancel := context.WithTimeout(context.Background(), b.cfg.ShutdownFlushTimeout)
					err := flushWith(flushCtx)
					cancel()
					return err
				}
			}
		}
	}
}
