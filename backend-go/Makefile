# Comandos do backend Go. Testes de integração exigem TEST_DATABASE_URL (PostgreSQL descartável).
TEST_DATABASE_URL ?=
STATICCHECK ?= $(shell go env GOPATH)/bin/staticcheck

.PHONY: fmt vet lint test test-integration cover build migrate check

fmt:
	gofmt -w ./cmd ./internal

vet:
	go vet ./...

lint: vet
	@if [ -x "$(STATICCHECK)" ]; then "$(STATICCHECK)" ./...; else echo "staticcheck não instalado: go install honnef.co/go/tools/cmd/staticcheck@2024.1.1"; fi

# Só testes unitários: os de integração são pulados sem TEST_DATABASE_URL.
test:
	TEST_DATABASE_URL= go test ./...

test-integration:
	@if [ -z "$(TEST_DATABASE_URL)" ]; then echo "defina TEST_DATABASE_URL"; exit 1; fi
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -count=1 ./...

cover:
	go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out | tail -1

build:
	go build -o bin/server ./cmd/server && go build -o bin/migrate ./cmd/migrate

migrate:
	go run ./cmd/migrate

check: lint test build
