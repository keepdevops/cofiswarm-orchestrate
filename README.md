# cofiswarm-orchestrate

Go HTTP sidecar that runs multi-agent orchestration modes (`map_reduce`, `speculative`, `critic_debate`, `tree_of_thought`) against OpenAI-compatible model servers.

**Part of [Cofiswarm](https://keepdevops.github.io/cofiswarm-desktop/).** Author: Bret Kuhne, Coficube LLC.

This repo is a self-supporting Go module in the larger Cofiswarm stack: it owns the orchestrate sidecar binary and the packages that load the agent swarm and enforce the host-memory guard. Mode implementations live in [`cofiswarm-tools`](https://github.com/keepdevops/cofiswarm-tools) (`pkg/mode`); MLX/OpenAI backends come from `cofiswarm-backend-mlx` / `cofiswarm-backend-sdk`.

## What it does

`orch-sidecar` loads per-agent JSON configs, opens one inference backend per agent (keyed by `agent_id`, port from the config), and serves:

| Route | Method | Purpose |
| --- | --- | --- |
| `/api/orchestrate` | POST | Run a mode to completion; JSON `{result, session_id, mode, meta}` |
| `/api/orchestrate/stream` | POST | Same work as SSE (`token`, `agent_start`, `agent_end`, `error`, `done`) |
| `/health`, `/healthz` | GET | Liveness (`ok`) |

Supported `mode` values (from `cofiswarm-tools` `mode.Registry()`):

- `map_reduce` — map `params.chunks` across workers, then a synthesizer
- `speculative` — drafter + verifier (`params.drafter`, `params.verifier`)
- `critic_debate` — generator/critic loop until SHIP or `max_rounds`
- `tree_of_thought` — branched generation + scorer prune

Optional pieces:

- **RAG bridge** — if the request (or any swarm agent) opts into `use_rag`, the sidecar POSTs the prompt to the RAG ingest `/retrieve` endpoint and passes chunks into mode params. Missing RAG is non-fatal.
- **Memory guard** — refuses a mode with HTTP 503 when free host RAM is below a weight-based fraction of installed RAM (`COFISWARM_ORCH_SKIP_MEMORY_GUARD=1` disables).
- **Observer bus** — when `COFISWARM_NATS_URL` is set, announces as `orchestrate` and serves `.orchestrate.{info,health}`. When `COFISWARM_BRIDGE_URL` is set, also publishes carrier presence.

CORS is permissive (`*`) for GET/POST/OPTIONS, matching the former Python sidecar.

## Requirements

- Go **1.25.0** (see `go.mod`)
- Network access to the private `github.com/keepdevops/*` modules this module imports
- At least one agent JSON under the agents directory (startup fails if the directory is missing or empty)
- Reachable OpenAI-compatible `/v1/chat/completions` servers on each agent's `port` (MLX, llama.cpp, vLLM, etc.)

## Install / build

```bash
git clone https://github.com/keepdevops/cofiswarm-orchestrate.git
cd cofiswarm-orchestrate

make build    # CGO_ENABLED=0 go build -o bin/orch-sidecar ./cmd/orch-sidecar
# or:
go install ./cmd/orch-sidecar

make test     # standalone layout check + go build ./... && go test ./...
```

Verified here: `make build`, `make test`, and `go install ./cmd/orch-sidecar` all succeeded on Linux after fixing a Darwin-only filename constraint in `pkg/memory` (see Status).

## Usage

Point the sidecar at an agents directory via `COFISWARM_CONFIG_ROOT` (agents live at `$COFISWARM_CONFIG_ROOT/../config/agents`, i.e. sibling `config/agents` under the parent of that root). With no override, that resolves to `$XDG_CONFIG_HOME/cofiswarm/config/agents` or `~/.config/cofiswarm/config/agents`.

Example agent file (`config/agents/worker.json`):

```json
{
  "agent_id": "worker",
  "name": "Worker",
  "model": "${MATRIX_MODEL_DIR}/demo.gguf",
  "system_prompt": "Extract findings briefly.",
  "context": 4096,
  "max_tokens": 64,
  "engine": "mlx",
  "port": 8083
}
```

Required fields: `agent_id` (slug, no whitespace), `name`, `model`, `system_prompt`, `context` > 0, `max_tokens` > 0. Unresolved `${VAR}` in `model` fails loud. Agents without a positive `port` are skipped (logged, not served).

```bash
export COFISWARM_CONFIG_ROOT=/path/to/config          # agents at /path/to/config/agents
export MATRIX_MODEL_DIR=/path/to/models               # if configs use ${MATRIX_MODEL_DIR}
# optional for local demos when inference is already heavy:
export COFISWARM_ORCH_SKIP_MEMORY_GUARD=1

./bin/orch-sidecar -host 127.0.0.1 -port 8025
# Flags: -host (default 127.0.0.1), -port (default 8025; env COFISWARM_ORCH_PORT, else ORCH_SIDECAR_PORT)
```

Health (verified):

```bash
curl -sS http://127.0.0.1:8025/health     # -> ok
curl -sS http://127.0.0.1:8025/healthz    # -> ok
```

Blocking orchestrate (verified against a fake OpenAI SSE backend):

```bash
curl -sS -H 'Content-Type: application/json' \
  -d '{"mode":"map_reduce","prompt":"summarize","params":{"chunks":["alpha","beta"],"synthesizer":"synth"}}' \
  http://127.0.0.1:8025/api/orchestrate
```

Streaming (verified; SSE events include `token` and a final `done`):

```bash
curl -sS -N -H 'Content-Type: application/json' \
  -d '{"mode":"map_reduce","prompt":"summarize","params":{"chunks":["one"],"synthesizer":"synth"}}' \
  http://127.0.0.1:8025/api/orchestrate/stream
```

Validation (verified): missing `mode` returns HTTP 400 with `'mode' required`. When every agent call fails and there is no result, `/api/orchestrate` returns HTTP 502 with `agent_errors` (covered by tests).

## Configuration

| Variable | Role |
| --- | --- |
| `COFISWARM_CONFIG_ROOT` | Config root; agents dir is `dirname(root)/config/agents` |
| `XDG_CONFIG_HOME` / `XDG_DATA_HOME` / `XDG_STATE_HOME` | Defaults for config/state/log trees under `…/cofiswarm` when `COFISWARM_CONFIG_ROOT` is unset |
| `COFISWARM_ORCH_PORT` | Listen port (preferred over legacy `ORCH_SIDECAR_PORT`) |
| `ORCH_SIDECAR_HOST` | Default listen host if `-host` omitted |
| `MATRIX_MODEL_DIR` | Expanded in agent `model` paths; unset leaves a boot warning |
| `COFISWARM_ORCH_SKIP_MEMORY_GUARD` | `1` skips the free-RAM check |
| `RAG_INGEST_HOST` | RAG base host (default `http://127.0.0.1`) |
| `COFISWARM_RAG_PORT` / `RAG_INGEST_PORT` | RAG port (default `8019`) |
| `COFISWARM_NATS_URL` | Optional NATS URL for observer-bus presence |
| `COFISWARM_BRIDGE_URL` | Optional zmq-bridge URL for carrier presence |

Request body fields: `mode`, `prompt` (required); optional `session_id`, `params`, `use_rag`, `rag_top_k`, `rag_min_score`.

`spec/` holds legacy C++ proxy passthrough notes (`proxy_routes_orchestrate.*`); they are not built or run by this module.

## Status / limitations

- **Not a model server.** This process only orchestrates; each agent needs a live OpenAI-compatible backend on its configured port.
- **Modes are not defined here.** Behavior and required `params` come from `cofiswarm-tools/pkg/mode` (pinned in `go.mod`).
- **Linux build fix in this PR.** `pkg/memory` previously kept Darwin free-RAM helpers in `memory_darwin.go`. Go’s `*_GOOS.go` rule excluded that file on Linux while `memory.go` still referenced `darwinFreeGB`, so `make build` / `make test` failed on Linux. Helpers now live in `darwin_free.go` so the package type-checks on all GOOS values; Darwin probes (`vm_stat` / `memory_pressure`) still only run at runtime on Darwin.
- **Memory guard is host-dependent.** Weight-3 modes (`map_reduce`, `tree_of_thought`) require about 1/3 of installed RAM free; weight-2 modes about 2/9 (slightly higher on Linux when vLLM is the preferred backend). Tests set `COFISWARM_ORCH_SKIP_MEMORY_GUARD=1`.
- **RAG is best-effort.** Retrieve failures are logged and ignored; orchestration continues without chunks.
- **Observer presence is opt-in.** Without `COFISWARM_NATS_URL` / `COFISWARM_BRIDGE_URL`, the sidecar runs with no bus announcement.
- **Private module deps.** Building requires credentials for `github.com/keepdevops/cofiswarm-{tools,backend-mlx,backend-sdk,observer-sdk}`.

## License

Apache License 2.0. See [LICENSE](LICENSE). Copyright 2026 Bret Kuhne, Coficube LLC.
