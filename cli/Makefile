VERSION  ?= dev
GIT_SHA  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
BUILT_AT ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
MODULE   := github.com/sorolens/sorolens/cli/cmd
LDFLAGS  := -ldflags "-X $(MODULE).Version=$(VERSION) -X $(MODULE).GitSHA=$(GIT_SHA) -X $(MODULE).BuiltAt=$(BUILT_AT)"

.PHONY: build install test lint release-dry-run

build:
	go build $(LDFLAGS) -o sorolens ./

install:
	go install $(LDFLAGS) ./

test:
	go test ./...

lint:
	golangci-lint run

release-dry-run:
	goreleaser release --snapshot --clean
