#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DATA="${1:-$ROOT/data-demo}"
BIN="$(mktemp -d)/esim"

cd "$ROOT"
go build -o "$BIN" ./cmd/entitlementsim

echo "== 1. 初始化专业版账户 =="
"$BIN" -data "$DATA" init -account acct-demo -plan p-pro
"$BIN" -data "$DATA" account -account acct-demo

echo
echo "== 2. 启动任务并固化启动快照 =="
"$BIN" -data "$DATA" task start -account acct-demo -model m-pro

echo
echo "== 3. 升级 / 降级 / 停用 / 临时授权 模拟（均不触生产）=="
"$BIN" -data "$DATA" simulate -account acct-demo -op upgrade -plan p-ultra -reason "业务扩张"
"$BIN" -data "$DATA" simulate -account acct-demo -op downgrade -plan p-free
"$BIN" -data "$DATA" simulate -account acct-demo -op deactivate
"$BIN" -data "$DATA" simulate -account acct-demo -op temp_auth \
  -models m-ultra -tools t-vision,t-computer-use -context 200000 -concurrency 10 -ttl 72h -reason "大客户临时项目"

echo
echo "== 4. 模拟后生产权益保持不变 =="
"$BIN" -data "$DATA" account -account acct-demo

echo
echo "== 5. 审批升级，正式生效并生成变更记录 =="
UPGRADE_ID=$("$BIN" -data "$DATA" simulations | grep 升级 | head -1 | cut -d'|' -f1 | tr -d ' ')
"$BIN" -data "$DATA" approve -id "$UPGRADE_ID"
"$BIN" -data "$DATA" changes
"$BIN" -data "$DATA" account -account acct-demo

echo
echo "演示完成，数据目录: $DATA"
