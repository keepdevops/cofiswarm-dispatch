# cofiswarm-dispatch

Orchestration shell: architect dispatch, SSE streaming, sessions, history, RAG inject (extracted from coordinator).

- Migration: Sprint 8 in [MIGRATION-SPRINTS](https://github.com/keepdevops/cofiswarm-docs/blob/main/MIGRATION-SPRINTS.md)
- SSE contract: `spec/sse-events.md` (from stream-sdk)
- Legacy C++: `legacy/cpp/`

## HTTP

| Route | Description |
|-------|-------------|
| `GET /healthz` | Liveness |
| `POST /api/architect` | Non-streaming dispatch (stub → full mode wiring sprint 9) |
| `POST /api/architect/stream` | SSE flat-mode stub stream |
| `GET /api/history` | Full history array |
| `GET /api/history/search?q=` | Search history |
| `POST /api/history/entry` | Append history row |

Default listen: `:8010`.

## Paths (XDG)

| Path | Purpose |
|------|---------|
| `$XDG_DATA_HOME/cofiswarm/dispatch/sessions/sessions.json` | conversation threads |
| `$XDG_DATA_HOME/cofiswarm/dispatch/history/history.json` | run history |
| `$XDG_CONFIG_HOME/cofiswarm/config/swarm-config.json` | roster (compat routes) |

Unset, the XDG vars default to `~/.config`, `~/.local/share` and `~/.local/state`.
The deployed stack points them at `~/cofiswarm/home` (`cofiswarm-deploy/scripts/stack-up.sh`);
tests point them at `test/standalone/` (`test/scripts/env.sh`).

## Test

```bash
make test   # layout + SSE gate + session persistence
```
