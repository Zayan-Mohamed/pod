COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -X github.com/Zayan-Mohamed/pod/internal/version.Commit=$(COMMIT) -X github.com/Zayan-Mohamed/pod/internal/version.Date=$(DATE)

.PHONY: build test check clean

build:
	go build -ldflags "$(LDFLAGS)" -o bin/pod ./cmd/pod

test:
	go test ./...

# The checks AGENT.md requires before a change is reported as done.
check:
	gofmt -l . | (! grep .) || (echo "gofmt needed on the files above" && exit 1)
	go vet ./...
	go test ./...
	go test -race ./...
	go build ./...
	GOOS=linux go build ./...

clean:
	rm -rf bin
