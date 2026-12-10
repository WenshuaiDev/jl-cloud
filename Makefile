SHELL := /bin/bash

export PATH := $(shell go env GOPATH)/bin:$(PATH)

ROOT_DIR := $(abspath .)
GOLANGCI_CONFIG := $(ROOT_DIR)/.golangci.yaml
COMPOSE_FILE := deployments/dev/docker-compose.yaml
VERSION ?= dev
GIT_COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_LDFLAGS := -X main.gitCommit=$(GIT_COMMIT) -X main.version=$(VERSION)

.PHONY: tools proto proto-verify lint test test-race build verify tidy-check dev-up dev-down dev-smoke dev-logs

tools:
	go install github.com/bufbuild/buf/cmd/buf@v1.75.0
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

proto:
	./scripts/proto-generate.sh

proto-verify:
	./scripts/proto-verify.sh

tidy-check:
	./scripts/check-tidy.sh

lint:
	./scripts/foreach-go-module.sh go vet ./...
	./scripts/foreach-go-module.sh golangci-lint run --config "$(GOLANGCI_CONFIG)" --build-tags integration ./...
	./scripts/check-architecture.sh

test:
	./scripts/foreach-go-module.sh go test ./...

test-race:
	./scripts/foreach-go-module.sh go test -race ./...

build:
	mkdir -p bin
	cd iot-platform/services/iot-access && go build -ldflags "$(BUILD_LDFLAGS)" -o "$(ROOT_DIR)/bin/iot-access" ./cmd/iot-access
	cd iot-platform/services/iot-core && go build -ldflags "$(BUILD_LDFLAGS)" -o "$(ROOT_DIR)/bin/iot-core" ./cmd/iot-core
	cd iot-platform/services/iot-data && go build -ldflags "$(BUILD_LDFLAGS)" -o "$(ROOT_DIR)/bin/iot-data" ./cmd/iot-data

verify: proto-verify tidy-check lint test-race build

dev-up:
	docker compose -f "$(COMPOSE_FILE)" up -d
	./scripts/dev-wait.sh

dev-down:
	docker compose -f "$(COMPOSE_FILE)" down

dev-smoke:
	go test -C iot-platform/integration -tags=integration ./... -count=1

dev-logs:
	docker compose -f "$(COMPOSE_FILE)" logs -f
