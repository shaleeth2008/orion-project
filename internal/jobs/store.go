package jobs

import (
	"errors"
	"sort"
	"sync"
	"time"
)

// Status represents where a job currently is in its lifecycle.
type Status string

const (
	StatusPending   Status = "pending"
	StatusAssigned  Status = "assigned"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
)

// IsActive reports whether a job is currently holding resources on a node.
func (s Status) IsActive() bool {
	return s == StatusAssigned || s == StatusRunning
}

// Job holds the details and current state of one scheduled task.
type Job struct {
	ID        string    `json:"id"`
	Command   string    `json:"command,omitempty"`
	CPU       float64   `json:"cpu"`
	MemMiB    int64     `json:"mem_mib"`
	NodeID    string    `json:"node_id"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

var (
	ErrMissingID   = errors.New("job id is required")
	ErrDuplicateID = errors.New("job already exists")
)

// Store is a thread-safe in-memory notebook of jobs.
type Store struct {
	mu   sync.RWMutex
	jobs map[string]Job
}

// New creates an empty thread-safe job Store.
func New() *Store {
	return &Store{
		jobs: make(map[string]Job),
	}
}

// Add inserts a new job into the store.
// Returns an error if the job ID is empty or already exists.
func (s *Store) Add(j Job) error {
	if j.ID == "" {
		return ErrMissingID
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.jobs[j.ID]; exists {
		return ErrDuplicateID
	}

	now := time.Now()
	if j.Status == "" {
		j.Status = StatusPending
	}
	if j.CreatedAt.IsZero() {
		j.CreatedAt = now
	}
	if j.UpdatedAt.IsZero() {
		j.UpdatedAt = now
	}

	s.jobs[j.ID] = j
	return nil
}

// Get returns a copy of one job by ID and true if it was found.
func (s *Store) Get(id string) (Job, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	j, ok := s.jobs[id]
	return j, ok
}

// UpdateStatus changes a job's status (and assigned node, if provided).
// Returns false if the job ID is not in the store.
func (s *Store) UpdateStatus(id string, status Status, nodeID string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	j, ok := s.jobs[id]
	if !ok {
		return false
	}

	j.Status = status
	if nodeID != "" {
		j.NodeID = nodeID
	}
	j.UpdatedAt = now
	s.jobs[id] = j
	return true
}

// List returns a sorted copy of all jobs in the store.
func (s *Store) List() []Job {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, j)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

// ListActive returns a sorted copy of jobs currently holding resources on nodes.
func (s *Store) ListActive() []Job {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Job, 0)
	for _, j := range s.jobs {
		if j.Status.IsActive() {
			out = append(out, j)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}