# skyrim-gateway

The SkyrimTools MCP orchestrator: one per-user Go daemon fronting **houseCARL**, **pyghidra-mcp**, **IDA Pro MCP (`idalib-mcp`)**, **SkyLink AI**, and **DevBench**, plus built-in discovery, dynamic tool loading, permission enforcement, Plan/Apply gating, audit logging, and unified offline knowledge search.

Design specification and roadmap: [docs/design/gateway.md](../docs/design/gateway.md).

## Capabilities

- **One shared daemon per user.** All agent sessions share one houseCARL, one Ghidra JVM, one IDA Pro supervisor, one SkyLink pipe client, and one DevBench bridge over `\\.\pipe\skyrim-gateway-<user>` (DACL: current user only) on Windows, or a `0700`/`0600` Unix domain socket on non-Windows hosts (tests/dev).
- **Process-tree lifecycle & recovery.** Backends run in Windows Job Objects (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) on Windows or process groups on Unix, so stopping a backend terminates grandchildren too. Per-call timeouts (`call_timeout_s`), single-slot serialization (`max_concurrent: 1` for `ghidra`, `ida`, `skylink`), wedged-backend auto-stop on timeout, and sliding-window crash-loop protection (3 crashes in 60 s -> exponential cooldown 60–300 s, cleared by `gateway_restart`) keep sessions healthy.
- **Tool names & lazy schema cache.** houseCARL, Ghidra, and SkyLink keep their original tool names; DevBench uses `devbench_` and IDA uses `ida_`. Collisions are assigned deterministically in spec order (`<backend>_<name>`, `_2`, ...). Schemas are cached in `%SKYRIM_TOOLS_HOME%\gateway\schemas\<backend>.json` with `schema_version` + `command_hash` invalidation.
- **Built-in orchestrator tools (`gateway_*`):**

| Tool | Permission | Purpose |
|---|---|---|
| `gateway_status` | `diagnostic` | Backends, states, failures/cooldowns, active policy mode, enabled groups, and install remedies. Starts nothing. |
| `gateway_restart` | `safe_write` | Stop/reset one backend or all backends (or `daemon: true` to stop the daemon cleanly). |
| `gateway_discover` | `diagnostic` | Search all known tools (built-in + cached/loaded) with permission, side effects, constraints, and parameter summary. Never starts stopped backends. |
| `gateway_call` | target policy | Unified invocation by facade name (or `backend` + raw name). Works even when the group is hidden by `--lazy-tools`. Rejects recursion. |
| `gateway_plan` | `diagnostic` | Validate permissions/path safety and freeze a single-use approval token (`plan_id`, 10 min TTL) for a mutating call. |
| `gateway_apply` | target policy | Execute a frozen `plan_id` with `confirm: true`. Rejects reuse (`PLAN_ALREADY_USED`), expiry (`PLAN_EXPIRED`), and `confirm: false`. |
| `gateway_audit` | `diagnostic` | Inspect recent redacted entries from `audit.jsonl` (filters: `tool`, `backend`, `outcome`, `limit`). |
| `gateway_enable` / `gateway_disable` | `diagnostic` | Enable/disable groups (`records`, `re`, `live`, backend names, `all`) per session (emits `notifications/tools/list_changed`). |
| `gateway_knowledge` | `read` | Fast in-memory search across all 15 skills, 4 `index.jsonl` corpora, reference headings, and `data/se_id_names.tsv`. |

- **Permission levels & modes (`internal/policy`).**
  - Levels: `read`, `diagnostic`, `safe_write`, `dangerous`, `confirm`, `denied` (unknown tools default conservatively to `dangerous`).
  - Modes (`--policy-mode` or `policy.json`):
    - `guarded` *(default)*: `read`/`diagnostic`/`safe_write` allowed (with path guards); `dangerous`/`confirm` require `gateway_plan` -> `gateway_apply`; `denied` returns `POLICY_DENIED`.
    - `strict`: `safe_write` also requires Plan/Apply.
    - `readonly`: only `read` and `diagnostic` allowed.
    - `permissive` *(opt-in)*: skips Plan/Apply gate; path guards and audit logging stay active.
  - Path guards always block `..` traversal, `ModOrganizer.ini`, `plugins.txt`, `modlist.txt`, `loadorder.txt`, `<SKYRIM_GAME_DIR>\Data`, and existing MO2 mods containing `meta.ini` (unless `allow_in_place: true`).
  - Audit log (`%SKYRIM_TOOLS_HOME%\gateway\audit.jsonl`, rotated at 10 MiB): redacts secret keys (`password`, `token`, `secret`, `api_key`, ...) and truncates string values > 512 chars.

- **Structured error codes (`isError: true`, JSON body):**
  `NOT_INSTALLED`, `BACKEND_LOCKED`, `BACKEND_FAILED`, `BACKEND_START_TIMEOUT`, `TIMEOUT`, `GAME_NOT_RUNNING`, `CANCELLED`, `UNKNOWN_TOOL`, `CONFIRMATION_REQUIRED`, `POLICY_DENIED`, `INVALID_ARGS`, `INVALID_PLAN`, `PLAN_NOT_FOUND`, `PLAN_EXPIRED`, `PLAN_ALREADY_USED`, `PLAN_MISMATCH`.

## CLI & Flags

```powershell
skyrim-gateway.exe [flags]                 # stdio MCP shim (default)
skyrim-gateway.exe daemon [flags]          # run daemon in foreground
skyrim-gateway.exe status [--pipe NAME]    # print gateway_status (exit 1 if not running)
skyrim-gateway.exe stop [--pipe NAME]      # stop daemon and wait until pipe closes
skyrim-gateway.exe version
```

Flags:
- `--pipe NAME` — custom pipe/socket name (validated against `[A-Za-z0-9][A-Za-z0-9_.-]{0,127}`).
- `--config FILE` — JSON array of `backend.Spec` overrides (validated; rejects traversal names and duplicates).
- `--policy FILE` — JSON policy config (defaults to `%SKYRIM_TOOLS_HOME%\gateway\policy.json` if present).
- `--policy-mode MODE` — `guarded|strict|readonly|permissive`.
- `--lazy-tools` *(opt-in, or `SKYRIM_GATEWAY_LAZY_TOOLS=1`)* — new sessions start with only `gateway_*` tools until `gateway_enable` is called.
- `--idle-exit DURATION` — daemon exits after idle time with no sessions and no running backends (default `30m`).

Log: `%SKYRIM_TOOLS_HOME%\gateway\gateway.log` (rotated at 5 MiB).

## Build and Test

```bash
cd gateway
gofmt -l .
go vet ./...
go test -race -count=1 ./...
GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=amd64 go build -trimpath -o bin/skyrim-gateway.exe ./cmd/skyrim-gateway
```

## Layout

| Path | Responsibility |
|---|---|
| `cmd/skyrim-gateway/` | CLI (`shim`, `daemon`, `status`, `stop`, `version`), rotating log, cross-platform detached spawn |
| `internal/backend/` | Child process lifecycle, Job Object / process-group transport, concurrency semaphore, call timeouts, crash-loop cooldown |
| `internal/config/` | Repo/home resolution, validated `Spec` loading, default 5-backend table |
| `internal/daemon/` | Shared MCP server, routing, schema cache, `gateway_*` tools, dynamic per-session tool filtering, progress forwarding |
| `internal/knowledge/` | Lazy in-memory search across all 15 skills, 4 `index.jsonl` corpora, and `data/se_id_names.tsv` |
| `internal/pipe/` | Validated per-user Windows named pipe (`go-winio`) and Unix socket implementation |
| `internal/policy/` | Permission classification (all 5 backends + arg-aware DevBench), path guards, Plan/Apply store, redacted `audit.jsonl` |
| `internal/winenv/` | Windows `HKCU\Environment` overlay (no-op passthrough on non-Windows) |
