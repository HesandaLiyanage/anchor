.PHONY: build test test-unit test-e2e lint vet clean compose-up compose-down

BIN_DIR := ./bin

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/anchor-server ./cmd/anchor-server
	go build -o $(BIN_DIR)/anchor-worker ./cmd/anchor-worker
	go build -o $(BIN_DIR)/anchor-fakellm ./cmd/anchor-fakellm
	go build -o $(BIN_DIR)/anchor-effects ./cmd/anchor-effects

vet:
	go vet ./...

lint:
	golangci-lint run ./...

test-unit:
	go test -race -count=1 ./internal/... ./client/... .

test-e2e:
	go test -race -v -count=1 -timeout=5m ./test/e2e/...

test: test-unit test-e2e

compose-up:
	docker compose up -d

compose-down:
	docker compose down -v

clean:
	rm -rf $(BIN_DIR)
