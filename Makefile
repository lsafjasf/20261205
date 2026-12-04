GO ?= go
BIN := bin/driftctl
DATA ?= drift-data
ADDR ?= :18180

.PHONY: build test vet fmt demo serve mock verify clean

build:
	$(GO) build -o $(BIN) ./cmd/driftctl

test:
	$(GO) test ./... -count=1

vet:
	$(GO) vet ./...

fmt:
	$(GO) fmt ./...

demo: build
	./$(BIN) demo --data $(DATA)

serve: build
	./$(BIN) serve --data $(DATA) --addr $(ADDR)

mock: build
	./$(BIN) mock --addr 127.0.0.1:18181

verify:
	bash scripts/verify.sh

clean:
	rm -f $(BIN)
	rm -rf drift-data /tmp/drift-verify-*
