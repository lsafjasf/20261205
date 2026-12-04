.PHONY: help fmt vet test race build demo serve mock verify clean

BIN := bin/audit-export
DATA ?= artifacts/audit
ADDR ?= 127.0.0.1:8080
MOCK_ADDR ?= 127.0.0.1:18091

help: ## 列出常用目标
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

fmt: ## 格式化代码
	gofmt -w cmd internal

vet: ## go vet 静态检查
	go vet ./...

test: ## 运行全部单元/集成测试
	go test ./...

race: ## 竞态检测测试
	go test -race ./internal/...

build: ## 构建二进制到 bin/audit-export
	go build -o $(BIN) ./cmd/audit-export

demo: build ## 运行端到端演示并生成 JSON/HTML 产物到 $(DATA)
	./$(BIN) demo --data-dir $(DATA) --config-dir configs

verify: ## 校验 $(DATA) 中的导出产物
	./$(BIN) verify --data-dir $(DATA)

serve: build ## 启动 HTTP 服务（内置本地 mock 样例）
	./$(BIN) serve --addr $(ADDR) --data-dir ./audit-data --config-dir configs --with-mock --mock-addr $(MOCK_ADDR)

mock: build ## 仅启动本地 mock HTTP 服务
	./$(BIN) mock --addr $(MOCK_ADDR)

clean: ## 删除构建产物与演示数据
	rm -f $(BIN)
	rm -rf audit-data
