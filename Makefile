.PHONY: build test test-unit test-e2e bench scoreboard lint vet clean compose-up compose-down

BIN_DIR := ./bin

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/anchor-server ./cmd/anchor-server
	go build -o $(BIN_DIR)/anchor-worker ./cmd/anchor-worker
	go build -o $(BIN_DIR)/anchor-fakellm ./cmd/anchor-fakellm
	go build -o $(BIN_DIR)/anchor-effects ./cmd/anchor-effects
	go build -o $(BIN_DIR)/anchor-chaos ./cmd/anchor-chaos

scoreboard: build
	$(BIN_DIR)/anchor-chaos -config configs/chaos-smoke.yaml

vet:
	go vet ./...

lint:
	golangci-lint run ./...

test-unit:
	go test -race -count=1 ./internal/... ./client/... .

test-e2e:
	go test -race -v -count=1 -timeout=5m ./test/e2e/...

test: test-unit test-e2e

bench:
	go test -run='^$$' -bench=. -benchmem -count=5 ./internal/engine/... ./internal/adapters/postgres/...

compose-up:
	docker compose up -d

compose-down:
	docker compose down -v

clean:
	rm -rf $(BIN_DIR)
