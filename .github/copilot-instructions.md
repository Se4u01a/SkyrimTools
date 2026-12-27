# SkyrimTools — GitHub Copilot instructions

Read [`AGENTS.md`](../AGENTS.md) before doing anything here — it is the single source of truth for layout, environment variables, MCP servers (`skyrim-gateway`, `housecarl`, `pyghidra-mcp`, `ida`, `skylink`, `devbench`), scripts, tests, and non-negotiable rules.

Before any Skyrim mod work, also read [`skills/skyrim-modding-practices/SKILL.md`](../skills/skyrim-modding-practices/SKILL.md).

VS Code specifics:
- This workspace ships [`.vscode/mcp.json`](../.vscode/mcp.json) (`housecarl`, `pyghidra-mcp`, `ida`, `skylink`, `devbench`). For the shared daemon instead, run `scripts\agents\connect.ps1 -Client vscode -Gateway`.
- Skills live in `skills/<name>/SKILL.md` (index: [`skills/README.md`](../skills/README.md)); read them by bare folder name (`papyrus-reference`, `spid-authoring`, ...).
- Repo self-test: `python scripts\agents\selftest.py`; machine health: `powershell -NoProfile -ExecutionPolicy Bypass -File scripts\agents\doctor.ps1 -Fix`.
