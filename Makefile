.PHONY: test vet fmt build demo serve route verify records clean

# 要求 Go 1.24+；本机可用 /home/hj/go124/go/bin/go（go1.24.4）或 PATH 中的 go。
GO ?= go
BIN := modelpanel
CONFIG ?= config/routing.json
DATA ?= data
ADDR ?= :8080

test:
	$(GO) test -count=1 ./...

vet:
	$(GO) vet ./...

fmt:
	$(GO) fmt ./...

build:
	$(GO) build -o $(BIN) .

demo: build
	./$(BIN) demo -config $(CONFIG) -data $(DATA)

verify: build
	./$(BIN) verify -config $(CONFIG) -data $(DATA)

records: build
	./$(BIN) records -data $(DATA) -limit 20

serve: build
	./$(BIN) serve -addr $(ADDR) -config $(CONFIG) -data $(DATA)

clean:
	rm -rf $(BIN) data
