GO ?= go

.PHONY: build test vet fmt demo serve clean

build:
	$(GO) build ./...

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	$(GO) fmt ./...

demo:
	$(GO) run . -demo-only

serve:
	$(GO) run . -addr :8080

clean:
	rm -rf sloagent
