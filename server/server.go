package server

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/machacekondra/dcm/server/state"
	"google.golang.org/grpc"

	dcmv1 "github.com/machacekondra/dcm/gen/dcm/v1"
)

const (
	heartbeatCheckInterval = 10 * time.Second
	heartbeatTTL           = 30 * time.Second
)

type Server struct {
	config     *Config
	logger     *slog.Logger
	state      *state.Store
	grpcServer *grpc.Server
	httpServer *http.Server
	ctx        context.Context
	cancel     context.CancelFunc
}

func New(cfg *Config, logger *slog.Logger) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	store := state.New()

	grpcSrv := grpc.NewServer()
	svc := newGRPCService(store, logger)
	dcmv1.RegisterDCMServiceServer(grpcSrv, svc)

	api := newHTTPAPI(store, logger)
	httpSrv := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: api.Handler(),
	}

	return &Server{
		config:     cfg,
		logger:     logger,
		state:      store,
		grpcServer: grpcSrv,
		httpServer: httpSrv,
		ctx:        ctx,
		cancel:     cancel,
	}
}

func (s *Server) Start() error {
	grpcLis, err := net.Listen("tcp", s.config.GRPCAddr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", s.config.GRPCAddr, err)
	}

	// Start heartbeat checker.
	go s.runHeartbeatChecker()

	// Start gRPC server.
	go func() {
		s.logger.Info("gRPC server listening", "addr", s.config.GRPCAddr)
		if err := s.grpcServer.Serve(grpcLis); err != nil {
			s.logger.Error("gRPC server error", "error", err)
		}
	}()

	// Start HTTP server.
	s.logger.Info("HTTP server listening", "addr", s.config.HTTPAddr)
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("HTTP server error: %w", err)
	}

	return nil
}

func (s *Server) Shutdown() {
	s.cancel()
	s.grpcServer.GracefulStop()
	s.httpServer.Close()
	s.logger.Info("server shut down")
}

func (s *Server) runHeartbeatChecker() {
	ticker := time.NewTicker(heartbeatCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.state.MarkStaleAgents(heartbeatTTL)
		case <-s.ctx.Done():
			return
		}
	}
}
