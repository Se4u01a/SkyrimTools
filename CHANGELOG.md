# Changelog

Versions follow `.claude-plugin/plugin.json`; each has a git tag `vX.Y.Z`. Upgrade: `git pull`, run `setup.cmd`
again, then in Claude Code `/plugin marketplace update skyrim-tools` and restart the session.

## 1.6.0 — 2026-12-27

### New
- **DevBench integration (`setup.cmd -DevBench`)**: installs DevBench `v1.43.0` (`devbench-bridge.exe` outside MO2's VFS + new MO2 mod `DevBench`), adds `scripts/run_devbench.cmd`, adds the `devbench` backend to `skyrim-gateway` (`devbench_` prefix + live `notifications/tools/list_changed` forwarding), adds stdlib loopback REST client `scripts/live/devbench.py`, rewrites `skyrim-live-game`, and adds `skills/skse-plugin-authoring/references/devbench-integration.md`.
- **IDA Pro MCP (`setup.cmd -Ida`) & cross-runtime SE/AE lookup**: integrates headless `idalib-mcp` (`mrexodia/ida-pro-mcp` v2.0.0, MIT, requires licensed IDA Pro 9+) via `scripts/re/run_ida_mcp.cmd`, adds 5th backend `ida` (`ida_` prefix) to `skyrim-gateway`, adds stdlib `scripts/re/se2ae.py` (`REL_ID_Offset_data` SE 1.5.97 <-> AE 1.6.318/1.6.1170 ID/offset/diff lookup), adds IDA workspace paths to `scripts/re/skyrim_paths.py`, adds `skills/skyrim-reverse-engineering/references/ida-pro-mcp.md`, and documents the verified `SkyrimSE.exe.i64` inventory in `ida-db-inventory.md` (79,675 named functions, 43,192 local types, 7,280 vtables, 26 verified `.data` singletons, and 384 deeply annotated subsystems beyond CommonLibSSE-NG).
- **Offline toolkit scripts & vendored CodeHair 0.10.1 (MIT)**: adds `scripts/logs/postmortem.py`, `scripts/esp/plugin_check.py`, `scripts/esp/mod_verify.py` + `vendor/codehair/` (55 rules, LF-normalized SHA-256 lockfile `vendor/codehair.lock.json`), `scripts/esp/_mo2.py`, `scripts/misc/archive_triage.py`, and `scripts/misc/logging_registry.py` (adapted from `skyrim-ai-assistant-toolkit` v4.6.0, MIT).
- **Knowledge references**: adds `porting-to-ae.md`, `mo2-and-fomod.md`, `vanilla-mechanics.md`, and `quest-doctor.md`.

### Updated
- **`scripts/save/cosave_info.py`**: upgraded to the real SKSE v1 binary plugin-block and chunk layout with structural diagnostics (exit 1 on any damage).
- **`scripts/logs/_paths.py`**: runtime-aware SE/VR `Documents\My Games` resolution plus stdlib `exe_version()`.
- **Skills, docs, and wiring**: updated `skse-plugin-authoring`, `skyrim-engine-knowledge`, `skyrim-troubleshooting`, `skyrim-reverse-engineering`, `skyrim-local-toolbox`, `doctor.ps1`, `connect.ps1`, `.vscode/mcp.json`, `THIRD_PARTY_NOTICES.md`, `selftest.py` (`t_se2ae`, `t_live_ida`, `t_plugin_check`, `t_archive_triage`, `t_logging_registry`, `t_mod_verify`, `t_devbench`), and all agent adapters/READMEs for all five MCP backends.

### Fixed
- **`setup.ps1`**: added bracket-safe `.NET IO` helpers (`Ensure-DirLiteral` / `Copy-TreeLiteral`) for MO2 paths containing `[`/`]` (e.g. `[STB]`), plus automatic recovery from stale `SKYRIM_RE_DIR` values.
- **`.gitignore`**: anchored `/re/` so root `re/` stays ignored while new scripts under `scripts/re/` are tracked by git.
- **`skills/skyrim-troubleshooting/references/conflicts-and-paths.md`**: corrected stale VR-first wording.

Verified: static `selftest.py` (28 passed, 0 failed, 1 skipped), live MCP checks (`houseCARL schema`, `IDA Pro`, `skyrim-gateway`), Go `gateway` checks (`gofmt`, `go vet`, `go test -count=1 ./...`), `setup.cmd -DevBench`/`-Ida` (IDA Pro `9.3.260421`), `doctor.ps1` (29 ok, 0 fail), and live `SkyrimSE.exe.i64` open/lookup/decompile/close smoke test. Live DevBench runtime inside `SkyrimSE.exe` was not tested in game.

## 1.5.1 — 2026-12-09

### Updated
- **houseCARL `v2.2.3`**: updated the default release tag in `setup.ps1` and the CI MCP schema check (SHA-256 verified); updated `housecarl_compact_plugin` → `housecarl_esl_flag` in `selftest.py` and `skse-plugin-authoring`.
- **SkyLink AI `v1.7.0`**: updated the pinned release and SHA-256 in `setup.ps1`, added support for the v1.7.0 FOMOD layout (`00 Core\SKSE\Plugins`), gateway stop and `skylink.json` cache invalidation on upgrade.
- **Skyrim RE Toolkit GDT (`gdt-2026-08-29`)**: `setup.cmd -Ghidra` now downloads the SHA-256-pinned CommonLibSSE `.gdt` archive automatically (SE or AE); `run_ghidra_mcp.cmd` and `doctor.ps1` auto-detect `CommonLibSSE_*.gdt` (preferring SE).
- **`connect.ps1 -Gateway`**: emit a single shared `skyrim-gateway` MCP block for any client (Codex, VS Code, Cursor, Windsurf, Cline, Gemini CLI, opencode, JSON); added `skylink` to `.vscode/mcp.json`.
- **MCP Go SDK `v1.9.1`** in `gateway/go.mod`.

### Fixed
- **`skyrim-gateway`**: serialized per-backend `refreshTools` and deduplicated `Discover` vs `OnStarted` per start count, switched schema cache writes to `os.CreateTemp` + rename, and prevented caller context cancellation during `Ensure` from incrementing backend failure counts.
- **`selftest.py`**: let explicit process environment variables (`HOUSECARL_EXE`, `SKYRIM_*`) override `HKCU\Environment` registry values in `user_env()`.
- **Agent adapters & docs**: deduplicated `.clinerules/`, `.cursor/rules/`, `.windsurf/rules/`, and `.github/copilot-instructions.md` into concise pointers to `AGENTS.md`; fixed `GEMINI.md` script path and synchronized all docs and skills.

## 1.5.0 — 2026-11-24

### New
- **skyrim-gateway (phase 0)**, `gateway/` (Go): the plugin's `.mcp.json` now starts one server,
  `scripts\run_gateway.cmd`, instead of three. A per-user daemon shares one houseCARL, one Ghidra JVM and one
  SkyLink connection between all sessions, starts each on first use from a cached schema, stops it when idle,
  restarts it after a crash and answers with structured errors (`NOT_INSTALLED`, `BACKEND_LOCKED`,
  `GAME_NOT_RUNNING`, ...). Setup downloads the versioned Windows x64 exe from the matching SkyrimTools release
  and verifies its SHA-256. The release includes a checksum file for manual downloads. Design: `docs/design/gateway.md`.
- **Live game bridge (optional).** `setup.cmd -SkyLink` installs [SkyLink AI](https://github.com/jarvann/SkryimMCM)
  v1.5.0 (SHA-256 pinned): the MCP server `skylink` into `%SKYRIM_TOOLS_HOME%\skylink` and two SKSE DLLs into the
  `SkyLink AI` mod that the user enables in MO2. Upstream lists SE 1.5.97 and AE support. The MCP handshake was checked
  outside the game.
- **Log triage** (`scripts\logs\`): `crash_triage.py` (CrashLogger / trainwreck dumps, incl. `SKSE\Crashlogs`, ranked
  signatures, `--known` rulings), `papyrus_triage.py` (Papyrus log error shapes by script), `skse_load_status.py` (what
  SKSE did with every DLL), `mirror_logs.py` (append-only copy before the next launch rotates them).
- **Saves and plugins**: `scripts\save\ess_scan.py` (SE/AE `.ess`: header, plugin table, form IDs, search; own LZ4
  decoder), `scripts\save\cosave_info.py` (`.skse` chunk inventory), `scripts\esp\espdiff.py` (record-level diff and
  summary of plugins). An incomplete parse is reported INCONCLUSIVE, never as a clean result.
- Skills `skyrim-engine-knowledge` (engine, Papyrus runtime, records, save safety, NIF/audio, VR differences) and
  `skyrim-troubleshooting` (crash, freeze, Papyrus errors, DLL load failures, saves, mod-change safety).
- The scripts and the knowledge are adapted from
  [skyrim-ai-assistant-toolkit](https://github.com/WingedGuardian/skyrim-ai-assistant-toolkit) (MIT); see
  `THIRD_PARTY_NOTICES.md`.

### Fixed

- Setup defaults to houseCARL 2.2.0 and retains the relative-path fix for portable MO2 instances. Updated skills use
  `housecarl_layer`, the shared file selectors, and SPID/KID reach queries. CI checks the documented tool names and
  input parameters against `tools/list` from the official 2.2.0 binary.

## 1.4.0 — 2026-11-11

### New
- **Papyrus compiler.** `scripts\papyrus\papyrusc.py compile|imports|headers|which` and the skill `papyrus-compiler`:
  `.psc` -> `.pex` with the open-source [papyrus-compiler](https://github.com/russo-2025/papyrus-compiler) (MIT) or the
  Creation Kit's `PapyrusCompiler.exe`. The import path is the live MO2 load order in priority order (first provider
  wins, like the VFS). The vanilla `.psc` that ship only with the Creation Kit are replaced by declaration headers
  generated from the game's own `.pex` in `Skyrim - Misc.bsa`, with parameter defaults from the `papyrus-reference`
  corpus. Output into an installed mod or the game's `Data` is refused.
- `setup.cmd` step 2b installs papyrus-compiler 2026.03.15 (SHA-256 pinned) into
  `%SKYRIM_TOOLS_HOME%\papyrus-compiler`; `-NoPapyrus` skips it. `doctor.ps1` reports the compiler.
- **Self-test and CI.** `python scripts\agents\selftest.py`: every script compiles and prints usage instead of a
  traceback (checked as on a clean English Windows), synthetic fixtures (plugin with a compressed record, INI, SWF,
  thread snapshot, a fake MO2 + BSA + stub compiler for papyrusc), PowerShell parse, EOL/BOM rules, manifests, skill
  frontmatter, every `index.jsonl` target, Markdown links. `--live` checks the real data and MCP launchers of this
  machine, `--ghidra` the pyghidra-mcp launcher, `--net` Nexus. GitHub Actions runs the static part on every push and
  turns a failed check into an annotation.

### Fixed
- `font_has.py --help` crashed on a cp1252 console (Cyrillic in the docstring).
- `addrlib.py --help` failed when the Address Library `.bin` was not installed.

## 1.3.0 — 2026-11-11

### New
- The heavy parts (`re\`, `houseCARL\`, `houseCARL-data\`, `tools\`) may sit in the gitignored repo root; the
  launchers and `doctor.ps1` fall back to them when the variables point at a folder that no longer exists.
- `run_ghidra_mcp.cmd` passes the Skyrim RE Toolkit GDT as `--gdt` when present; `scripts\run_sage_havok.cmd`
  launches SageHavokEditor. AGENTS.md 5.1 lists these optional, hand-installed tools.

### Fixed
- `pdbsym.py` resolved no names (wrong `SYMBOL_INFOW.SizeOfStruct`, deferred symbol loads).
- `thread_stacks.py` crashed on non-English Windows (tasklist prints in the OEM code page).
- `build_id_names.py` with a wrong argument overwrote `data/se_id_names.tsv` with an empty table.
- The Ghidra fallback path contained `..`, which Ghidra rejects as a project path.
- Every CLI script prints usage on `-h`/`--help` or missing arguments instead of a traceback.

## 1.2.0 and earlier

No changelog; see `git log`.
