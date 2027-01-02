package scheduler

import (
	"testing"

	"orion-project/internal/jobs"
	"orion-project/internal/registry"
)

func TestPickFirstFit(t *testing.T) {
	makeNodes := func(firstAlive bool) []registry.Node {
		return []registry.Node{
			{
				ID:       "agent-1",
				CPUTotal: 4,
				MemTotal: 4096,
				Alive:    firstAlive,
			},
			{
				ID:       "agent-2",
				CPUTotal: 8,
				MemTotal: 8192,
				Alive:    true,
			},
		}
	}

	tests := []struct {
		name       string
		nodes      []registry.Node
		activeJobs []jobs.Job
		req        Request
		wantID     string
		wantOK     bool
	}{
		{
			name:   "both alive and fit picks first node",
			nodes:  makeNodes(true),
			req:    Request{CPU: 2, MemMiB: 1024},
			wantID: "agent-1",
			wantOK: true,
		},
		{
			name:   "first offline skips to second",
			nodes:  makeNodes(false),
			req:    Request{CPU: 2, MemMiB: 1024},
			wantID: "agent-2",
			wantOK: true,
		},
		{
			name:  "first filled by active job skips to second",
			nodes: makeNodes(true),
			activeJobs: []jobs.Job{
				{ID: "j1", NodeID: "agent-1", CPU: 3, MemMiB: 1024, Status: jobs.StatusAssigned},
			},
			req:    Request{CPU: 2, MemMiB: 1024},
			wantID: "agent-2",
			wantOK: true,
		},
		{
			name:  "completed job does not reserve resources",
			nodes: makeNodes(true),
			activeJobs: []jobs.Job{
				{ID: "j1", NodeID: "agent-1", CPU: 4, MemMiB: 4096, Status: jobs.StatusCompleted},
			},
			req:    Request{CPU: 2, MemMiB: 1024},
			wantID: "agent-1",
			wantOK: true,
		},
		{
			name:  "CPU fits but RAM does not on first node",
			nodes: makeNodes(true),
			activeJobs: []jobs.Job{
				{ID: "j1", NodeID: "agent-1", CPU: 1, MemMiB: 3500, Status: jobs.StatusRunning},
			},
			req:    Request{CPU: 2, MemMiB: 1024},
			wantID: "agent-2",
			wantOK: true,
		},
		{
			name:  "exact remaining fit succeeds",
			nodes: makeNodes(true),
			activeJobs: []jobs.Job{
				{ID: "j1", NodeID: "agent-1", CPU: 2, MemMiB: 3072, Status: jobs.StatusAssigned},
			},
			req:    Request{CPU: 2, MemMiB: 1024},
			wantID: "agent-1",
			wantOK: true,
		},
		{
			name:   "no node has enough CPU",
			nodes:  makeNodes(true),
			req:    Request{CPU: 16, MemMiB: 1024},
			wantID: "",
			wantOK: false,
		},
		{
			name:   "empty node list returns false",
			nodes:  nil,
			req:    Request{CPU: 1, MemMiB: 512},
			wantID: "",
			wantOK: false,
		},
		{
			name:   "negative request rejected",
			nodes:  makeNodes(true),
			req:    Request{CPU: -1, MemMiB: 512},
			wantID: "",
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := PickFirstFit(tc.nodes, tc.activeJobs, tc.req)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (got node %q)", ok, tc.wantOK, got.ID)
			}
			if got.ID != tc.wantID {
				t.Errorf("got node %q, want %q", got.ID, tc.wantID)
			}
		})
	}
}