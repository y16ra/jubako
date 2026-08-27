BINARY := jubako
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test vet fmt clean install

build:
	go build -ldflags '$(LDFLAGS)' -o $(BINARY) ./cmd/jubako

install:
	go install -ldflags '$(LDFLAGS)' ./cmd/jubako

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

clean:
	rm -f $(BINARY)
