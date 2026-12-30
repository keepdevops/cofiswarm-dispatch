# cofiswarm-dispatch

Part of [Cofiswarm](https://keepdevops.github.io/cofiswarm-desktop/).

Go orchestration sidecar for Cofiswarm: architect dispatch (mode relay + SSE), session
continuation/compaction, run history, RAG inject, backend routing, per-agent inference
calls, presets, and desktop-compat routes. Extracted from the coordinator monolith;
legacy C++ sources live under `legacy/cpp/`. SSE event taxonomy: `spec/sse-events.md`.

Owner: Bret Kuhne, Coficube LLC. Licensed under Apache-2.0 (see `LICENSE`).

## Architect dispatch

`POST /api/architect` and `POST /api/architect/stream` share the same prepare path
(`internal/httpapi/server.go`):

1. Parse the JSON body (`prepare.Parse`); reject empty prompts.
2. Merge per-agent RAG targeting from the agent-registry roster (`mergeRosterRAG`).
3. Resolve mode (`flat` / `pipeline` / `cascade` / `router`, or the active default).
4. Build the effective prompt: optional follow-up continuation from the session store,
   then RAG augmentation (`effectivePrompt`).
5. Apply the KV token-budget gate when `COFISWARM_KVPOOL_URL` is set (`gateKV`; fails open
   if the sidecar is unreachable). Denied runs return HTTP 429.
6. Route to the mode service:
   - Non-stream: `modes.Execute` → stamp meta (RAG, compaction, routing, wall time) →
     append the run to the session → JSON envelope.
   - Stream: prefer `modes.StreamRelay` (live SSE from the mode). If stream relay fails
     but `/v1/execute` works, replay the real result as a flat SSE token stream. If the
     mode is unavailable, emit an SSE error (no fabricated prompt echo).

Unavailable mode services return HTTP 503 (non-stream) or an SSE error event (stream)
and may publish a bus alert when `COFISWARM_BRIDGE_URL` is set.

## Session handling (`internal/session`)

- **Continuation** — `BuildContinuation` assembles a follow-up prompt from prior runs
  (summary, original prompt, previous final/agent answers) under a context policy budget.
  Used by architect follow-ups and exposed at `POST /api/session/continuation`.
- **Importance** — training-free symbolic scores (length norm + lexical diversity) rank
  agent outputs when deciding what to keep.
- **Compaction** — when a session exceeds the working-set char budget, weakest-scoring
  runs are dropped first; the latest run is always kept.
- **Summarize** — evicted runs fold into a rolling extractive session summary (no LLM).
  Evictions can hand off to episodic history via the store's evict hook.

Sessions persist under the state root as `sessions/sessions.json`.

## HTTP API

| Method | Route | Description |
|--------|-------|-------------|
| GET | `/healthz` | Liveness (`ok`) |
| GET | `/api/health` | JSON health (`status`, `role=dispatch`) |
| GET | `/api/health/agents` | Proxies agent-registry breaker health |
| POST | `/api/architect` | Non-streaming architect dispatch (see above) |
| POST | `/api/architect/stream` | SSE architect dispatch (live relay or execute replay) |
| POST | `/api/agent/call` | Call one fully-specified agent; returns `{agent,text,ok}` |
| POST | `/api/agent/stream` | Stream one agent's completion as SSE (`delta` frames, `[DONE]`) |
| GET | `/api/backend/status` | Whether backend routing is enabled |
| GET | `/api/backend/decisions` | Snapshot of routing decisions for the last context |
| GET | `/api/backend/log` | Decision log |
| POST | `/api/backend/resolve` | Resolve backend for one agent under a supplied context |
| GET | `/api/history` | Full history array |
| GET | `/api/history/search?q=&limit=` | Search history (`limit` default 20) |
| POST | `/api/history/entry` | Append a history row |
| POST | `/api/session/continuation` | Build a continuation prompt for a session follow-up |
| GET | `/api/rag/db-health` | Probe cofiswarm-rag service health |
| GET | `/api/rag/health` | Proxy RAG `/health` (compat) |
| POST | `/api/rag/retrieve` | Retrieve RAG hits + rendered context block |
| GET | `/api/presets` | List saved presets |
| PUT | `/api/presets/{name}` | Save/normalize a preset bundle |
| DELETE | `/api/presets/{name}` | Delete a preset |
| GET | `/api/presets/{name}/export` | Download a preset JSON bundle |
| GET | `/api/swarm-config` | Serve swarm roster/config JSON |
| GET | `/api/models` | Model catalog from `COFISWARM_MODELS_MANIFEST` |
| GET | `/api/memory` | Host RAM / weight / demand report for the UI |
| GET | `/api/mlx/pressure` | Proxy slot-manager pressure |
| * | `/api/mlx/session/clear` | Not implemented (HTTP 501) |
| GET | `/api/cache` | Response-cache status (always disabled in this binary) |
| * | `/api/cache/clear` | Not implemented (HTTP 501) |
| * | `/api/cache/config` | Not implemented (HTTP 501) |
| POST | `/api/clear-cache` | Evict llama KV slots via slot-manager |
| GET | `/api/logs` | Compat stub (`{"logs":[]}`) |

## Listen address and flags

Default listen address: `:8010` (also `EXPOSE`d in the Dockerfile).

| Flag | Default | Meaning |
|------|---------|---------|
| `-listen` | `:8010` | HTTP listen address |
| `-state` | `$XDG_DATA_HOME/cofiswarm/dispatch` (else `~/.local/share/cofiswarm/dispatch`) | State root for sessions, history, presets, reflect cursor |

## Build and run

```bash
make build                          # → bin/cofiswarm-dispatch
./bin/cofiswarm-dispatch            # listen :8010
./bin/cofiswarm-dispatch -listen :8010 -state /path/to/state
```

Or:

```bash
go build -o bin/cofiswarm-dispatch ./cmd/cofiswarm-dispatch
```

Docker: multi-stage image in `Dockerfile` (listens on 8010).

## Paths (XDG)

| Path | Purpose |
|------|---------|
| `$XDG_DATA_HOME/cofiswarm/dispatch/sessions/sessions.json` | Conversation threads / runs |
| `$XDG_DATA_HOME/cofiswarm/dispatch/history/history.json` | Run / episodic history |
| `$XDG_DATA_HOME/cofiswarm/dispatch/presets/` | Saved preset bundles |
| `$XDG_CONFIG_HOME/cofiswarm/config/swarm-config.json` | Swarm roster (compat `/api/swarm-config`) |

Unset, the XDG vars default to `~/.config`, `~/.local/share`, and `~/.local/state`.
The deployed stack points them at `~/cofiswarm/home` (`cofiswarm-deploy/scripts/stack-up.sh`);
tests point them at `test/standalone/` (`test/scripts/env.sh`).

## Test

```bash
make test   # build + standalone layout + SSE gate
```
