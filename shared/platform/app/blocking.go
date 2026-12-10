package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// BlockingService is the legacy blocking contract adapted by BlockingAdapter.
type BlockingService interface {
	Start(context.Context) error
	Stop(context.Context) error
}

// BlockingAdapter adapts a legacy blocking service to the supervisor's
// lifecycle contract. The ready channel must be closed by an externally
// observable probe when the service has entered its serving state; closing a
// channel immediately before invoking the blocking Start function is not a
// valid readiness signal.
//
// The adapter passes a cancellation-independent context to the blocking Start
// method. Shutdown remains driven exclusively through Stop. If Start is
// interrupted while initialization is still in progress, Stop waits for that
// initialization to settle before invoking the service's Stop method, avoiding
// Stop-before-ready inversion for well-behaved blocking services.
type BlockingAdapter struct {
	service BlockingService
	ready   <-chan struct{}

	mu           sync.Mutex
	waitErrCh    chan error
	startupDone  chan struct{}
	startInvoked bool
}

// NewBlockingAdapter adapts one blocking service using an externally
// observable readiness signal.
func NewBlockingAdapter(service BlockingService, ready <-chan struct{}) *BlockingAdapter {
	return &BlockingAdapter{service: service, ready: ready}
}

func (s *BlockingAdapter) Start(ctx context.Context) error {
	if s.service == nil {
		return errors.New("blocking adapter requires a service")
	}
	if s.ready == nil {
		return errors.New("blocking adapter requires a readiness channel")
	}

	s.mu.Lock()
	if s.startInvoked {
		s.mu.Unlock()
		return errors.New("blocking service already started")
	}
	s.startInvoked = true
	s.waitErrCh = make(chan error, 1)
	s.startupDone = make(chan struct{})
	waitErrCh := s.waitErrCh
	startupDone := s.startupDone
	s.mu.Unlock()

	runErrCh := make(chan error, 1)
	startupErrCh := make(chan error, 1)
	go func() {
		runErrCh <- s.service.Start(context.WithoutCancel(ctx))
	}()
	go func() {
		select {
		case <-s.ready:
			close(startupDone)
			waitErrCh <- <-runErrCh
		case err := <-runErrCh:
			close(startupDone)
			startupErrCh <- err
			waitErrCh <- err
		}
	}()

	select {
	case <-s.ready:
		return nil
	case err := <-startupErrCh:
		return blockingStartupError(err)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *BlockingAdapter) Wait() error {
	s.mu.Lock()
	errCh := s.waitErrCh
	s.mu.Unlock()
	if errCh == nil {
		return errors.New("blocking service is not started")
	}
	return <-errCh
}

func (s *BlockingAdapter) Stop(ctx context.Context) error {
	if s.service == nil {
		return errors.New("blocking adapter requires a service")
	}

	s.mu.Lock()
	startInvoked := s.startInvoked
	startupDone := s.startupDone
	s.mu.Unlock()
	if !startInvoked {
		return nil
	}
	select {
	case <-startupDone:
	case <-ctx.Done():
		return fmt.Errorf("wait for blocking service startup: %w", ctx.Err())
	}
	return s.service.Stop(ctx)
}

func blockingStartupError(err error) error {
	if err == nil {
		return errors.New("blocking service exited during startup")
	}
	return err
}
