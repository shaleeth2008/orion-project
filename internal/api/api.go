package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"orion-project/internal/jobs"
	"orion-project/internal/registry"
	"orion-project/internal/scheduler"
)

type Server struct {
	reg       *registry.Registry
	jobs      *jobs.Store
	schedMu   sync.Mutex
	nextJobID int
}

func New(reg *registry.Registry, jobStore *jobs.Store) *Server {
	return &Server{
		reg:  reg,
		jobs: jobStore,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/register", s.register)
	mux.HandleFunc("/heartbeat", s.heartbeat)
	mux.HandleFunc("/nodes", s.nodes)
	mux.HandleFunc("POST /jobs", s.createJob)
	mux.HandleFunc("GET /jobs", s.listJobs)
	mux.HandleFunc("GET /jobs/{id}", s.getJob)
	return mux
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var n registry.Node
	if err := json.NewDecoder(r.Body).Decode(&n); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if n.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing node id"})
		return
	}

	n.LastSeen = time.Now()
	s.reg.Upsert(n)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type heartbeatRequest struct {
	ID      string   `json:"id"`
	CPUFree *float64 `json:"cpu_free,omitempty"`
	MemFree *int64   `json:"mem_free,omitempty"`
}

func (s *Server) heartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req heartbeatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing node id"})
		return
	}

	if ok := s.reg.UpdateHeartbeat(req.ID, req.CPUFree, req.MemFree, time.Now()); !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown node"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) nodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	writeJSON(w, http.StatusOK, s.reg.List())
}

type createJobRequest struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Image   string   `json:"image"`
	Command string   `json:"command"`
	CPU     float64  `json:"cpu"`
	Mem     int64    `json:"mem"`
	MemMiB  int64    `json:"mem_mib"`
	Peers   []string `json:"peers"`
}

func (s *Server) createJob(w http.ResponseWriter, r *http.Request) {
	var req createJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}

	if req.ID == "" && req.Name == "" && req.Command == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing job id or name"})
		return
	}
	if req.CPU <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cpu must be greater than 0"})
		return
	}
	if req.Mem < 0 || req.MemMiB < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "memory cannot be negative"})
		return
	}

	memMiB := req.MemMiB
	if memMiB == 0 && req.Mem > 0 {
		memMiB = req.Mem
	}

	command := req.Command
	if command == "" {
		if req.Name != "" && req.Image != "" {
			command = fmt.Sprintf("%s (%s)", req.Name, req.Image)
		} else {
			command = req.Name
		}
	}

	s.schedMu.Lock()
	defer s.schedMu.Unlock()

	id := req.ID
	if id == "" {
		s.nextJobID++
		id = fmt.Sprintf("job-%d", s.nextJobID)
	}

	nodes := s.reg.List()
	activeJobs := s.jobs.ListActive()
	picked, ok := scheduler.PickFirstFit(nodes, activeJobs, scheduler.Request{
		CPU:    req.CPU,
		MemMiB: memMiB,
	})

	now := time.Now()
	j := jobs.Job{
		ID:        id,
		Command:   command,
		CPU:       req.CPU,
		MemMiB:    memMiB,
		Status:    jobs.StatusPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if ok {
		j.NodeID = picked.ID
		j.Status = jobs.StatusAssigned
	}

	if err := s.jobs.Add(j); err != nil {
		if errors.Is(err, jobs.ErrDuplicateID) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, j)
}

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.jobs.List())
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	j, ok := s.jobs.Get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "job not found"})
		return
	}
	writeJSON(w, http.StatusOK, j)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}