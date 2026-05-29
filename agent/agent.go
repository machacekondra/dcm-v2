package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	dcmv1 "github.com/machacekondra/dcm/gen/dcm/v1"
	"github.com/machacekondra/dcm/internal/structs"
	"github.com/machacekondra/dcm/agent/provider"
	"github.com/machacekondra/dcm/agent/taskrunner"
)

const (
	heartbeatInterval  = 10 * time.Second
	reconnectBaseDelay = 1 * time.Second
	reconnectMaxDelay  = 60 * time.Second
)

type Agent struct {
	config     *Config
	logger     *slog.Logger
	id         string
	conn       *grpc.ClientConn
	client     dcmv1.DCMServiceClient
	taskRunner *taskrunner.TaskRunner
	ctx        context.Context
	cancel     context.CancelFunc
}

func New(cfg *Config, logger *slog.Logger) *Agent {
	ctx, cancel := context.WithCancel(context.Background())
	return &Agent{
		config: cfg,
		logger: logger,
		id:     uuid.New().String(),
		ctx:    ctx,
		cancel: cancel,
	}
}

func (a *Agent) Start() error {
	// Load credentials if a file was provided.
	creds, err := loadCredentials(a.config.CredentialsFile)
	if err != nil {
		return fmt.Errorf("loading credentials: %w", err)
	}

	// Connect to server.
	conn, err := grpc.NewClient(a.config.ServerAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return err
	}
	a.conn = conn
	a.client = dcmv1.NewDCMServiceClient(conn)

	// Register with server.
	hostname, _ := os.Hostname()
	resp, err := a.client.Register(a.ctx, &dcmv1.RegisterRequest{
		Agent: &dcmv1.AgentInfo{
			Id:           a.id,
			Environment:  a.config.Environment,
			Hostname:     hostname,
			ServiceTypes: a.config.ServiceTypes,
			Credentials:  creds,
		},
	})
	if err != nil {
		return err
	}
	if !resp.Accepted {
		a.logger.Error("registration rejected")
		return nil
	}
	a.logger.Info("registered with server",
		"agent_id", a.id,
		"environment", a.config.Environment,
		"service_types", a.config.ServiceTypes,
		"heartbeat_ttl", resp.HeartbeatTtlSeconds,
	)

	// Set up providers keyed by service type.
	providers := map[string]provider.Provider{
		"vm": &provider.KubeVirtProvider{},
	}
	a.taskRunner = taskrunner.New(a.id, a.client, providers, a.logger)

	// Start heartbeat and task watcher.
	go a.runHeartbeat()
	go a.watchTasks()

	return nil
}

func (a *Agent) Shutdown() {
	a.cancel()
	if a.conn != nil {
		a.conn.Close()
	}
	a.logger.Info("agent shut down", "agent_id", a.id)
}

func (a *Agent) runHeartbeat() {
	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			_, err := a.client.Heartbeat(a.ctx, &dcmv1.HeartbeatRequest{
				AgentId: a.id,
			})
			if err != nil {
				a.logger.Error("heartbeat failed", "error", err)
			}
		case <-a.ctx.Done():
			return
		}
	}
}

func (a *Agent) watchTasks() {
	delay := reconnectBaseDelay
	for {
		if err := a.ctx.Err(); err != nil {
			return
		}

		stream, err := a.client.WatchResourceTasks(a.ctx, &dcmv1.WatchResourceTasksRequest{
			Environment: a.config.Environment,
		})
		if err != nil {
			a.logger.Error("failed to open task watch stream", "error", err)
			a.sleepWithBackoff(&delay)
			continue
		}

		// Reset backoff on successful connection.
		delay = reconnectBaseDelay
		a.logger.Info("watching for tasks", "environment", a.config.Environment)

		for {
			resp, err := stream.Recv()
			if err != nil {
				a.logger.Error("task watch stream error", "error", err)
				break
			}

			task := protoToTask(resp.Task)
			go a.taskRunner.Run(a.ctx, task)
		}

		// Reconnect with backoff.
		a.sleepWithBackoff(&delay)
	}
}

func (a *Agent) sleepWithBackoff(delay *time.Duration) {
	select {
	case <-time.After(*delay):
	case <-a.ctx.Done():
	}
	*delay = *delay * 2
	if *delay > reconnectMaxDelay {
		*delay = reconnectMaxDelay
	}
}

func protoToTask(p *dcmv1.ResourceTask) *structs.ResourceTask {
	return &structs.ResourceTask{
		ID:            p.Id,
		Environment:   p.Environment,
		ServiceType:   p.ServiceType,
		Params:        p.Params,
		StatusMessage: p.StatusMessage,
		AssignedAgent: p.AssignedAgent,
		Outputs:       p.Outputs,
	}
}

// loadCredentials reads a JSON file containing key-value credential pairs.
// Returns nil map if path is empty.
func loadCredentials(path string) (map[string]string, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var creds map[string]string
	if err := json.Unmarshal(data, &creds); err != nil {
		return nil, fmt.Errorf("parsing credentials file: %w", err)
	}
	return creds, nil
}
