.PHONY: run fresh check build

run: ## Start Sparck with the repo's sparck.yaml
	go run ./cmd/sparck serve

fresh: ## Start Sparck as a first-time user (wipes .sparck/fresh/)
	scripts/fresh.sh

check: ## gofmt, go vet and go test -race (same as CI)
	scripts/check.sh

build: ## Build ./sparck
	go build -o sparck ./cmd/sparck
