package server

import (
	"encoding/json"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strings"

	"github.com/machacekondra/dcm/internal/structs"
	"github.com/machacekondra/dcm/server/state"
)

type httpAPI struct {
	state  *state.Store
	logger *slog.Logger
}

func newHTTPAPI(store *state.Store, logger *slog.Logger) *httpAPI {
	return &httpAPI{state: store, logger: logger}
}

func (h *httpAPI) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/tasks", h.createTask)
	mux.HandleFunc("GET /api/v1/tasks", h.listTasks)
	mux.HandleFunc("GET /api/v1/tasks/", h.getTask)
	mux.HandleFunc("GET /api/v1/agents", h.listAgents)
	return mux
}

type createTaskReq struct {
	ServiceType string            `json:"service_type"`
	Params      map[string]string `json:"params,omitempty"`
}

func (h *httpAPI) createTask(w http.ResponseWriter, r *http.Request) {
	var req createTaskReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.ServiceType == "" {
		http.Error(w, "service_type is required", http.StatusBadRequest)
		return
	}

	agents := h.state.AgentsForServiceType(req.ServiceType)
	if len(agents) == 0 {
		http.Error(w, "no agents available for service type: "+req.ServiceType, http.StatusServiceUnavailable)
		return
	}
	selected := agents[rand.IntN(len(agents))]

	task := &structs.ResourceTask{
		ServiceType: req.ServiceType,
		Params:      req.Params,
		Environment: selected.Environment,
	}
	created := h.state.CreateTask(task)

	h.logger.Info("task created via HTTP",
		"task_id", created.ID,
		"service_type", created.ServiceType,
		"environment", created.Environment,
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(created)
}

func (h *httpAPI) listTasks(w http.ResponseWriter, r *http.Request) {
	env := r.URL.Query().Get("environment")
	tasks := h.state.ListTasks(env)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(tasks)
}

func (h *httpAPI) getTask(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/v1/tasks/")
	if id == "" {
		http.Error(w, "task id is required", http.StatusBadRequest)
		return
	}

	task, ok := h.state.GetTask(id)
	if !ok {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(task)
}

func (h *httpAPI) listAgents(w http.ResponseWriter, _ *http.Request) {
	agents := h.state.ListAgents()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(agents)
}
