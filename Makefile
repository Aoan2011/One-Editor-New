VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/one-editor-new/one-editor-new/internal/app.Version=$(VERSION)
EXE := $(if $(filter windows,$(shell go env GOOS)),.exe)

.PHONY: build run test fmt fmt-check vet lint clean

build:
	go build -ldflags="$(LDFLAGS)" -o bin/oen$(EXE) ./cmd/oen

run: build
	./bin/oen$(EXE)

test:
	go test ./...

fmt:
	gofmt -w cmd internal

fmt-check:
	@files=$$(gofmt -l cmd internal); if [ -n "$$files" ]; then echo "Not gofmt-formatted:"; echo "$$files"; exit 1; fi

vet:
	go vet ./...

lint: fmt-check vet

clean:
	rm -rf bin/
