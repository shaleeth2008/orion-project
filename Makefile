.PHONY: all master agent test clean

all: master agent

master:
	go build -o bin/master ./cmd/master

agent:
	go build -o bin/agent ./cmd/agent

test:
	go test -race ./...

clean: