#!/usr/bin/env bash
# Functional gate: dispatch streams /api/architect/stream as SSE and persists the session.
# A local stub (mode-stub.py) stands in for agent-registry and the flat mode service, so
# the gate needs no live stack and never touches real sessions. The stub refuses the
# streaming endpoint (501), which drives dispatch's own SSE replay of the mode's result.
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
BIN="${ROOT}/bin/cofiswarm-dispatch"
PORT="${DISPATCH_TEST_PORT:-18010}"

fail() { echo "fail: $*" >&2; exit 1; }
[[ -x "$BIN" ]] || fail "missing ${BIN} (run make build)"

TMP="$(mktemp -d)"
PIDS=()
cleanup() { kill "${PIDS[@]}" 2>/dev/null || true; wait 2>/dev/null || true; rm -rf "${TMP:?}"; }
trap cleanup EXIT

STATE="${TMP}/state"
export XDG_CONFIG_HOME="${TMP}/config" XDG_DATA_HOME="${TMP}/share" XDG_STATE_HOME="${TMP}/state-xdg"
# Keep dispatch off the live bus, RAG, KV pool and slot-manager.
unset COFISWARM_ROUTE_BUS COFISWARM_BRIDGE_URL COFISWARM_RAG_ENABLED COFISWARM_RAG_URL \
  COFISWARM_KVPOOL_URL COFISWARM_SLOT_MANAGER_URL COFISWARM_SWARM_CONFIG COFISWARM_MODE_EXECUTE_TIMEOUT

python3 "${SCRIPT_DIR}/mode-stub.py" "${TMP}/stub.port" "${TMP}/stub.record" &
PIDS+=($!)
for _ in $(seq 50); do [[ -s "${TMP}/stub.port" ]] && break; sleep 0.1; done
[[ -s "${TMP}/stub.port" ]] || fail "mode stub did not start"
STUB_PORT="$(cat "${TMP}/stub.port")"
export COFISWARM_AGENT_REGISTRY_URL="http://127.0.0.1:${STUB_PORT}"
export COFISWARM_MODE_HOST="http://127.0.0.1" COFISWARM_MODE_FLAT_PORT="${STUB_PORT}"

"$BIN" -listen ":${PORT}" -state "${STATE}" &
PIDS+=($!)
for _ in $(seq 50); do curl -sf "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1 && break; sleep 0.1; done

PROMPT="sse-gate-$$"
OUT="${TMP}/stream.txt"
curl -sN -m 30 -X POST "http://127.0.0.1:${PORT}/api/architect/stream" \
  -H 'Content-Type: application/json' -d "{\"prompt\":\"${PROMPT}\"}" > "$OUT" \
  || fail "stream request failed"

if grep -q 'event: error' "$OUT"; then
  fail "stream returned an error event: $(grep -A1 'event: error' "$OUT" | tail -1)"
fi
for ev in session token agent_done metrics done; do
  grep -q "event: ${ev}" "$OUT" || fail "stream missing 'event: ${ev}'"
done
grep -q 'data: \[DONE\]' "$OUT" || fail "stream missing 'data: [DONE]'"

python3 - "$OUT" "${TMP}/stub.record" "$PROMPT" <<'EOF' || fail "stream content does not match the mode's answer"
import json, sys
out, record, prompt = open(sys.argv[1]).read(), open(sys.argv[2]).read(), sys.argv[3]
# dispatch forwarded the prompt to the mode service ...
assert any(json.loads(l)["prompt"] == prompt for l in record.splitlines() if l), record
# ... and the token deltas reassemble the mode's answer, attributed to its agent.
deltas, agents, event = [], set(), None
for line in out.splitlines():
    if line.startswith("event: "):
        event = line[7:]
    elif line.startswith("data: ") and event == "token":
        d = json.loads(line[6:])
        deltas.append(d["delta"]); agents.add(d["agent"])
assert "".join(deltas).strip() == "stub mode answer: the relay works", "".join(deltas)
assert agents == {"stub-agent"}, agents
EOF

SESSIONS="${STATE}/sessions/sessions.json"
[[ -f "$SESSIONS" ]] || fail "sessions not persisted: ${SESSIONS}"
python3 -c "import json,sys; d=json.load(open(sys.argv[1])); assert len(d)>=1, d" "$SESSIONS" \
  || fail "sessions.json has no session"
echo "ok: SSE gate — dispatch relays a mode answer as SSE + persists the session"
