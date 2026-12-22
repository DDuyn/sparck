.PHONY: help run fresh check build
.DEFAULT_GOAL := help

# Leaves out the native part of the Copilot SDK, which Sparck does not use.
TAGS := -tags copilot_no_inprocess

help: ## Show this help
	@grep -E '^[a-z]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  make %-8s %s\n", $$1, $$2}'

run: ## Start Sparck with the repo's sparck.yaml
	go run $(TAGS) ./cmd/sparck serve

fresh: ## Start Sparck as a first-time user (wipes .sparck/fresh/)
	scripts/fresh.sh

check: ## gofmt, go vet and go test -race (same as CI)
	scripts/check.sh

build: ## Build ./sparck
	go build $(TAGS) -o sparck ./cmd/sparck
