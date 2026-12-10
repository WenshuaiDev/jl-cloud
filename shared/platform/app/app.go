// Package app provides service bootstrap and lifecycle supervision shared by
// all services, keeping cmd main functions thin.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/WenshuaiDev/jl-cloud/shared/platform/runtime"
)

// Service is a supervised component with explicit startup, exit, and shutdown
// boundaries. Start initializes the component and returns only after the
// component is ready or startup fails; it must not block for the component's
// lifetime. The context passed to Start bounds startup only; implementations
// that need a lifetime context must derive one with context.WithoutCancel and
// rely on Stop to drive shutdown. Wait blocks until the component exits and
// is called at most once, after a successful Start. Stop must gracefully shut
// down the component, blocks until shutdown is complete or ctx expires, and
// must be safe to call after a partially failed Start.
type Service interface {
	Start(context.Context) error
	Wait() error
	Stop(context.Context) error
}

// Component is a named service unit. Names appear in lifecycle logs and errors.
type Component struct {
	Name    string
	Service Service
}

// Named is a shorthand for building a Component.
func Named(name string, svc Service) Component {
	return Component{Name: name, Service: svc}
}

type Config struct {
	// Admin is the platform operational server. It starts first, stops last,
	// and its readiness flag follows the application lifecycle. Optional.
	Admin *runtime.Server
	// Components start in slice order and stop in reverse order.
	Components []Component
	// ShutdownTimeout bounds the whole graceful shutdown sequence.
	ShutdownTimeout time.Duration
}

type App struct {
	cfg    Config
	logger *slog.Logger
}

func New(cfg Config, logger *slog.Logger) *App {
	for i, c := range cfg.Components {
		if c.Name == "" {
			cfg.Components[i].Name = fmt.Sprintf("%T", c.Service)
		}
	}
	return &App{cfg: cfg, logger: logger}
}

type exitResult struct {
	name string
	err  error
}

// Run starts the admin server and all components in order, then blocks until
// ctx is canceled or any component exits. Shutdown stops components in reverse
// order with the admin server last, bounded by the configured timeout. Runtime
// and shutdown errors are both returned when they occur together.
func (a *App) Run(ctx context.Context) error {
	components := a.allComponents()

	errCh, stopCount, startErr := a.startAll(ctx, components)
	runErr := a.runErrorAfterStartup(ctx, errCh, startErr)

	a.setAdminReady(false)
	stopErr := a.stopAll(ctx, components[:stopCount])

	if runErr != nil && stopErr != nil {
		return errors.Join(runErr, stopErr)
	}
	if runErr != nil {
		return runErr
	}
	return stopErr
}

func (a *App) allComponents() []Component {
	components := make([]Component, 0, len(a.cfg.Components)+1)
	if a.cfg.Admin != nil {
		components = append(components, Named("admin", a.cfg.Admin))
	}
	return append(components, a.cfg.Components...)
}

func (a *App) startAll(ctx context.Context, components []Component) (<-chan exitResult, int, error) {
	errCh := make(chan exitResult, len(components))
	for i, c := range components {
		if res, ok := selectExit(errCh); ok {
			return errCh, i, componentExitError(res)
		}

		a.logger.Info("starting component", "component", c.Name)
		if err := c.Service.Start(ctx); err != nil {
			return errCh, i + 1, fmt.Errorf("start component %q: %w", c.Name, err)
		}
		go func() {
			errCh <- exitResult{name: c.Name, err: c.Service.Wait()}
		}()
	}
	if res, ok := selectExit(errCh); ok {
		return errCh, len(components), componentExitError(res)
	}
	return errCh, len(components), nil
}

func selectExit(errCh <-chan exitResult) (exitResult, bool) {
	select {
	case res := <-errCh:
		return res, true
	default:
		return exitResult{}, false
	}
}

func (a *App) runErrorAfterStartup(ctx context.Context, errCh <-chan exitResult, startErr error) error {
	if startErr != nil {
		if ctx.Err() != nil && errors.Is(startErr, ctx.Err()) {
			a.logger.Info("shutdown requested")
			return nil
		}
		return startErr
	}

	a.setAdminReady(true)
	return a.waitForExit(ctx, errCh)
}

func (a *App) waitForExit(ctx context.Context, errCh <-chan exitResult) error {
	select {
	case res := <-errCh:
		return componentExitError(res)
	case <-ctx.Done():
		a.logger.Info("shutdown requested")
		return nil
	}
}

func componentExitError(res exitResult) error {
	if res.err != nil {
		return fmt.Errorf("component %q exited: %w", res.name, res.err)
	}
	return fmt.Errorf("component %q exited unexpectedly", res.name)
}

func (a *App) setAdminReady(ready bool) {
	if a.cfg.Admin != nil {
		a.cfg.Admin.SetReady(ready)
	}
}

func (a *App) stopAll(ctx context.Context, components []Component) error {
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.cfg.ShutdownTimeout)
	defer cancel()

	var stopErrs []error
	for i := len(components) - 1; i >= 0; i-- {
		c := components[i]
		if err := c.Service.Stop(shutdownCtx); err != nil {
			a.logger.Error("stop component", "component", c.Name, "error", err)
			stopErrs = append(stopErrs, fmt.Errorf("stop component %q: %w", c.Name, err))
		}
	}
	return errors.Join(stopErrs...)
}
