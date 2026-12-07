.PHONY: build build-api build-xfrer generate test lint migrate-up migrate-down docker-build playground-up playground-down playground-test

build: build-api build-xfrer

build-api:
	go build -o bin/api ./cmd/api

build-xfrer:
	go build -o bin/xfrer ./cmd/xfrer

# Tools are pinned with go run so that no global install is needed
OAPI_CODEGEN ?= go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.0
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

generate:
	$(OAPI_CODEGEN) -generate echo-server,models,spec -package api -o internal/api/gen.go api/openapi.yaml

test:
	go test ./... -v

lint:
	$(GOLANGCI_LINT) run ./...

migrate-up:
	go run ./cmd/migrate -direction up

migrate-down:
	go run ./cmd/migrate -direction down

docker-build:
	docker build -f Dockerfile.api -t dnsaas-api .
	docker build -f Dockerfile.xfrer -t dnsaas-xfrer .
	docker build -f Dockerfile.migrate -t dnsaas-migrate .

playground-up:
	docker compose -f playground/docker-compose.yaml up --build -d

playground-down:
	docker compose -f playground/docker-compose.yaml down -v

playground-test:
	python3 playground/e2e_test.py
