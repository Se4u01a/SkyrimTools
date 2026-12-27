# SkyrimTools

Read [`AGENTS.md`](../AGENTS.md) before doing anything here — it is the single source of truth for layout, environment variables, MCP servers (`skyrim-gateway`, `housecarl`, `pyghidra-mcp`, `ida`, `skylink`, `devbench`), scripts, and non-negotiable rules.

Before any Skyrim mod work, also read [`skills/skyrim-modding-practices/SKILL.md`](../skills/skyrim-modding-practices/SKILL.md).

Quick checks:
- Machine health: `powershell -NoProfile -ExecutionPolicy Bypass -File scripts\agents\doctor.ps1 -Fix`
- Repo self-test: `python scripts\agents\selftest.py`
- MCP wiring: [`docs/mcp-clients.md`](../docs/mcp-clients.md) (`scripts\agents\connect.ps1 -Client cline`)
