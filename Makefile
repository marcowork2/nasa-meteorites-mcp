MIN_COVERAGE := 95.0
FUZZTIME     ?= 20s

.PHONY: all check lint test cover fuzz vuln clean
all: check

check: lint cover vuln ## everything a pull request must pass, except fuzzing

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

clean:
	rm -rf bin dist coverage.out
