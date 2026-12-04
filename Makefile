GO ?= go

.PHONY: build run test vet fmt clean

build:
	$(GO) build -o bin/unit-econ ./cmd/unit-econ

run:
	$(GO) run ./cmd/unit-econ -addr :8080 -data data

test:
	$(GO) test ./... -count=1

vet:
	$(GO) vet ./...

fmt:
	$(GO) fmt ./...

clean:
	rm -f bin/unit-econ
