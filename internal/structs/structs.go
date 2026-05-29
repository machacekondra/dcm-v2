package structs

import "time"

type TaskStatus string

const (
	TaskPending   TaskStatus = "pending"
	TaskStarted   TaskStatus = "started"
	TaskSucceeded TaskStatus = "succeeded"
	TaskFailed    TaskStatus = "failed"
)

type ResourceTask struct {
	ID            string            `json:"id"`
	Environment   string            `json:"environment"`
	ServiceType   string            `json:"service_type"`
	Params        map[string]string `json:"params,omitempty"`
	Status        TaskStatus        `json:"status"`
	StatusMessage string            `json:"status_message,omitempty"`
	AssignedAgent string            `json:"assigned_agent,omitempty"`
	Outputs       map[string]string `json:"outputs,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

type AgentInfo struct {
	ID            string            `json:"id"`
	Environment   string            `json:"environment"`
	Hostname      string            `json:"hostname"`
	Capabilities  map[string]string `json:"capabilities,omitempty"`
	ServiceTypes  []string          `json:"service_types"`
	Credentials   map[string]string `json:"credentials,omitempty"`
	Status        string            `json:"status"`
	LastHeartbeat time.Time         `json:"last_heartbeat"`
}
