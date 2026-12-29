package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"

	"orion-project/internal/registry"
)

type heartbeatPayload struct {
	ID      string  `json:"id"`
	CPUFree float64 `json:"cpu_free"`
	MemFree int64   `json:"mem_free"`
}

func main() {
	id := flag.String("id", "", "unique agent ID (required)")
	master := flag.String("master", "http://localhost:8080", "master base URL")
	addr := flag.String("addr", "127.0.0.1:9001", "agent advertised address")
	flag.Parse()

	if *id == "" {
		log.Fatal("error: -id flag is required")
	}

	masterURL := strings.TrimRight(*master, "/")
	client := &http.Client{Timeout: 5 * time.Second}

	// Inside WSL, both local agents read the same host CPU/RAM—that's expected.
	cpuTotal, memTotalMiB, cpuFree, memFreeMiB, err := sampleResources()
	if err != nil {
		log.Fatalf("agent %s failed to sample resources: %v", *id, err)
	}

	node := registry.Node{
		ID:       *id,
		Addr:     *addr,
		CPUTotal: cpuTotal,
		CPUFree:  cpuFree,
		MemTotal: memTotalMiB,
		MemFree:  memFreeMiB,
	}

	if err := registerWithRetry(client, masterURL+"/register", node, 5, time.Second); err != nil {
		log.Fatalf("agent %s failed to register: %v", *id, err)
	}
	log.Printf("agent %s registered with master at %s", *id, masterURL)

	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		_, _, cpuFree, memFreeMiB, err := sampleResources()
		if err != nil {
			log.Printf("sample resources failed: %v", err)
			continue
		}
		hb := heartbeatPayload{
			ID:      *id,
			CPUFree: cpuFree,
			MemFree: memFreeMiB,
		}
		status, err := postJSON(client, masterURL+"/heartbeat", hb)
		if err != nil {
			log.Printf("heartbeat failed (status=%d): %v", status, err)
			continue
		}
		log.Printf("heartbeat sent for %s", *id)
	}
}

func registerWithRetry(client *http.Client, url string, node registry.Node, attempts int, delay time.Duration) error {
	var lastErr error
	for i := 1; i <= attempts; i++ {
		_, err := postJSON(client, url, node)
		if err == nil {
			return nil
		}
		lastErr = err
		log.Printf("register attempt %d/%d failed: %v", i, attempts, err)
		if i < attempts {
			time.Sleep(delay)
		}
	}
	return fmt.Errorf("exhausted %d attempts: %w", attempts, lastErr)
}

func postJSON(client *http.Client, url string, body any) (int, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}

	resp, err := client.Post(url, "application/json", bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return resp.StatusCode, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	return resp.StatusCode, nil
}

func sampleResources() (cpuTotal float64, memTotalMiB int64, cpuFree float64, memFreeMiB int64, err error) {
	cores, err := cpu.Counts(true)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	cpuTotal = float64(cores)

	pcts, err := cpu.Percent(0, false)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	busy := 0.0
	if len(pcts) > 0 {
		busy = pcts[0]
	}
	cpuFree = cpuTotal * (1 - busy/100.0)
	if cpuFree < 0 {
		cpuFree = 0
	}

	vm, err := mem.VirtualMemory()
	if err != nil {
		return 0, 0, 0, 0, err
	}
	const bytesPerMiB = 1024 * 1024
	memTotalMiB = int64(vm.Total / bytesPerMiB)
	memFreeMiB = int64(vm.Available / bytesPerMiB)
	return cpuTotal, memTotalMiB, cpuFree, memFreeMiB, nil
}
