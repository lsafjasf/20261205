.PHONY: fmt vet test build eval verify serve check

GO ?= go
ARTIFACTS ?= artifacts
ADDR ?= 127.0.0.1:8080

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

test:
	$(GO) test ./... -count=1

build:
	$(GO) build -o bin/citeguard ./cmd/citeguard

eval:
	$(GO) run ./cmd/citeguard eval -artifacts $(ARTIFACTS)

verify:
	$(GO) run ./cmd/citeguard verify -artifacts $(ARTIFACTS)

serve:
	$(GO) run ./cmd/citeguard serve -artifacts $(ARTIFACTS) -addr $(ADDR)

check: fmt vet test build
	@echo "check OK"
