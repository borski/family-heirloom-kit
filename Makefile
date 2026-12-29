.PHONY: build test

build:
	CGO_ENABLED=0 go build -trimpath -o heirloom ./cmd/heirloom

test:
	go test -race ./...
	bun run build
	bun run verify
	bun run verify:browser
