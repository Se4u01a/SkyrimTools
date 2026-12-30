# SkyrimTools

**AI-assisted engineering, reverse-engineering, and safe modding infrastructure for The Elder Scrolls V: Skyrim (Windows x64).**

SkyrimTools turns coding agents (Claude Code, Codex, VS Code Copilot, Cursor, Windsurf, Cline, Gemini CLI, opencode, DeepSeek Harness) into disciplined Skyrim engineers backed by a **single MCP orchestrator (`skyrim-gateway`)**, offline **CLI analysis tools**, a **55-rule package verifier (CodeHair)**, and **15 searchable domain skills**.

---

## Why SkyrimTools exists

Modding and reverse-engineering Skyrim with AI agents usually breaks down in five predictable ways:

1. **Fragmented runtimes & conflicting locks** — houseCARL (.NET 10), Ghidra (JVM), IDA Pro (`idalib`), SkyLink AI (single-client pipe), and DevBench (HTTP/bridge) cannot be safely multiplied across agent sessions.
2. **Context bloat** — loading ~280+ MCP tool schemas plus multi-megabyte skill references wastes tokens before real work begins.
3. **Unguarded mutations** — text-only rules ("don't edit another author's mod", "don't touch saves") cannot stop an accidental write or path traversal.
4. **Silent failures & hung backends** — missing installs appear as `CONNECTION_CLOSED`, wedged subprocesses leak child trees, and logs rotate away on launch.
5. **Scattered knowledge** — Papyrus signatures, Mutagen record schemas, SPID/KID/SkyPatcher syntax, CommonLibSSE-NG rules, and RE offsets live in incompatible formats.

SkyrimTools addresses these with a single per-user gateway daemon, structured permissions, single-use Plan/Apply approval tokens, redacted append-only audit logs, hardened stdlib Python tools, and unified offline knowledge search.

---

## Architecture

```mermaid
flowchart TD
    subgraph Clients["AI Coding Agents"]
        C1["Claude Code / Desktop"]
        C2["Codex / VS Code / Cursor / Windsurf / Cline / Gemini / opencode / DSH"]
    end

    subgraph GW["skyrim-gateway (Go, per-user daemon)"]
        SHIM["stdio shim"]
        IPC["Named Pipe (Windows DACL: user-only)\nor Unix Socket (tests/dev)"]
        DISC["Tool Discovery & Schema Cache\n(gateway_discover)"]
        LOAD["Dynamic Tool Loading\n(--lazy-tools, gateway_enable/disable)"]
        POL["Permission Policy & Path Guards\n(read / diagnostic / safe_write / dangerous / confirm / denied)"]
        PLAN["Plan / Apply Store & Audit Log\n(gateway_plan / gateway_apply / audit.jsonl)"]
        KB["Unified Knowledge Search\n(gateway_knowledge)"]
        LIFE["Lifecycle & Process Trees\n(Job Objects, timeouts, crash-loop cooldown)"]
    end

    subgraph Backends["MCP Backends (lazy-started, shared across sessions)"]
        HC["housecarl\n(MO2 load order, records, patches, BSA, NIF, Nexus)"]
        GH["ghidra\n(pyghidra-mcp + CommonLibSSE GDT)"]
        IDA["ida\n(idalib-mcp on SkyrimSE.exe.i64)"]
        SL["skylink\n(SkyLink AI live pipe)"]
        DB["devbench\n(devbench-bridge.exe, off-thread health)"]
    end

    subgraph Offline["Offline CLI & Knowledge Base"]
        PY["scripts/\n(esp, papyrus, logs, save, misc, re, live, agents)"]
        CH["vendor/codehair\n(55 static release rules, SHA-256 lock)"]
        SK["skills/ (15 skills, 4 index.jsonl)\n+ data/se_id_names.tsv"]
    end

    C1 -->|stdio| SHIM
    C2 -->|stdio| SHIM
    SHIM <--> IPC
    IPC <--> DISC
    IPC <--> LOAD
    IPC <--> POL
    POL <--> PLAN
    IPC <--> KB
    PLAN --> LIFE
    LIFE --> HC
    LIFE --> GH
    LIFE --> IDA
    LIFE --> SL
    LIFE --> DB
    KB -.-> SK
    C2 -.->|shell| PY
    PY --> CH
    PY -.-> SK
```

### Data flows

- **Read / Discovery path:** `tools/list` and `gateway_discover` serve from `%SKYRIM_TOOLS_HOME%\gateway\schemas\` without starting any stopped backend. On first call, the daemon starts the backend lazily, re-reads its tool list, and caches it atomically with a command/prefix hash.
- **Guarded Write / Plan-Apply path:** Every mutating call (direct or via `gateway_call`) passes through `policy.CheckPaths` (blocks `..`, `ModOrganizer.ini`, `plugins.txt`, `modlist.txt`, `<game>\Data`, and existing MO2 mods with `meta.ini`) and `policy.Evaluate`. In the default `guarded` mode, `dangerous` and `confirm` calls return `CONFIRMATION_REQUIRED` until frozen via `gateway_plan` and executed once with `gateway_apply {plan_id, confirm: true}`. Every decision and execution is written (redacted and truncated) to `audit.jsonl`.
- **Live-game safety path:** DevBench exposes off-thread `/api/health` (`frame`, `lastTaskFrame`, `pendingTasks`) to distinguish a running game from paused/loading or hung before mutations; `scripts\live\devbench.py` enforces `--write` and health gates automatically.

---

## Status: Implemented vs Opt-in vs Roadmap

| Capability | Status | Where |
|---|---|---|
| Shared per-user daemon (`skyrim-gateway`) over 5 MCP backends | **Implemented** | `gateway/` |
| Process-tree cleanup (Job Objects / process groups), per-call timeouts, hung-backend stop, crash-loop cooldown | **Implemented** | `gateway/internal/backend/` |
| Lazy schema cache with command-hash invalidation, deterministic collision naming | **Implemented** | `gateway/internal/daemon/` |
| Tool Discovery (`gateway_discover`) & Unified Invocation (`gateway_call`) | **Implemented** | `gateway/internal/daemon/` |
| Permission policy (`guarded`/`strict`/`readonly`/`permissive`), path guards, Plan/Apply (`gateway_plan`/`gateway_apply`), redacted `audit.jsonl` (`gateway_audit`) | **Implemented** | `gateway/internal/policy/` |
| Unified offline knowledge search (`gateway_knowledge` MCP + `scripts/agents/knowledge_search.py` CLI) | **Implemented** | `gateway/internal/knowledge/`, `scripts/agents/knowledge_search.py` |
| Offline ESP/ESM/PEX/save/co-save/log/archive/logging/Papyrus/CodeHair/RE/DevBench CLI scripts | **Implemented** | `scripts/`, `vendor/codehair/` |
| Dynamic per-session tool loading (`--lazy-tools`, `gateway_enable`, `gateway_disable`) | **Opt-in / Experimental** | `gateway/internal/daemon/` (requires client `tools/list_changed` support, or use `gateway_call`) |
| Strict mode (`--policy-mode strict`) requiring Plan/Apply for `safe_write` | **Opt-in** | `gateway/internal/policy/` |
| Containerized Ghidra driver | **Roadmap** | `docs/design/gateway.md` |
| Native Go `setup` / `doctor` / `connect` subcommands inside `skyrim-gateway` | **Roadmap** | `docs/design/gateway.md` |
| Async background jobs (`gateway_job`) for long Ghidra analyses | **Roadmap** | `docs/design/gateway.md` |

---

## Skyrim SE / AE / VR Compatibility Matrix

Compatibility reflects verified behavior in the underlying components and scripts in this repository (not assumptions):

| Component | SE 1.5.97 | AE 1.6.x / 1.7.x | VR | Notes |
|---|---|---|---|---|
| `skyrim-gateway` | Yes | Yes | Yes | Windows x64 production binary (Linux/macOS supported for unit/race tests) |
| `housecarl` MCP | Yes | Yes | Partial | Reads/writes load order & plugins; check houseCARL release for VR specifics |
| `papyrusc.py` | Yes | Yes | Yes | Generates vanilla headers from the game's BSAs; MO2 import order |
| `plugin_check.py` | Yes | Yes | Yes | Checks TES4 1.71 (`BEES` on SE < 1.6.1126, `skyrimvresl.dll` on VR), 254/4096 limits |
| `espscan.py`, `espdiff.py`, `pexdis.py` | Yes | Yes | Yes | Raw plugin records and `.pex` bytecode |
| `mod_verify.py` (CodeHair 0.10.1) | Yes | Yes | Yes | Explicit `--target se|ae|vr|le` |
| `archive_triage.py` | Yes | Yes | Yes | Detects runtime & flags missing `SKSEPlugin_Version` / `SKSEPlugin_Query` & VR markers |
| `ess_scan.py` / `cosave_info.py` | Yes | Yes | Partial | SE/AE LZ4 saves & ESL `0xFE` FormIDs; VR save layout differs |
| `crash_triage.py`, `papyrus_triage.py`, `skse_load_status.py`, `postmortem.py`, `mirror_logs.py` | Yes | Yes | Yes | Runtime-aware `My Games` resolution via `scripts/logs/_paths.py` |
| `addrlib.py`, `vtable_slot.py`, `calls_in.py`, `find_vcall.py` | Yes | No | No | Built for SE 1.5.97 Address Library format 1 (`version-1-5-97-0.bin`) |
| `se2ae.py` | Yes | 1.6.318 / 1.6.1170 | No | Offline lookup via `REL_ID_Offset_data\` (`SE2AE_ids.txt`, `SE2AE.txt`) |
| `pyghidra-mcp` (`-Ghidra`) | Yes | Yes | Yes | `setup.cmd -Ghidra` auto-downloads SE or AE `.gdt`; no VR `.gdt` pinned |
| `ida` (`idalib-mcp`, `-Ida`) | Yes | With AE IDB | With VR IDB | Requires licensed IDA Pro 9+; `ida-db-inventory.md` documents SE 1.5.97 `.i64` |
| `skylink` (`-SkyLink`, v1.7.0) | Listed upstream | Listed (Steam 1.6.1130–1.6.1170 / 1.7.104, GOG 1.6.1179) | No | Requires matching SKSE + Address Library; read-only in menus blocked |
| `devbench` (`-DevBench`, v1.43.0) | Yes | Yes | Yes (`DEVBENCH_GAME=vr`) | Port 8920 (SE/AE), 8921 (VR); off-thread `/api/health` |

---

## Install or Update

Prerequisites: Windows 10 (1803+) or 11 x64, Mod Organizer 2, and a coding agent.

```powershell
.\setup.cmd -Yes -Mo2Dir "<folder containing ModOrganizer.ini>"
```

Optional flags:
- `-Ghidra` — install JDK 25, Ghidra 12.2, `pyghidra-mcp` venv, and CommonLibSSE `.gdt` (~2 GB).
- `-Ida` (plus optional `-IdaDir`, `-IdaDbDir`) — install headless `idalib-mcp` (requires licensed IDA Pro 9+).
- `-SkyLink` — install SkyLink AI server + new MO2 mod `SkyLink AI` (enable it manually in MO2).
- `-DevBench` (plus optional `-DevBenchVersion`) — install `devbench-bridge.exe` outside MO2 VFS + new MO2 mod `DevBench` (enable it manually in MO2).
- `-NoPapyrus` — skip installing the open-source Papyrus compiler.

Verify your installation:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\agents\doctor.ps1 -Fix
python scripts\agents\selftest.py
```

To update: `git pull`, rerun `setup.cmd` with your options, then in Claude Code run `/plugin marketplace update skyrim-tools` and restart. Russian guide: [INSTALL.md](INSTALL.md).

---

## Connect Your AI Agent

In Claude Code, `setup.cmd` registers the plugin and `.mcp.json` automatically (launching `skyrim-gateway`). For any other client, generate a ready-to-paste config with resolved paths:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\agents\connect.ps1 -Client codex -Gateway
# Supported -Client values: claude, codex, vscode, cursor, windsurf, cline, gemini, opencode, dsh, json
```

Link skills as junctions (so edits propagate live):

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\agents\connect.ps1 -Client codex -LinkSkills
```

See [docs/mcp-clients.md](docs/mcp-clients.md) for per-client configs and pitfalls, and [gateway/README.md](gateway/README.md) for gateway CLI flags (`--lazy-tools`, `--policy`, `--policy-mode`).

---

## Practical Scenarios

### 1. Inspect and diff ESP/ESM plugins
- Offline preflight (masters, order, 254/4096 limits, TES4 1.71 headers):
  `python scripts\esp\plugin_check.py --json`
- Record-level diff between mod versions:
  `python scripts\esp\espdiff.py diff OldMod.esp NewMod.esp`
- Raw subrecord search without houseCARL:
  `python scripts\esp\espscan.py MyMod.esp text "Iron"`

### 2. Find mod conflicts and patch safely
- Ask via `housecarl_records` / `housecarl_asset_status` who wins a record or file.
- Discover permissions and parameters first with `gateway_discover {query: "apply"}`.
- All patches land in a **new MO2 mod folder** (never in another author's mod); protected files (`ModOrganizer.ini`, `plugins.txt`, `modlist.txt`, `<game>\Data`) are blocked by gateway policy guards.

### 3. Reverse-engineer an engine function
- Map a crash address to SE `REL::ID` and AE equivalents:
  `python scripts\re\addrlib.py off 5B2FF0`
  `python scripts\re\se2ae.py se-id 35565 --json`
- Decompile via `ida_idb_open` (`run_auto_analysis: false`) + `ida_decompile`, or via Ghidra `decompile_function`.

### 4. Analyze an SKSE plugin or crash/load failure
- One-command postmortem of the last session:
  `python scripts\logs\postmortem.py`
- Triage DLL loading & crash signatures:
  `python scripts\logs\skse_load_status.py`
  `python scripts\logs\crash_triage.py`
- Resolve plugin DLL symbols from its `.pdb`:
  `python scripts\re\pdbsym.py SomeMod.dll 2636A`

### 5. Look up engine classes, structs, and Papyrus/Mutagen schemas
- Unified search across all 15 skills, 4 `index.jsonl` corpora, and `data/se_id_names.tsv`:
  `python scripts\agents\knowledge_search.py search "GetActorValue" --domain papyrus`
  `python scripts\agents\knowledge_search.py search "ARMO" --domain mutagen`
  *(Or call `gateway_knowledge` directly over MCP.)*
- Check already-reversed `SkyrimSE.exe.i64` singletons, vtables, and `RE::*` struct sizes in [skills/skyrim-reverse-engineering/references/ida-db-inventory.md](skills/skyrim-reverse-engineering/references/ida-db-inventory.md).

### 6. Debug a running game safely
- Check off-thread liveness (distinguishes running vs paused vs hung):
  `python scripts\live\devbench.py health --alive`
- Capture and diff before/after gameplay snapshots:
  `python scripts\live\devbench.py snapshot before.json`
  `python scripts\live\devbench.py diff before.json after.json`
- Through MCP, mutating calls (`devbench_console`, `ExecuteConsoleCommand`, `SaveGame`) are gated by `gateway_plan` -> `gateway_apply {plan_id, confirm: true}`.

### 7. Build and verify a new SKSE plugin or Papyrus mod
- Author native C++ plugins following [skills/skse-plugin-authoring/SKILL.md](skills/skse-plugin-authoring/SKILL.md) (CommonLibSSE-NG SE/AE/VR rules, hooks, event sinks, DevBench C-ABI).
- Compile `.psc` -> `.pex` using the live MO2 import order and generated vanilla headers:
  `python scripts\papyrus\papyrusc.py compile MyScript.psc -o "<NewMod>\Scripts"`
- Verify the release zip/folder against CodeHair's 55 static rules:
  `python scripts\esp\mod_verify.py verify MyMod.zip --out _verify --target se`

---

## Documentation Index

- [AGENTS.md](AGENTS.md) — single source of truth for coding agents (layout, env vars, MCP servers, scripts, rules).
- [skills/README.md](skills/README.md) — index of all 15 Agent Skills and lookup conventions.
- [gateway/README.md](gateway/README.md) — `skyrim-gateway` usage, flags, built-in tools, and build/test commands.
- [docs/design/gateway.md](docs/design/gateway.md) — gateway design spec (implemented, opt-in, and roadmap).
- [docs/mcp-clients.md](docs/mcp-clients.md) — MCP configuration for every supported AI client.
- [FEATURES.md](FEATURES.md) / [INSTALL.md](INSTALL.md) — Russian user guides.
- [CONTRIBUTING.md](CONTRIBUTING.md) — repository conventions and testing rules.
- [CHANGELOG.md](CHANGELOG.md) — release history.
