#!/usr/bin/env bash
# 端到端核对脚本：构建 healthpage，以 --fast + 临时 JSON 目录启动，
# 核对健康页、可核对查询、恢复曲线 JSON、路由 JSON、确定性分流与故障样例。
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

BIN="$(mktemp -d)/healthpage"
go build -o "$BIN" ./cmd/healthpage

read -r WEB_PORT MOCK_PORT < <(python3 - <<'PY'
import socket

def free_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port

print(free_port(), free_port())
PY
)

DATA="$(mktemp -d)"
LOG="$DATA/server.log"
echo "[verify] web=127.0.0.1:$WEB_PORT mock=127.0.0.1:$MOCK_PORT data=$DATA"

"$BIN" --fast \
  --addr "127.0.0.1:$WEB_PORT" \
  --mock-addr "127.0.0.1:$MOCK_PORT" \
  --data-dir "$DATA" >"$LOG" 2>&1 &
SRV_PID=$!
cleanup() { kill "$SRV_PID" 2>/dev/null || true; wait "$SRV_PID" 2>/dev/null || true; }
trap cleanup EXIT

BASE="http://127.0.0.1:$WEB_PORT"
for _ in $(seq 1 100); do
  if curl -fsS "$BASE/api/healthz" >/dev/null 2>&1; then break; fi
  sleep 0.1
done
curl -fsS "$BASE/api/healthz" >/dev/null

ok() { echo "[verify] PASS: $*"; }
fail() {
  echo "[verify] FAIL: $*" >&2
  echo "---- server log (tail) ----" >&2
  tail -60 "$LOG" >&2 || true
  exit 1
}

# 1. 首页包含曲线图表与 JSON 文件说明。
curl -fsS "$BASE/" -o "$DATA/index.html"
grep -q 'curveChart' "$DATA/index.html" || fail "首页缺少 curveChart 画布"
grep -q '健康度恢复曲线' "$DATA/index.html" || fail "首页缺少恢复曲线标题"
grep -q 'routing.json' "$DATA/index.html" || fail "首页缺少 routing.json 说明"
ok "健康页 HTML 含恢复曲线图表与 JSON 文件维护说明"

# 2. 等待完整周期：故障 -> 恢复事件 -> 100% 放量完成。
PHASE=""; PCT="-1"; ST=""; REC=""
for _ in $(seq 1 120); do
  OV="$(curl -fsS "$BASE/api/overview")"
  PHASE="$(echo "$OV" | jq -r '.ramp.phase // ""')"
  PCT="$(echo "$OV" | jq -r '.ramp.traffic_percent // -1')"
  ST="$(echo "$OV" | jq -r '.status // ""')"
  REC="$(echo "$OV" | jq -r '.snapshot.last_recovery.recovery_seconds // empty')"
  if [ "$PHASE" = "complete" ] && [ "$PCT" = "100" ] && [ "$ST" = "healthy" ] && [ -n "$REC" ]; then
    break
  fi
  sleep 0.5
done
[ "$PHASE" = "complete" ] && [ "$PCT" = "100" ] && [ "$ST" = "healthy" ] && [ -n "$REC" ] \
  || fail "60s 内未完成完整周期 (phase=$PHASE pct=$PCT status=$ST rec=$REC)"
ok "完整周期完成：status=$ST recovery=${REC}s ramp=$PCT%/$PHASE"

# 3. 曲线查询与磁盘 recovery_curve.json 一致，含故障凹陷与恢复高点。
curl -fsS "$BASE/api/recovery-curve" -o "$DATA/curve.api.json"
POINTS="$(jq '.points | length' "$DATA/curve.api.json")"
EVENTS="$(jq '.recovery_events | length' "$DATA/curve.api.json")"
[ "$POINTS" -ge 20 ] || fail "曲线点数 $POINTS < 20"
[ "$EVENTS" -ge 1 ] || fail "恢复事件数 $EVENTS < 1"
jq -e '.points | length > 0' "$DATA/recovery_curve.json" >/dev/null || fail "磁盘 recovery_curve.json 无曲线点"
jq -e '.recovery_events[0].recovery_seconds > 0' "$DATA/recovery_curve.json" >/dev/null || fail "磁盘曲线缺少恢复时间"
DIP="$(jq '[.points[] | select(.phase=="outage" and .health<0.3)] | length' "$DATA/curve.api.json")"
HIGH="$(jq '[.points[] | select(.phase=="recovered" and .health>0.8)] | length' "$DATA/curve.api.json")"
[ "$DIP" -ge 1 ] || fail "曲线缺少故障凹陷点"
[ "$HIGH" -ge 1 ] || fail "曲线缺少恢复高点"
ok "恢复曲线：$POINTS 点 / $EVENTS 事件；故障凹陷 $DIP 点、恢复高点 $HIGH 点；已落盘 JSON"

# 4. 磁盘 routing.json 记录最终放量状态。
jq -e '.ramp.traffic_percent==100 and .ramp.phase=="complete"' "$DATA/routing.json" >/dev/null \
  || fail "routing.json 未记录 100%/complete"
ok "routing.json 维护放量状态为 100%/complete"

# 5. 100% 放量后，新请求全部到达受监控候选端点。
CAND=0
for _ in $(seq 1 20); do
  BODY="$(curl -fsS -X POST "$BASE/v1/chat/completions" -H 'Content-Type: application/json' \
    -d '{"model":"mock-model","stream":true}')"
  echo "$BODY" | grep -q '模型' && CAND=$((CAND + 1))
done
[ "$CAND" -eq 20 ] || fail "100% 放量时候选命中 $CAND/20"
ok "100% 路由：20/20 新请求到达受监控候选端点（SSE 中文 Token）"

# 6. 手动把 JSON 路由比例调到 10%，连续 100 请求应确定性地 10 候选 / 90 稳定。
curl -fsS -X POST "$BASE/api/routing" -H 'Content-Type: application/json' \
  -d '{"traffic_percent":10,"reason":"verify script"}' >/dev/null
sleep 0.2
CAND=0; STABLE=0; OTHER=0
for _ in $(seq 1 100); do
  BODY="$(curl -fsS -X POST "$BASE/v1/chat/completions" -H 'Content-Type: application/json' \
    -d '{"model":"mock-model"}')"
  if echo "$BODY" | grep -q '模型'; then
    CAND=$((CAND + 1))
  elif echo "$BODY" | grep -q 'stable'; then
    STABLE=$((STABLE + 1))
  else
    OTHER=$((OTHER + 1))
  fi
done
echo "[verify] 10% split over 100 requests: candidate=$CAND stable=$STABLE other=$OTHER"
[ "$CAND" -eq 10 ] && [ "$STABLE" -eq 90 ] && [ "$OTHER" -eq 0 ] \
  || fail "分流比例不符：candidate=$CAND stable=$STABLE other=$OTHER (want 10/90/0)"
ok "JSON 路由 10% 确定性分流：100 请求 = 10 候选 + 90 稳定基线"

# 7. 审计接口可核对到两类本地 mock 故障样例。
curl -fsS "$BASE/api/audit" -o "$DATA/audit.json"
RL="$(jq '.kind_counts.rate_limited // 0' "$DATA/audit.json")"
SE="$(jq '.kind_counts.structural_error // 0' "$DATA/audit.json")"
[ "$RL" -gt 0 ] || fail "审计缺少限流样例计数"
[ "$SE" -gt 0 ] || fail "审计缺少结构错误样例计数"
ok "可核对审计：限流样例 $RL 条、结构错误样例 $SE 条"

echo "[verify] ALL CHECKS PASSED"
