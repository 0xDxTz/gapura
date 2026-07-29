.PHONY: build build-panel build-agent run-panel run-agent tidy

build: build-panel build-agent

build-panel:
	go build -o bin/panel ./panel/cmd/panel

build-agent:
	go build -o bin/agent ./agent/cmd/agent

run-panel:
	go run ./panel/cmd/panel

run-agent:
	go run ./agent/cmd/agent

tidy:
	cd panel && go mod tidy
	cd agent && go mod tidy
