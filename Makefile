.PHONY: fmt vet test build run fast verify clean

BIN := bin/healthpage
DATA_DIR ?= data

fmt:
	gofmt -w cmd internal

vet:
	go vet ./...

test:
	go test ./... -count=1

test-race:
	go test -race ./internal/... -count=1

build:
	go build -o $(BIN) ./cmd/healthpage

# 默认剧本：约 25 秒走完 基线 -> 故障 -> 恢复 -> 100% 放量，使用 ./data 下的 JSON 文件
run: build
	./$(BIN) --data-dir $(DATA_DIR)

# 快速演示：约 10 秒走完完整周期，使用独立数据目录 data-fast
fast: build
	./$(BIN) --fast --data-dir ./data-fast --addr 127.0.0.1:28080 --mock-addr 127.0.0.1:28081

# 端到端核对：构建二进制 + fast 模式 + 临时 JSON 目录 + curl/jq 断言
verify: build
	bash scripts/verify.sh

clean:
	rm -rf bin data-fast
