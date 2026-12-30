.PHONY: test build fmt vet

test:
	go test ./...

build:
	go build -trimpath -ldflags="-s -w" -o dist/psh ./cmd/psh

fmt:
	go fmt ./...

vet:
	go vet ./...
