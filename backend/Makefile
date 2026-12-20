.PHONY: gen gen-check test vet lint traceability ci

gen:
	go generate ./...

gen-check:
	@before=$$(shasum internal/api/api.gen.go); go generate ./...; after=$$(shasum internal/api/api.gen.go); \
	[ "$$before" = "$$after" ] || { echo "generated code is stale; run make gen"; exit 1; }

test:
	go test -race ./...

vet:
	gofmt -l . | (! grep .) && go vet ./...

lint:
	go tool -modfile=tools.mod staticcheck ./...

# PREFIX limits the check to listed requirement prefixes, e.g. make traceability PREFIX=NFR
traceability:
	go run ./cmd/traceability -prd ../docs/prd.md -roots .,../frontend $(if $(PREFIX),-prefix $(PREFIX))

ci: gen-check vet lint test
	@if [ -n "$(PREFIX)" ]; then $(MAKE) traceability PREFIX=$(PREFIX); fi
