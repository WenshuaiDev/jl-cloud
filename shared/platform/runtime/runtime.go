// Package runtime provides the lightweight operational server used by hot-path services.
package runtime

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/WenshuaiDev/jl-cloud/shared/platform/netkit"
)

type Config struct {
	ServiceName     string
	Version         string
	Listen          string
	ShutdownTimeout time.Duration
	EnablePprof     bool
	Registry        *prometheus.Registry
}

func (cfg Config) validate() error {
	if cfg.ServiceName == "" {
		return errors.New("service name is required")
	}
	if cfg.Listen == "" {
		return errors.New("admin listen address is required")
	}
	if cfg.ShutdownTimeout <= 0 {
		return errors.New("shutdown timeout must be positive")
	}
	return nil
}

type Server struct {
	cfg     Config
	logger  *slog.Logger
	ready   atomic.Bool
	started time.Time
	server  *http.Server

	mu           sync.Mutex
	errCh        chan error
	startInvoked bool
}

func New(cfg Config, logger *slog.Logger) (*Server, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	if cfg.Registry == nil {
		cfg.Registry = prometheus.NewRegistry()
		cfg.Registry.MustRegister(
			collectors.NewGoCollector(),
			collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		)
	}
	if logger == nil {
		logger = slog.Default()
	}

	s := &Server{cfg: cfg, logger: logger, started: time.Now()}
	s.server = &http.Server{
		Addr:              cfg.Listen,
		Handler:           s.adminHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	return s, nil
}

func (s *Server) adminHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !s.ready.Load() {
			http.Error(w, "not ready\n", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.Handle("/metrics", promhttp.HandlerFor(s.cfg.Registry, promhttp.HandlerOpts{}))
	if s.cfg.EnablePprof {
		mux.HandleFunc("/debug/pprof/", pprof.Index)
		mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
		mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
		mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
		mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	}
	return mux
}

func (s *Server) Registry() *prometheus.Registry { return s.cfg.Registry }

func (s *Server) SetReady(ready bool) { s.ready.Store(ready) }

func (s *Server) StartedAt() time.Time { return s.started }

// Start binds the admin listener and returns after the HTTP server has entered
// its accept loop. The startup context only bounds startup; shutdown is driven
// through Stop.
func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.startInvoked {
		s.mu.Unlock()
		return errors.New("admin server already started")
	}
	s.startInvoked = true
	s.errCh = make(chan error, 1)
	errCh := s.errCh
	s.mu.Unlock()

	listener, err := net.Listen("tcp", s.cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen admin server: %w", err)
	}
	probe := netkit.NewListenerProbe(listener)

	go func() {
		serveErr := s.server.Serve(probe)
		if errors.Is(serveErr, http.ErrServerClosed) || errors.Is(serveErr, net.ErrClosed) {
			serveErr = nil
		}
		errCh <- serveErr
	}()

	select {
	case <-probe.Ready():
		s.logger.Info("admin server listening", "addr", listener.Addr().String())
		return nil
	case serveErr := <-errCh:
		if serveErr == nil {
			return errors.New("admin server exited during startup")
		}
		return fmt.Errorf("serve admin server: %w", serveErr)
	case <-ctx.Done():
		_ = probe.Close()
		_ = s.server.Close()
		return ctx.Err()
	}
}

// Wait blocks until the HTTP server exits. It is valid only after Start has
// been invoked.
func (s *Server) Wait() error {
	s.mu.Lock()
	errCh := s.errCh
	s.mu.Unlock()
	if errCh == nil {
		return errors.New("admin server is not started")
	}
	return <-errCh
}

// Stop marks the server not ready and gracefully shuts it down. The ctx
// deadline bounds how long shutdown may take.
func (s *Server) Stop(ctx context.Context) error {
	s.SetReady(false)
	if err := s.server.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown admin server: %w", err)
	}
	return nil
}
