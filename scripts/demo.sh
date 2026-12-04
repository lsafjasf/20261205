#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

OUT="out"
SEED="2026-12-05T00:00:00Z"
NOW="2026-12-05T12:00:00Z"

rm -rf "$OUT"
mkdir -p "$OUT"

BIN="$(mktemp)"
trap 'rm -f "$BIN"' EXIT
go build -o "$BIN" ./cmd/retention-sim

echo "== 1. 初始化本地 mock 与基线策略 =="
"$BIN" init --state "$OUT/state.json" --seed "$SEED"
"$BIN" mock --out "$OUT/mock-dataset.json" --seed "$SEED"

echo
echo "== 2. 生成基线预览与策略页 =="
"$BIN" preview --state "$OUT/state.json" --now "$NOW" \
  --out "$OUT/retention-schedule-baseline.json" \
  --page "$OUT/policy-page-baseline.html"

echo
echo "== 3. 应用策略变更并输出受影响对象 =="
"$BIN" apply --state "$OUT/state.json" --now "$NOW" \
  --policy examples/policy-shorten-user-prompts.json \
  --out "$OUT/policy-change.json"

echo
echo "== 4. 生成清除范围样例（dry-run） =="
"$BIN" purge --state "$OUT/state.json" --now "$NOW" \
  --force --user u-1002 --kind prompt \
  --out "$OUT/purge-scope-sample.json"

echo
echo "== 5. 执行清除（写入不可变账本） =="
"$BIN" purge --state "$OUT/state.json" --now "$NOW" \
  --force --user u-1002 --kind prompt --execute \
  --out "$OUT/purge-executed.json"

echo
echo "== 6. 回滚到 R1：已清除对象不应恢复 =="
"$BIN" rollback --state "$OUT/state.json" --now "$NOW" \
  --revision 1 --out "$OUT/rollback-change.json"

echo
echo "== 7. 回滚后的最终预览与策略页 =="
"$BIN" preview --state "$OUT/state.json" --now "$NOW" \
  --out "$OUT/retention-schedule.json" \
  --page "$OUT/policy-page.html"

echo
echo "生成文件："
ls -lh "$OUT"
