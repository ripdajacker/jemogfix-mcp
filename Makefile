.PHONY: build test vet race clean

build:
	go build -o bin/jemogfix-mcp ./cmd/jemogfix-mcp

test:
	go test ./...

vet:
	go vet ./...

race:
	go test -race ./...

clean:
	rm -rf bin
