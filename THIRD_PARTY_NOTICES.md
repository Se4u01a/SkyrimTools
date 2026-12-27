# Third-party notices

SkyrimTools ships no binaries. The entries below are code or text adapted into this repository, and tools that
`setup.cmd` downloads (pinned by SHA-256) into `%SKYRIM_TOOLS_HOME%`, outside the repository.

## Adapted into this repository

### skyrim-ai-assistant-toolkit

- Source: https://github.com/WingedGuardian/skyrim-ai-assistant-toolkit (v4.6.0, commit bb297906, 2026-12-23; originally 206de46, 2026-11-05)
- License: MIT, Copyright (c) 2026 WingedGuardian
- Adapted: `scripts/logs/crash_triage.py`, `scripts/logs/papyrus_triage.py`, `scripts/logs/skse_load_status.py`,
  `scripts/logs/mirror_logs.py`, `scripts/logs/postmortem.py`, `scripts/logs/_paths.py`, `scripts/save/ess_scan.py`,
  `scripts/save/cosave_info.py`, `scripts/esp/espdiff.py`, `scripts/esp/plugin_check.py`, `scripts/esp/mod_verify.py`,
  `scripts/misc/archive_triage.py`, `scripts/misc/logging_registry.py`, and snapshot/gate patterns in
  `scripts/live/devbench.py`; the knowledge in `skills/skyrim-engine-knowledge/` (incl. `porting-to-ae.md`,
  `mo2-and-fomod.md`, `vanilla-mechanics.md`), `skills/skyrim-troubleshooting/` (incl. `quest-doctor.md`),
  `skills/skse-plugin-authoring/references/devbench-integration.md`, and `skills/skyrim-live-game/`.

```
MIT License

Copyright (c) 2026 WingedGuardian

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## Downloaded by setup.cmd (not in this repository)

| Tool | Source | License | Pin |
|---|---|---|---|
| houseCARL | https://github.com/Avick3110/houseCARL | see its release | release tag, SHA-256 from the release digest |
| papyrus-compiler | https://github.com/russo-2025/papyrus-compiler | MIT | 2026.03.15, SHA-256 in `setup.ps1` |
| SkyLink AI (`-SkyLink`) | https://github.com/jarvann/SkryimMCM | MIT (MCP server and launcher), GPL-3.0-or-later (SKSE DLLs) | v1.7.0, SHA-256 in `setup.ps1` |
| DevBench (`-DevBench`) | https://github.com/alandtse/devbench | GPL-3.0-or-later with Modding & Linking Exceptions (DLL and `devbench-bridge.exe`), LGPL-3.0-or-later (`DevBenchAPI.h`/`.cpp`), MIT (`clients/python/`) | v1.43.0, SHA-256 from the release digest |
| ida-pro-mcp (`-Ida`) | https://github.com/mrexodia/ida-pro-mcp | MIT (requires licensed IDA Pro 9+ with `idalib`) | v2.0.0 (`127f4da7aaad8a5eceee98b28a82f7387d22cb4f`) |
| Skyrim RE Toolkit GDT (`-Ghidra`) | https://github.com/ByteBard97/skyrim-re-toolkit | MIT | `gdt-2026-08-29`, SHA-256 in `setup.ps1` |
| Ghidra, Temurin JDK, pyghidra-mcp (`-Ghidra`) | NSA Ghidra, Adoptium, PyPI | Apache-2.0 / GPLv2+CE / see PyPI | `setup.ps1` and `requirements-re.txt` |

### Additional MIT-licensed code & references in this repository

- **CodeHair** (`vendor/codehair/`, lockfile `vendor/codehair.lock.json`):
  https://github.com/CageTV/codehair, v0.10.1 (commit `4b47a97440b0502c7a02dd157fab75095a1ea741`), MIT License
  (see `vendor/codehair/LICENSE`), with the six Windows/Skyrim fixes carried from `skyrim-ai-assistant-toolkit` v4.6.0.
- **devbench Python client patterns** (`scripts/live/devbench.py`):
  https://github.com/alandtse/devbench (`clients/python/`), MIT License, Copyright (c) 2026 Alan Tse and devbench contributors.
- **Every Runtime** (GOG `1.6.1179`, CommonLib migration stage, and exact-version FOMOD pattern in `skills/skyrim-engine-knowledge/references/porting-to-ae.md`):
  https://github.com/jturnley/skyrim-multi-runtime-port (Nexus 202809), MIT License, Illrigger.
- **ida-pro-mcp** (`skills/skyrim-reverse-engineering/references/ida-pro-mcp.md`, IDAPython quick reference adapted from `skills/idapython/SKILL.md`):
  https://github.com/mrexodia/ida-pro-mcp, v2.0.0 (commit `127f4da7aaad8a5eceee98b28a82f7387d22cb4f`), MIT License, Copyright (c) 2025 Duncan Ogilvie.

SkyLink AI's console-command code is itself adapted from ConsoleUtilSSE by VersuchDrei (MIT), as its README says.
