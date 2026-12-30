# IDA Pro MCP (`idalib-mcp`)

Headless IDA Pro 9+ over MCP via [mrexodia/ida-pro-mcp](https://github.com/mrexodia/ida-pro-mcp) v2.0.0 (`127f4da`, MIT).
Optional: requires a licensed IDA Pro 9+ installation with `idalib`. Installed by `setup.cmd -Ida` into
`%LOCALAPPDATA%\SkyrimTools\ida-mcp\venv`; launched by `scripts\re\run_ida_mcp.cmd`.

In `skyrim-gateway` every tool is prefixed with **`ida_`** (`ida_idb_open`, `ida_decompile`, ...). When calling
`scripts\re\run_ida_mcp.cmd` directly over stdio (or `--http`), tool names have no prefix (`idb_open`, `decompile`).

## When to use IDA vs Ghidra

| Use case | Prefer |
|---|---|
| `SkyrimSE.exe` 1.5.97 analysis when `%SKYRIM_IDA_DB_DIR%\SkyrimSE.exe.i64` is present | **IDA (`ida_*`)** — already reversed, Hex-Rays pseudocode, structs, xrefs |
| Cross-runtime SE 1.5.97 <-> AE 1.6.318/1.6.1170 ID/offset lookup | **`scripts\re\se2ae.py`** (offline, reads `REL_ID_Offset_data\`, no IDA/Ghidra startup) |
| Clean binary with CommonLibSSE `.gdt` archives or no IDA Pro license | **Ghidra (`pyghidra-mcp`)** |
| Batch edits/renames/types persisted in `.i64` | **IDA (`ida_*`)** with explicit `ida_idb_save` / `ida_idb_close(save=true)` |

## Session model (mandatory `database=` argument)

`idalib-mcp` runs a supervisor that spawns persistent detached worker processes (one per database, idle TTL 1 hour).
A worker started by one client can be adopted by the next client.

**Every analysis tool requires `database=<session_id>`** returned by `ida_idb_open` (or listed by `ida_idb_list`).
Filenames and paths are not accepted for `database`.

Management tools:
- `ida_idb_open(input_path, mode="prefer_headless", run_auto_analysis=True, build_caches=True, init_hexrays=True, preferred_session_id="")`
- `ida_idb_list()` — lists open sessions and running GUI IDA instances (`adopted`, `backend`, `is_active`, PIDs).
- `ida_idb_close(database, save=True)` — saves (if true), unregisters, and terminates an owned worker (adopted instances are detached, not killed).
- `ida_idb_save(database, path="")` — saves the session's IDB to disk.

`mode` values: `prefer_headless` (default), `force_headless`, `prefer_gui`, `force_gui`.

### Opening the pre-reversed `SkyrimSE.exe.i64`

Before reversing anything manually, check **[ida-db-inventory.md](ida-db-inventory.md)** for already-named classes,
verified `.data` singletons (and `0x1426...` ghost-label traps), vtables, `RE::*` struct sizes, and entry-point functions.

The reversed database lives at `%SKYRIM_IDA_DB_DIR%\SkyrimSE.exe.i64` (default `%SKYRIM_RE_DIR%\ida\SkyrimSE.exe.i64`, ~905 MB).

**NEVER re-run auto-analysis on `SkyrimSE.exe.i64`.** Always pass `run_auto_analysis=false`:

```json
{
  "input_path": "<SKYRIM_IDA_DB_DIR>\\SkyrimSE.exe.i64",
  "run_auto_analysis": false,
  "build_caches": false,
  "init_hexrays": true,
  "preferred_session_id": "skyrim"
}
```

Then close cleanly when finished without mutating the base database (unless you intentionally renamed/commented):
`ida_idb_close({"database": "skyrim", "save": false})`.

## Core tools (prefix `ida_` in `skyrim-gateway`)

All SkyrimSE.exe 1.5.97 addresses are absolute (`0x140000000 + RVA`; e.g., `Main::Update` RVA `0x5B2FF0` -> `0x1405B2FF0`).
Always pass `database="skyrim"` (or your session ID).

| Tool | Purpose |
|---|---|
| `ida_lookup_funcs(queries)` | Function info by address or name (single string, comma-separated, or list) |
| `ida_list_funcs(queries)` / `ida_list_globals(queries)` | Paginated, filtered function / global lists |
| `ida_decompile(addr)` | Hex-Rays pseudocode for function at address or name |
| `ida_disasm(addr)` | Full disassembly with arguments and stack frame |
| `ida_analyze_funcs(addrs)` | Combined summary: decomp, asm, xrefs, callers, callees, strings, constants, basic blocks |
| `ida_xrefs_to(addrs)` / `ida_xrefs_to_field(queries)` | Cross-references to addresses or specific struct fields |
| `ida_callees(addrs)` / `ida_callgraph(roots, max_depth)` | Direct callees and bounded call graphs |
| `ida_basic_blocks(addrs)` | CFG basic blocks with successors and predecessors |
| `ida_search_structs(filter)` / `ida_read_struct(queries)` | Search local structs and read struct fields at an address |
| `ida_get_bytes` / `ida_get_int` / `ida_get_string` / `ida_get_global_value` | Memory reads from the IDB |
| `ida_find_bytes(patterns, limit, offset)` | Signature / byte-pattern scan (e.g. `"48 8B ?? ??"`) |
| `ida_find_regex(queries)` / `ida_find_insns(sequences)` / `ida_find(type, targets)` | String regex, instruction sequences, immediates/refs |
| `ida_int_convert(inputs)` | Exact hex/dec/bytes/ASCII conversion (avoid doing base conversions mentally) |
| `ida_stack_frame` / `ida_declare_stack` / `ida_delete_stack` | Inspect or edit function stack frames |
| `ida_set_type` / `ida_infer_types` / `ida_declare_type` | Local type library and prototypes |
| `ida_rename(batch)` / `ida_set_comments(items)` / `ida_add_bookmark` | Batch rename (`func`/`data`/`local`/`stack`), comments, bookmarks |
| `ida_py_eval(code)` | Run IDAPython inside the worker's main thread (returns `result`/`stdout`/`stderr`) |

## IDAPython quick reference (for `ida_py_eval`)

Adapted from `ida-pro-mcp/skills/idapython/SKILL.md` (MIT). Use modern `ida_*` modules; avoid legacy `idc`.

| Task | Module | Key calls |
|---|---|---|
| Bytes / flags | `ida_bytes` | `get_bytes(ea, size)`, `get_flags(ea)`, `patch_bytes` |
| Functions | `ida_funcs` | `get_func(ea)`, `get_func_name(ea)`, `add_func` |
| Names | `ida_name` | `get_name(ea)`, `set_name(ea, name, SN_NOCHECK)`, `demangle_name` |
| Types / structs | `ida_typeinf` | `tinfo_t`, `parse_decl`, `apply_tinfo`, `udt_type_data_t` |
| Hex-Rays | `ida_hexrays` | `decompile(ea)`, `cfunc_t`, `lvar_t`, `ctree_visitor_t` |
| Segments | `ida_segment` | `getseg(ea)`, `get_segm_name(seg)` |
| Xrefs | `ida_xref` | `xrefblk_t`, `idautils.XrefsTo(ea)` |
| Instructions | `ida_ua` | `insn_t`, `decode_insn(insn, ea)` |
| Stack frames | `ida_frame` | `get_frame(pfn)`, `define_stkvar` |
| Iterators | `idautils` | `Functions()`, `FuncItems(ea)`, `Heads()`, `XrefsTo(ea)`, `Strings()` |
| Database info | `ida_ida` | `inf_get_min_ea()`, `inf_get_max_ea()`, `inf_is_64bit()` |
| Flow graphs | `ida_gdl` | `FlowChart(func)` |

```python
# Iterate calls inside a function
import ida_allins, ida_ua, idautils, ida_name
for head in idautils.FuncItems(0x1405B2FF0):
    insn = ida_ua.insn_t()
    if ida_ua.decode_insn(insn, head) and insn.itype == ida_allins.NN_call:
        print(f"{head:#x} -> {insn.Op1.addr:#x} {ida_name.get_name(insn.Op1.addr)}")
```

## Cross-runtime tables (`REL_ID_Offset_data`)

When `%SKYRIM_IDA_DB_DIR%\REL_ID_Offset_data\` is present:
- `offsets-1.5.97.0.txt`, `offsets-1-6-318-0.txt`, `offsets-1-6-1170-0.txt` — `<id>\t<hex_rva>`
- `SE2AE_ids.txt` — `<se_id>\t<ae_id>`
- `SE2AE.txt` — BinDiff-style SE <-> AE diff table (`!` marks unmatched entries)

Query them offline without launching IDA:
```powershell
python scripts\re\se2ae.py se-id 35565 35578
python scripts\re\se2ae.py ae-id 36564
python scripts\re\se2ae.py off 1.6.1170 645EA0
python scripts\re\se2ae.py diff 0x1405B2FF0
```

## HTTP mode and troubleshooting

- Start HTTP mode manually: `scripts\re\run_ida_mcp.cmd --http --host 127.0.0.1 --port 8745`
- Check installation & activation: `scripts\agents\doctor.ps1` (looks for `idalib-mcp.exe`, `ida-config.json`, `SkyrimSE.exe.i64`, `REL_ID_Offset_data\`).
- `idalib is not activated`: run `setup.cmd -Ida -IdaDir "<IDA Pro 9+ folder>"` (writes `%APPDATA%\Hex-Rays\IDA Pro\ida-config.json`).
- Never start `ida-pro-mcp` GUI plugin and `idalib` worker writing to the same `.i64` at once; `idb_list` shows running GUI instances and workers.
- Worker controls via env vars: `IDA_MCP_MAX_WORKERS` (default `4`), `IDA_MCP_OPEN_TIMEOUT` (`1800`), `IDA_MCP_WORKER_CALL_TIMEOUT` (`900`).
