BINARY       := nasa-meteorites-mcp
MIN_COVERAGE := 95.0
FUZZTIME     ?= 20s

.PHONY: all check build install lint test cover fuzz vuln test-live smoke image clean
all: check build

check: lint cover vuln ## everything a pull request must pass, except fuzzing

build:
	go build -trimpath -o bin/$(BINARY) ./cmd/$(BINARY)

install:
	go install -trimpath ./cmd/$(BINARY)

lint:
	go mod tidy -diff
	golangci-lint run

test:
	go test -race -shuffle=on ./...

cover: ## tests with the coverage gate
	go test -race -shuffle=on -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...
	./scripts/coverage-gate.sh coverage.out $(MIN_COVERAGE)

fuzz:
	go test ./internal/meteorite -run '^$$' -fuzz FuzzParseCSV -fuzztime $(FUZZTIME)

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

test-live: ## the tools against the real NASA services
	go test -tags live -run TestLive -count=1 -v ./internal/server

smoke: build ## the real binary over standard input and output
	./scripts/smoke.sh ./bin/$(BINARY)

image:
	docker build -t $(BINARY) .

clean:
	rm -rf bin dist coverage.out
