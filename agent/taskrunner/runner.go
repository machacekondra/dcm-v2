package taskrunner

import (
	"context"
	"log/slog"

	dcmv1 "github.com/machacekondra/dcm/gen/dcm/v1"
	"github.com/machacekondra/dcm/internal/structs"
	"github.com/machacekondra/dcm/agent/provider"
)

type TaskRunner struct {
	agentID   string
	providers map[string]provider.Provider
	client    dcmv1.DCMServiceClient
	logger    *slog.Logger
}

func New(agentID string, client dcmv1.DCMServiceClient, providers map[string]provider.Provider, logger *slog.Logger) *TaskRunner {
	return &TaskRunner{
		agentID:   agentID,
		providers: providers,
		client:    client,
		logger:    logger,
	}
}

func (r *TaskRunner) Run(ctx context.Context, task *structs.ResourceTask) {
	r.logger.Info("executing task",
		"task_id", task.ID,
		"service_type", task.ServiceType,
		"environment", task.Environment,
	)

	// Report started.
	r.updateStatus(ctx, task.ID, dcmv1.TaskStatus_TASK_STATUS_STARTED, "task execution started", nil)

	// Find provider by service type.
	p, ok := r.providers[task.ServiceType]
	if !ok {
		r.updateStatus(ctx, task.ID, dcmv1.TaskStatus_TASK_STATUS_FAILED,
			"no provider for service type: "+task.ServiceType, nil)
		return
	}

	// Execute.
	result, err := p.Execute(ctx, task)
	if err != nil {
		r.updateStatus(ctx, task.ID, dcmv1.TaskStatus_TASK_STATUS_FAILED, err.Error(), nil)
		return
	}

	if !result.Success {
		r.updateStatus(ctx, task.ID, dcmv1.TaskStatus_TASK_STATUS_FAILED, result.Message, result.Outputs)
		return
	}

	r.updateStatus(ctx, task.ID, dcmv1.TaskStatus_TASK_STATUS_SUCCEEDED, result.Message, result.Outputs)
	r.logger.Info("task completed", "task_id", task.ID, "status", "succeeded")
}

func (r *TaskRunner) updateStatus(ctx context.Context, taskID string, status dcmv1.TaskStatus, msg string, outputs map[string]string) {
	_, err := r.client.UpdateTaskStatus(ctx, &dcmv1.UpdateTaskStatusRequest{
		TaskId:  taskID,
		AgentId: r.agentID,
		Status:  status,
		Message: msg,
		Outputs: outputs,
	})
	if err != nil {
		r.logger.Error("failed to update task status", "task_id", taskID, "error", err)
	}
}
