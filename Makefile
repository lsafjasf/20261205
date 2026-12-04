# ebudget — 错误预算消耗与可用性控制台（Go 1.24 标准库，零第三方依赖）

PORT ?= 18091
OVERRIDE_FILE ?= $(PWD)/override.json

.PHONY: all build run test vet fmt clean

all: vet test build

build:
	go build -o bin/ebudget .

run:
	PORT=$(PORT) OVERRIDE_FILE=$(OVERRIDE_FILE) go run .

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

clean:
	rm -rf bin
