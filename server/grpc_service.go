package server

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/machacekondra/dcm/internal/structs"
	"github.com/machacekondra/dcm/server/state"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	dcmv1 "github.com/machacekondra/dcm/gen/dcm/v1"
)

const heartbeatTTLSeconds = 15

type grpcService struct {
	dcmv1.UnimplementedDCMServiceServer
	state  *state.Store
	logger *slog.Logger
}

func newGRPCService(store *state.Store, logger *slog.Logger) *grpcService {
	return &grpcService{
		state:  store,
		logger: logger,
	}
}

func (s *grpcService) Register(_ context.Context, req *dcmv1.RegisterRequest) (*dcmv1.RegisterResponse, error) {
	if req.Agent == nil || req.Agent.Id == "" || req.Agent.Environment == "" {
		return nil, status.Error(codes.InvalidArgument, "agent id and environment are required")
	}
	if len(req.Agent.ServiceTypes) == 0 {
		return nil, status.Error(codes.InvalidArgument, "at least one service type is required")
	}

	agent := &structs.AgentInfo{
		ID:            req.Agent.Id,
		Environment:   req.Agent.Environment,
		Hostname:      req.Agent.Hostname,
		Capabilities:  req.Agent.Capabilities,
		ServiceTypes:  req.Agent.ServiceTypes,
		Credentials:   req.Agent.Credentials,
		Status:        "ready",
		LastHeartbeat: time.Now(),
	}

	s.state.UpsertAgent(agent)
	s.logger.Info("agent registered",
		"agent_id", agent.ID,
		"environment", agent.Environment,
		"service_types", agent.ServiceTypes,
	)

	return &dcmv1.RegisterResponse{
		Accepted:            true,
		HeartbeatTtlSeconds: heartbeatTTLSeconds,
	}, nil
}

func (s *grpcService) Heartbeat(_ context.Context, req *dcmv1.HeartbeatRequest) (*dcmv1.HeartbeatResponse, error) {
	agent, ok := s.state.GetAgent(req.AgentId)
	if !ok {
		return nil, status.Errorf(codes.NotFound, "agent %s not found", req.AgentId)
	}

	agent.LastHeartbeat = time.Now()
	agent.Status = "ready"
	s.state.UpsertAgent(agent)

	return &dcmv1.HeartbeatResponse{Ok: true}, nil
}

func (s *grpcService) WatchResourceTasks(req *dcmv1.WatchResourceTasksRequest, stream dcmv1.DCMService_WatchResourceTasksServer) error {
	env := req.Environment
	s.logger.Info("agent started watching tasks", "environment", env)

	// Send existing pending tasks first.
	for _, t := range s.state.ListTasks(env) {
		if t.Status == structs.TaskPending {
			if err := stream.Send(&dcmv1.WatchResourceTasksResponse{Task: taskToProto(t)}); err != nil {
				return err
			}
		}
	}

	// Watch for new tasks.
	ch, cancel := s.state.WatchTasks(env)
	defer cancel()

	for {
		select {
		case task, ok := <-ch:
			if !ok {
				return nil
			}
			if err := stream.Send(&dcmv1.WatchResourceTasksResponse{Task: taskToProto(task)}); err != nil {
				return err
			}
		case <-stream.Context().Done():
			s.logger.Info("agent stopped watching tasks", "environment", env)
			return nil
		}
	}
}

func (s *grpcService) UpdateTaskStatus(_ context.Context, req *dcmv1.UpdateTaskStatusRequest) (*dcmv1.UpdateTaskStatusResponse, error) {
	taskStatus := protoToTaskStatus(req.Status)
	if err := s.state.UpdateTaskStatus(req.TaskId, taskStatus, req.Message, req.AgentId, req.Outputs); err != nil {
		return nil, status.Error(codes.NotFound, err.Error())
	}

	s.logger.Info("task status updated",
		"task_id", req.TaskId,
		"status", taskStatus,
		"agent_id", req.AgentId,
	)

	return &dcmv1.UpdateTaskStatusResponse{Ok: true}, nil
}

func (s *grpcService) CreateTask(_ context.Context, req *dcmv1.CreateTaskRequest) (*dcmv1.CreateTaskResponse, error) {
	if req.ServiceType == "" {
		return nil, status.Error(codes.InvalidArgument, "service_type is required")
	}

	agents := s.state.AgentsForServiceType(req.ServiceType)
	if len(agents) == 0 {
		return nil, status.Errorf(codes.FailedPrecondition, "no agents available for service type: %s", req.ServiceType)
	}
	selected := agents[rand.IntN(len(agents))]

	task := &structs.ResourceTask{
		ServiceType: req.ServiceType,
		Params:      req.Params,
		Environment: selected.Environment,
	}
	created := s.state.CreateTask(task)

	s.logger.Info("task created",
		"task_id", created.ID,
		"service_type", created.ServiceType,
		"environment", created.Environment,
	)

	return &dcmv1.CreateTaskResponse{Task: taskToProto(created)}, nil
}

func (s *grpcService) GetTask(_ context.Context, req *dcmv1.GetTaskRequest) (*dcmv1.GetTaskResponse, error) {
	t, ok := s.state.GetTask(req.TaskId)
	if !ok {
		return nil, status.Errorf(codes.NotFound, "task %s not found", req.TaskId)
	}
	return &dcmv1.GetTaskResponse{Task: taskToProto(t)}, nil
}

func (s *grpcService) ListTasks(_ context.Context, req *dcmv1.ListTasksRequest) (*dcmv1.ListTasksResponse, error) {
	tasks := s.state.ListTasks(req.Environment)
	protoTasks := make([]*dcmv1.ResourceTask, len(tasks))
	for i, t := range tasks {
		protoTasks[i] = taskToProto(t)
	}
	return &dcmv1.ListTasksResponse{Tasks: protoTasks}, nil
}

func (s *grpcService) ListAgents(_ context.Context, _ *dcmv1.ListAgentsRequest) (*dcmv1.ListAgentsResponse, error) {
	agents := s.state.ListAgents()
	protoAgents := make([]*dcmv1.AgentInfo, len(agents))
	for i, a := range agents {
		protoAgents[i] = &dcmv1.AgentInfo{
			Id:           a.ID,
			Environment:  a.Environment,
			Hostname:     a.Hostname,
			Capabilities: a.Capabilities,
			ServiceTypes: a.ServiceTypes,
		}
	}
	return &dcmv1.ListAgentsResponse{Agents: protoAgents}, nil
}

// Conversion helpers

func taskToProto(t *structs.ResourceTask) *dcmv1.ResourceTask {
	return &dcmv1.ResourceTask{
		Id:            t.ID,
		Environment:   t.Environment,
		ServiceType:   t.ServiceType,
		Params:        t.Params,
		Status:        taskStatusToProto(t.Status),
		StatusMessage: t.StatusMessage,
		AssignedAgent: t.AssignedAgent,
		Outputs:       t.Outputs,
		CreatedAt:     t.CreatedAt.Unix(),
		UpdatedAt:     t.UpdatedAt.Unix(),
	}
}

func taskStatusToProto(s structs.TaskStatus) dcmv1.TaskStatus {
	switch s {
	case structs.TaskPending:
		return dcmv1.TaskStatus_TASK_STATUS_PENDING
	case structs.TaskStarted:
		return dcmv1.TaskStatus_TASK_STATUS_STARTED
	case structs.TaskSucceeded:
		return dcmv1.TaskStatus_TASK_STATUS_SUCCEEDED
	case structs.TaskFailed:
		return dcmv1.TaskStatus_TASK_STATUS_FAILED
	default:
		return dcmv1.TaskStatus_TASK_STATUS_UNSPECIFIED
	}
}

func protoToTaskStatus(s dcmv1.TaskStatus) structs.TaskStatus {
	switch s {
	case dcmv1.TaskStatus_TASK_STATUS_PENDING:
		return structs.TaskPending
	case dcmv1.TaskStatus_TASK_STATUS_STARTED:
		return structs.TaskStarted
	case dcmv1.TaskStatus_TASK_STATUS_SUCCEEDED:
		return structs.TaskSucceeded
	case dcmv1.TaskStatus_TASK_STATUS_FAILED:
		return structs.TaskFailed
	default:
		return structs.TaskPending
	}
}
