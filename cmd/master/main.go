package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"orion-project/internal/api"
	"orion-project/internal/jobs"
	"orion-project/internal/registry"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address for Orion master")
	flag.Parse()

	reg := registry.New()
	jobStore := jobs.New()

	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for now := range ticker.C {
			for _, id := range reg.MarkOffline(now, 10*time.Second) {
				log.Printf("node offline: %s", id)
			}
		}
	}()

	apiSrv := api.New(reg, jobStore)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           apiSrv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("orion master listening on %s", *addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("master server failed: %v", err)
	}
}