# Changelog

Versions follow `.claude-plugin/plugin.json`; each has a git tag `vX.Y.Z`. Upgrade: `git pull`, run `setup.cmd`
again, then in Claude Code `/plugin marketplace update skyrim-tools` and restart the session.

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
