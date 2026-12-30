.PHONY: build test parity

build:
	CGO_ENABLED=0 go build -trimpath -o heirloom ./cmd/heirloom

# bun run verify discovers the parity test along with the rest of the suite.
test:
	go test -race ./...
	bun run build
	bun run verify
	bun run verify:browser

parity:
	bun test tests/parity.test.mjs
