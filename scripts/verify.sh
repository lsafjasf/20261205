#!/usr/bin/env bash
# DriftGuard 端到端校验：格式、vet、测试、构建、demo 产物、基线不可覆盖、
# CLI 子命令、只读漂移页 HTTP 内容与 JSON API、独立本地 Mock 服务。
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT="$(pwd)"
REPORT="$ROOT/verify-report.txt"
: > "$REPORT"
GO="${GO:-go}"

log() { echo "$@" | tee -a "$REPORT"; }
fail() { echo "FAIL: $*" | tee -a "$REPORT"; exit 1; }
free_port() {
  python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1]);s.close()'
}

command -v "$GO" >/dev/null 2>&1 || fail "未找到 Go 工具链"
command -v python3 >/dev/null 2>&1 || fail "未找到 python3"
command -v curl >/dev/null 2>&1 || fail "未找到 curl"

log "== 1/9 gofmt 检查 =="
BAD="$(gofmt -l cmd internal)"
[ -z "$BAD" ] || fail "以下文件未格式化: $BAD"
log "gofmt 通过"

log "== 2/9 go vet =="
$GO vet ./... 2>&1 | tee -a "$REPORT"

log "== 3/9 go test =="
$GO test ./... -count=1 2>&1 | tee -a "$REPORT"

log "== 4/9 构建 =="
mkdir -p bin
$GO build -o bin/driftctl ./cmd/driftctl

TMP="$(mktemp -d)"
SERVE_PID=""; MOCK_PID=""
cleanup() { kill "$SERVE_PID" "$MOCK_PID" 2>/dev/null || true; rm -rf "$TMP"; }
trap cleanup EXIT
DATA="$TMP/data"

log "== 5/9 一键 demo（临时目录 $DATA）=="
./bin/driftctl demo --data "$DATA" 2>&1 | tee -a "$REPORT"
[ -f "$DATA/approvals/acme/pending-approvals.json" ] || fail "缺少审批 JSON"
[ -f "$DATA/baselines/acme/v0001.json" ] || fail "缺少基线文件"
python3 - "$DATA" <<'PY'
import json, sys, os
data = sys.argv[1]
q = json.load(open(os.path.join(data, "approvals/acme/pending-approvals.json")))
assert q["count"] == 7, q["count"]
dims = {i["dimension"] for i in q["items"]}
assert dims == {"route", "prompt", "model", "tool"}, dims
assert all(i["status"] == "pending" for i in q["items"])
fix = json.load(open(os.path.join(data, "reports/acme/fix-latest.json")))
assert len(fix["applied"]) == 3, fix["applied"]
assert fix["approvalCount"] == 7
assert fix["baselinePreserved"] is True
assert fix["baselineHashBefore"] == fix["baselineHashAfter"]
assert fix["previewCompletedAt"] <= fix["fixStartedAt"] or fix["previewCompletedAt"] == fix["fixStartedAt"]
rep = json.load(open(os.path.join(data, "reports/acme/drift-latest.json")))
assert rep["summary"]["total"] == 10
prev = json.load(open(os.path.join(data, "reports/acme/impact-preview-latest.json")))
assert prev["totalRequests"] == 13 and len(prev["driftImpacts"]) == 10
print("artifact assertions OK: 10 drifts / 3 applied / 7 approvals / preview 13 requests")
PY

log "== 6/9 历史基线不可覆盖 =="
HASH_BEFORE="$(sha256sum "$DATA/baselines/acme/v0001.json" | awk '{print $1}')"
if echo tamper-attempt > "$DATA/baselines/acme/v0001.json" 2>/dev/null; then
  log "警告: 当前以 root 运行，0444 未阻止写入（O_EXCL 重复版本由 go test 覆盖）"
else
  log "直接覆盖 0444 基线被拒绝（符合预期）"
fi
HASH_AFTER="$(sha256sum "$DATA/baselines/acme/v0001.json" | awk '{print $1}')"
[ "$HASH_BEFORE" = "$HASH_AFTER" ] || fail "基线文件哈希发生变化"
./bin/driftctl baseline list --tenant acme --data "$DATA" 2>&1 | tee -a "$REPORT" | grep -q "v0001" || fail "baseline list 异常"
log "基线哈希保持不变: $HASH_BEFORE"

log "== 7/9 启动只读漂移页并校验 HTTP =="
PORT="$(free_port)"
./bin/driftctl serve --data "$DATA" --addr "127.0.0.1:$PORT" >"$TMP/serve.log" 2>&1 &
SERVE_PID="$!"
for _ in $(seq 1 40); do curl -sf "http://127.0.0.1:$PORT/healthz" >/dev/null 2>&1 && break; sleep 0.25; done
curl -s "http://127.0.0.1:$PORT/healthz" | grep -q '"status":"ok"' || { cat "$TMP/serve.log" >&2; fail "healthz 失败"; }
curl -s "http://127.0.0.1:$PORT/?tenant=acme" -o "$TMP/page.html"
for kw in "AI 配置漂移检测" "漂移明细" "批准基线" "影响请求预览" "审批队列" "pending-approvals.json" "已自动修复（基线保留）" "ops-zhang" "shell_exec"; do
  grep -q "$kw" "$TMP/page.html" || fail "漂移页缺少内容: $kw"
done
! grep -q "页面渲染失败" "$TMP/page.html" || fail "漂移页模板渲染失败"
curl -s "http://127.0.0.1:$PORT/api/drift?tenant=acme" | python3 -c 'import json,sys; r=json.load(sys.stdin); assert r["summary"]["total"]==10, r["summary"]'
curl -s "http://127.0.0.1:$PORT/api/preview?tenant=acme" | python3 -c 'import json,sys; p=json.load(sys.stdin); assert p["totalRequests"]==13'
curl -s "http://127.0.0.1:$PORT/api/approvals?tenant=acme" | python3 -c 'import json,sys; q=json.load(sys.stdin); assert q["count"]==7'
curl -s "http://127.0.0.1:$PORT/api/baseline?tenant=acme" | python3 -c 'import json,sys; b=json.load(sys.stdin); assert b["version"]==1'
log "漂移页与 JSON API 全部通过（端口 $PORT）"
kill "$SERVE_PID" 2>/dev/null || true
wait "$SERVE_PID" 2>/dev/null || true
SERVE_PID=""

log "== 8/9 CLI detect/preview/approvals（修复后状态）=="
./bin/driftctl detect --tenant acme --data "$DATA" 2>&1 | tee -a "$REPORT" | grep -q "共 7 项差异" || fail "修复后 detect 应剩 7 项审批漂移"
./bin/driftctl preview --tenant acme --data "$DATA" >/dev/null
./bin/driftctl approvals list --tenant acme --data "$DATA" 2>&1 | tee -a "$REPORT" | grep -q "APV-" || fail "approvals list 无审批项"
./bin/driftctl approvals approve --tenant acme --id "$(python3 -c 'import json;print(json.load(open("'$DATA'/approvals/acme/pending-approvals.json"))["items"][0]["approvalId"])')" --by verify-bot --note "verify.sh 审批演练" >/dev/null

log "== 9/9 独立本地 Mock 服务 =="
MPORT="$(free_port)"
./bin/driftctl mock --addr "127.0.0.1:$MPORT" >"$TMP/mock.log" 2>&1 &
MOCK_PID="$!"
for _ in $(seq 1 40); do curl -sf "http://127.0.0.1:$MPORT/healthz" >/dev/null 2>&1 && break; sleep 0.25; done
curl -s "http://127.0.0.1:$MPORT/healthz" | grep -q "driftguard-local-mock" || fail "mock healthz 失败"
curl -s -X POST "http://127.0.0.1:$MPORT/v1/tools/shell_exec" -H 'Content-Type: application/json' \
  -d '{"command":"ls -la"}' | grep -q "local-mock" || fail "mock 工具调用失败"
curl -s "http://127.0.0.1:$MPORT/echo?trace=ok" | grep -q "ok" || fail "mock echo 失败"
log "本地 Mock 服务通过（端口 $MPORT）"

log ""
log "ALL CHECKS PASSED ✅  报告: $REPORT"
