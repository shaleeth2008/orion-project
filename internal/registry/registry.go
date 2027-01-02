package registry

import (
	"sort"
	"sync"
	"time"
)

type Node struct {
	ID       string    `json:"id"`
	Addr     string    `json:"addr"`
	CPUTotal float64   `json:"cpu_total"`
	CPUFree  float64   `json:"cpu_free"`
	MemTotal int64     `json:"mem_total"`
	MemFree  int64     `json:"mem_free"`
	LastSeen time.Time `json:"last_seen"`
	Alive    bool      `json:"alive"`
	RegOrder int       `json:"reg_order"`
}

type Registry struct {
	mu      sync.RWMutex
	nodes   map[string]Node
	nextOrd int
}

// New creates an empty thread-safe Registry.
func New() *Registry {
	return &Registry{
		nodes: make(map[string]Node),
	}
}

// Upsert inserts a new node (assigning the next RegOrder) or replaces an
// existing node with the same ID while preserving its original RegOrder.
func (r *Registry) Upsert(n Node) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if existing, ok := r.nodes[n.ID]; ok {
		n.RegOrder = existing.RegOrder
	} else {
		n.RegOrder = r.nextOrd
		r.nextOrd++
	}
	n.Alive = true
	r.nodes[n.ID] = n
}

// UpdateHeartbeat refreshes LastSeen (and optionally free resources) for an existing node.
// Returns false if the node ID is not registered.
func (r *Registry) UpdateHeartbeat(id string, cpuFree *float64, memFree *int64, seen time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	n, ok := r.nodes[id]
	if !ok {
		return false
	}
	n.LastSeen = seen
	if cpuFree != nil {
		n.CPUFree = *cpuFree
	}
	if memFree != nil {
		n.MemFree = *memFree
	}
	n.Alive = true
	r.nodes[id] = n
	return true
}

// List returns a snapshot slice of all nodes ordered by registration order
// without exposing the internal map.
func (r *Registry) List() []Node {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]Node, 0, len(r.nodes))
	for _, n := range r.nodes {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].RegOrder < out[j].RegOrder
	})
	return out
}

// MarkOffline marks any alive node whose LastSeen is older than timeout as offline.
// It returns the IDs that switched from alive to offline during this check.
func (r *Registry) MarkOffline(now time.Time, timeout time.Duration) []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	var wentOffline []string
	for id, n := range r.nodes {
		if n.Alive && now.Sub(n.LastSeen) > timeout {
			n.Alive = false
			r.nodes[id] = n
			wentOffline = append(wentOffline, id)
		}
	}
	return wentOffline
}