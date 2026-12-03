.PHONY: check hooks build

check:
	@git ls-files -z "*.go" | xargs -0 gofmt -l | (! grep .)
	go vet ./...
	go test ./...
	GOOS=windows go vet ./...
	GOOS=linux go vet ./...
	bash scripts/check-fixture-pairs.sh
	sh scripts/test-install-review-process.sh
	bash scripts/test-review-noise.sh

hooks:
	go tool -modfile=tools/lefthook.mod lefthook install

build:
	go build -o bin/review-go ./cmd/review

.PHONY: bench cve-bench
bench:
	go run ./cmd/bench

cve-bench:
	go run ./cmd/bench --corpus bench/cve-recall --json ""

# Risk tier of the current branch against main (process/01-risk-tiers.en.md).
.PHONY: tier
tier:
	go run ./cmd/tier --from origin/main --to HEAD

# Validate .goreleaser.yaml with the version pinned in the release workflow.
.PHONY: release-check
release-check:
	go run github.com/goreleaser/goreleaser/v2@v2.20.0 check
