// Package workerpool provides a fixed-size worker pool with a bounded job queue.
package workerpool

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

var ErrClosed = errors.New("worker pool is closed")

type Job func(context.Context) error

type Pool struct {
	jobs   chan Job
	ctx    context.Context
	cancel context.CancelFunc

	mu     sync.RWMutex
	closed bool

	wg sync.WaitGroup

	errMu    sync.Mutex
	firstErr error
}

func New(ctx context.Context, workers, queueCapacity int) (*Pool, error) {
	if workers <= 0 {
		return nil, fmt.Errorf("workers must be positive")
	}
	if queueCapacity <= 0 {
		return nil, fmt.Errorf("queueCapacity must be positive")
	}
	workerCtx, cancel := context.WithCancel(ctx)
	p := &Pool{jobs: make(chan Job, queueCapacity), ctx: workerCtx, cancel: cancel}
	for range workers {
		p.wg.Add(1)
		go p.worker()
	}
	return p, nil
}

func (p *Pool) worker() {
	defer p.wg.Done()
	for job := range p.jobs {
		p.runJob(job)
	}
}

func (p *Pool) runJob(job Job) {
	defer func() {
		if r := recover(); r != nil {
			p.recordError(fmt.Errorf("worker job panic: %v", r))
		}
	}()
	if err := job(p.ctx); err != nil {
		p.recordError(err)
	}
}

func (p *Pool) recordError(err error) {
	p.errMu.Lock()
	if p.firstErr == nil {
		p.firstErr = err
	}
	p.errMu.Unlock()
}

func (p *Pool) Submit(ctx context.Context, job Job) error {
	if job == nil {
		return fmt.Errorf("job is required")
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.closed {
		return ErrClosed
	}
	select {
	case p.jobs <- job:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *Pool) TrySubmit(job Job) error {
	if job == nil {
		return fmt.Errorf("job is required")
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.closed {
		return ErrClosed
	}
	select {
	case p.jobs <- job:
		return nil
	default:
		return ErrQueueFull
	}
}

var ErrQueueFull = errors.New("worker pool job queue is full")

// Close stops accepting jobs, drains the bounded queue, waits for workers, and
// returns the first job error if any. Callers that need a deadline must ensure
// jobs respect the context passed to New.
func (p *Pool) Close() error {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		close(p.jobs)
	}
	p.mu.Unlock()
	p.wg.Wait()
	p.cancel()
	p.errMu.Lock()
	defer p.errMu.Unlock()
	return p.firstErr
}
