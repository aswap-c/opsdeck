.PHONY: run build test

run:
	go run .

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o opsdeck .

test:
	go test ./...
