package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"rotator/backend/internal/api/middleware"
)

const defaultShutdownTimeout = 10 * time.Second

// Routes maps HTTP endpoints to handlers.
type Routes struct {
	GetStatus       http.HandlerFunc
	StreamEvents    http.HandlerFunc
	ListBurnedIPs   http.HandlerFunc
	PurgeBurnedIPs  http.HandlerFunc
	GetBurnedIP     http.HandlerFunc
	PurgeBurnedIP   http.HandlerFunc
	ListRotations   http.HandlerFunc
	CreateRotation  http.HandlerFunc
	GetRotation     http.HandlerFunc
	GetMetrics      http.HandlerFunc
	GetHealth       http.HandlerFunc
	GetHealthEgress http.HandlerFunc
	GetHealthReady  http.HandlerFunc
	GetUsage        http.HandlerFunc
	// Gateway handles /v1/* data-plane traffic; it is mounted without
	// OpenAPI validation because it is outside the management API spec.
	Gateway http.Handler
}

// Options configures the API router and server.
type Options struct {
	AllowedOrigins []string
	Logger         *slog.Logger
	GatewayLogger  *slog.Logger
}

// NewRouter builds the API router with validation and cross-cutting middleware.
func NewRouter(routes Routes, opts Options) (http.Handler, error) {
	validator, err := middleware.OpenAPIValidator()
	if err != nil {
		return nil, err
	}

	apiMux := http.NewServeMux()
	entries := []struct {
		pattern string
		handler http.HandlerFunc
	}{
		{"GET /api/v1/status", routes.GetStatus},
		{"GET /api/v1/events", routes.StreamEvents},
		{"GET /api/v1/burned-ips", routes.ListBurnedIPs},
		{"DELETE /api/v1/burned-ips", routes.PurgeBurnedIPs},
		{"GET /api/v1/burned-ips/{id}", routes.GetBurnedIP},
		{"DELETE /api/v1/burned-ips/{id}", routes.PurgeBurnedIP},
		{"GET /api/v1/rotations", routes.ListRotations},
		{"POST /api/v1/rotations", routes.CreateRotation},
		{"GET /api/v1/rotations/{id}", routes.GetRotation},
		{"GET /metrics", routes.GetMetrics},
		{"GET /health", routes.GetHealth},
	}
	for _, entry := range entries {
		if entry.handler == nil {
			return nil, fmt.Errorf("api: missing handler for %s", entry.pattern)
		}
		apiMux.Handle(entry.pattern, entry.handler)
	}

	mux := http.NewServeMux()
	mux.Handle("/", validator(apiMux))
	if routes.GetHealthEgress == nil || routes.GetHealthReady == nil || routes.GetUsage == nil {
		return nil, fmt.Errorf("api: missing handler for operational endpoints")
	}
	mux.Handle("GET /health/egress", routes.GetHealthEgress)
	mux.Handle("GET /health/ready", routes.GetHealthReady)
	mux.Handle("GET /usage", routes.GetUsage)
	if routes.Gateway != nil {
		mux.Handle("/v1/", routes.Gateway)
	}

	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	gatewayLogger := opts.GatewayLogger
	if gatewayLogger == nil {
		gatewayLogger = logger
	}
	var handler http.Handler = mux
	handler = middleware.CORS(opts.AllowedOrigins)(handler)
	handler = middleware.Recovery(logger)(handler)
	handler = middleware.LoggingRoutes(logger, gatewayLogger)(handler)
	return handler, nil
}

// Server owns the HTTP listener lifecycle and graceful shutdown.
type Server struct {
	httpServer *http.Server
	logger     *slog.Logger
}

// NewServer builds an HTTP server for the given address and routes.
func NewServer(addr string, routes Routes, opts Options) (*Server, error) {
	router, err := NewRouter(routes, opts)
	if err != nil {
		return nil, err
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{
		httpServer: &http.Server{
			Addr:              addr,
			Handler:           router,
			ReadHeaderTimeout: 5 * time.Second,
		},
		logger: logger,
	}, nil
}

// Run listens on the configured address until ctx is cancelled.
func (s *Server) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.httpServer.Addr)
	if err != nil {
		return fmt.Errorf("api: listen %s: %w", s.httpServer.Addr, err)
	}
	return s.Serve(ctx, ln)
}

// Serve serves HTTP on ln and gracefully shuts down when ctx is cancelled.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	if ln == nil {
		return errors.New("api: listener is required")
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- s.httpServer.Serve(ln)
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), defaultShutdownTimeout)
		defer cancel()
		if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
			_ = s.httpServer.Close()
			shutdownErr := fmt.Errorf("api: graceful shutdown: %w", err)
			if serveErr := <-errCh; serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
				return errors.Join(shutdownErr, serveErr)
			}
			return shutdownErr
		}
		err := <-errCh
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		s.logger.Info("server stopped")
		return nil
	}
}
