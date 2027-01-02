package scheduler

import (
	"orion-project/internal/jobs"
	"orion-project/internal/registry"
)

// Request describes the resources a new job needs in order to be placed.
type Request struct {
	CPU    float64
	MemMiB int64
}

// PickFirstFit scans nodes in order and returns the first alive node that has
// enough remaining CPU and memory after accounting for activeJobs.
// Returns an empty Node and false if no node can fit the request.
func PickFirstFit(nodes []registry.Node, activeJobs []jobs.Job, req Request) (registry.Node, bool) {
	if req.CPU < 0 || req.MemMiB < 0 {
		return registry.Node{}, false
	}

	usedCPU := make(map[string]float64)
	usedMem := make(map[string]int64)

	for _, job := range activeJobs {
		if job.NodeID == "" || !job.Status.IsActive() {
			continue
		}
		usedCPU[job.NodeID] += job.CPU
		usedMem[job.NodeID] += job.MemMiB
	}

	for _, node := range nodes {
		if !node.Alive {
			continue
		}

		availCPU := node.CPUTotal - usedCPU[node.ID]
		availMem := node.MemTotal - usedMem[node.ID]

		if availCPU >= req.CPU && availMem >= req.MemMiB {
			return node, true
		}
	}

	return registry.Node{}, false
}