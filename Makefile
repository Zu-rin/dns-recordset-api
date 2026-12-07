.PHONY: build build-api build-xfrer generate test lint migrate-up migrate-down playground-up playground-down playground-test

build: build-api build-xfrer

build-api:
	go build -o bin/api ./cmd/api

build-xfrer:
	go build -o bin/xfrer ./cmd/xfrer

generate:
	oapi-codegen -generate echo-server,models,spec -package api -o internal/api/gen.go api/openapi.yaml

test:
	go test ./... -v

# Pinned with go run so that no global install is needed
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

lint:
	$(GOLANGCI_LINT) run ./...

migrate-up:
	go run ./cmd/migrate -direction up

migrate-down:
	go run ./cmd/migrate -direction down

docker-build:
	docker build -f Dockerfile.api -t dnsaas-api .
	docker build -f Dockerfile.xfrer -t dnsaas-xfrer .

playground-up:
	docker compose -f playground/docker-compose.yaml up --build -d

playground-down:
	docker compose -f playground/docker-compose.yaml down -v

playground-test:
	python3 playground/e2e_test.py
