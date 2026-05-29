package state

import (
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/machacekondra/dcm/internal/structs"
)

type Store struct {
	mu     sync.RWMutex
	agents map[string]*structs.AgentInfo
	tasks  map[string]*structs.ResourceTask

	watchersMu sync.Mutex
	watchers   map[string][]chan *structs.ResourceTask
}

func New() *Store {
	return &Store{
		agents:   make(map[string]*structs.AgentInfo),
		tasks:    make(map[string]*structs.ResourceTask),
		watchers: make(map[string][]chan *structs.ResourceTask),
	}
}

func (s *Store) UpsertAgent(agent *structs.AgentInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.agents[agent.ID] = agent
}

func (s *Store) GetAgent(id string) (*structs.AgentInfo, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.agents[id]
	return a, ok
}

func (s *Store) ListAgents() []*structs.AgentInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*structs.AgentInfo, 0, len(s.agents))
	for _, a := range s.agents {
		result = append(result, a)
	}
	return result
}

func (s *Store) AgentsForEnvironment(env string) []*structs.AgentInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*structs.AgentInfo
	for _, a := range s.agents {
		if a.Environment == env && a.Status == "ready" {
			result = append(result, a)
		}
	}
	return result
}

func (s *Store) AgentsForServiceType(serviceType string) []*structs.AgentInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*structs.AgentInfo
	for _, a := range s.agents {
		if a.Status != "ready" {
			continue
		}
		for _, st := range a.ServiceTypes {
			if st == serviceType {
				result = append(result, a)
				break
			}
		}
	}
	return result
}

func (s *Store) CreateTask(task *structs.ResourceTask) *structs.ResourceTask {
	s.mu.Lock()
	task.ID = uuid.New().String()
	task.Status = structs.TaskPending
	task.CreatedAt = time.Now()
	task.UpdatedAt = task.CreatedAt
	s.tasks[task.ID] = task
	s.mu.Unlock()

	s.notifyWatchers(task)
	return task
}

func (s *Store) GetTask(id string) (*structs.ResourceTask, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.tasks[id]
	return t, ok
}

func (s *Store) ListTasks(environment string) []*structs.ResourceTask {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*structs.ResourceTask, 0, len(s.tasks))
	for _, t := range s.tasks {
		if environment == "" || t.Environment == environment {
			result = append(result, t)
		}
	}
	return result
}

func (s *Store) UpdateTaskStatus(id string, status structs.TaskStatus, msg string, agentID string, outputs map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[id]
	if !ok {
		return fmt.Errorf("task %s not found", id)
	}
	t.Status = status
	t.StatusMessage = msg
	t.UpdatedAt = time.Now()
	if agentID != "" {
		t.AssignedAgent = agentID
	}
	if outputs != nil {
		t.Outputs = outputs
	}
	return nil
}

func (s *Store) WatchTasks(environment string) (<-chan *structs.ResourceTask, func()) {
	ch := make(chan *structs.ResourceTask, 64)

	s.watchersMu.Lock()
	s.watchers[environment] = append(s.watchers[environment], ch)
	s.watchersMu.Unlock()

	cancel := func() {
		s.watchersMu.Lock()
		defer s.watchersMu.Unlock()
		watchers := s.watchers[environment]
		for i, w := range watchers {
			if w == ch {
				s.watchers[environment] = append(watchers[:i], watchers[i+1:]...)
				close(ch)
				return
			}
		}
	}
	return ch, cancel
}

func (s *Store) notifyWatchers(task *structs.ResourceTask) {
	s.watchersMu.Lock()
	defer s.watchersMu.Unlock()
	for _, ch := range s.watchers[task.Environment] {
		select {
		case ch <- task:
		default:
			// drop if watcher is slow
		}
	}
}

func (s *Store) MarkStaleAgents(ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for _, agent := range s.agents {
		if agent.Status == "ready" && now.Sub(agent.LastHeartbeat) > ttl {
			agent.Status = "disconnected"
		}
	}
}
