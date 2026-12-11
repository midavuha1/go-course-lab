-include .env
export

.PHONY: run migrate migrate-down generate lint test test-integration

PROTOC ?= $(HOME)/.local/protoc/bin/protoc
PROTOBIN ?= $(HOME)/.local/protobin

run:
	go run ./cmd/trip-service

migrate:
	go tool goose -dir migrations postgres "$(DATABASE_URL)" up

migrate-down:
	go tool goose -dir migrations postgres "$(DATABASE_URL)" down

generate:
	go tool oapi-codegen -config api/oapi-codegen.yaml contracts/openapi/trip-service.openapi.yaml
	mkdir -p $(PROTOBIN)
	GOBIN=$(PROTOBIN) go install google.golang.org/protobuf/cmd/protoc-gen-go google.golang.org/grpc/cmd/protoc-gen-go-grpc
	PATH=$(PROTOBIN):$$PATH $(PROTOC) \
	  --go_out=internal/generated --go_opt=paths=source_relative \
	  --go-grpc_out=internal/generated --go-grpc_opt=paths=source_relative \
	  -I contracts/proto \
	  contracts/proto/trip/v1/trip_service.proto contracts/proto/push/v1/push.proto
	go generate ./internal/...

lint:
	golangci-lint run ./...

test:
	go test -race -count=1 -coverpkg=./internal/domain/...,./internal/usecase/... -coverprofile=coverage.out ./internal/...
	go tool cover -func=coverage.out | tail -n 1

test-integration:
	go test -race -count=2 -tags=integration ./internal/repository/... ./internal/consumer/...