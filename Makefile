.PHONY: build test vet check lint run init clean

BINARY := bin/readme-bot

build: ## Build the readme-bot CLI binary
	go build -o $(BINARY) ./cmd/readme-bot

test: ## Run all unit tests
	go test -v ./...

vet: ## Run go vet across all packages
	go vet ./...

init: build ## Scan the repo and write .readme-bot.yml
	./$(BINARY) init

run: build ## Update README.md marker sections in place
	./$(BINARY) run

check: build ## Fail if README.md marker sections are out of date
	./$(BINARY) check

lint: build ## Check human-written README prose for stale references
	./$(BINARY) lint

clean: ## Remove built binaries
	rm -rf bin/
