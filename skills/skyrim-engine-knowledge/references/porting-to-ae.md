# Porting a Skyrim SE 1.5.97 Mod to AE (1.6+ / 1.7+)

Checklist for checking or porting an SE 1.5.97 mod onto AE (1.6.x / 1.7.x). Plugins, scripts, meshes and textures
usually need no conversion; almost all breaking work is in SKSE DLLs and multi-version FOMOD installers.

Adapted from `skyrim-ai-assistant-toolkit` `port-to-ae` (c) 2026 WingedGuardian, MIT License; GOG target, CommonLib
migration stage and exact-version FOMOD pattern follow [Every Runtime](https://www.nexusmods.com/skyrimspecialedition/mods/202809)
by Illrigger (`github.com/jturnley/skyrim-multi-runtime-port`, MIT).

---

## Step 1: Identify the exact runtime and store

`SkyrimSE.exe` `ProductVersion` distinguishes SE (`1.5.97`) from AE (`1.6.x` / `1.7.x`). All share the
`Skyrim Special Edition` naming (except GOG/Epic `My Games` folders) and `skse64.log`.

| Store | Game version | SKSE build (check skse.silverlock.org for current) | `My Games` folder |
|---|---|---|---|
| Steam, SE | 1.5.97 | 2.0.20 | `Skyrim Special Edition` |
| GOG, AE | 1.6.1179 | 2.2.6 (separate GOG build) | `Skyrim Special Edition GOG` |
| Steam, AE | 1.7.104 | 2.3.1 | `Skyrim Special Edition` |
| Epic | any | none (SKSE does not support Epic) | `Skyrim Special Edition EPIC` |

- **GOG AE is `1.6.1179`, not Steam's `1.6.1170`**, and needs the GOG SKSE archive. Always name GOG separately when
  listing supported runtimes.
- Some Steam users stay pinned on `1.6.1170`; confirm which builds must be supported before starting.

## Step 2: SKSE DLL audit

For every DLL under `SKSE/Plugins/`:

- Check whether the author ships an AE build or a version-independent CommonLibSSE-NG + Address Library build.
- **Exports:** AE-capable DLLs export `SKSEPlugin_Version`. A `no version data` line in `skse64.log` means the DLL
  exports only `SKSEPlugin_Query` (SE 1.5.97 build). Often another mod bundles an older copy of the same DLL and wins
  by MO2 priority (`skse-plugin-authoring` -> `references/load-failures.md`).
- **Address Library (Nexus 32444):** SE 1.5.97 uses `version-1-5-97-0.bin`; AE uses `versionlib-<game version>.bin`
  (e.g. `versionlib-1-7-104-0.bin`). Install the exact file matching the game exe.
- **Offsets:** hardcoded RVAs match only one build. Replace with Address Library IDs (`REL::RelocationID(se, ae)` in
  CommonLibSSE-NG), verified per call site with `scripts\re\addrlib.py` or Ghidra — never invent or extrapolate IDs.
- **Struct layouts (1.6.629+):** keep CommonLibSSE-NG's default version-independent flags (`0x3`/`0x1` with
  `StructsPost629`). `add_commonlibsse_plugin(... STRUCT_DEPENDENT)` emits `0x2`/`0x1` (pre-1.6.629 structs).
- Rebuild from the source matching the exact DLL version enabled in MO2, never an unrelated release.
- Never ship a renamed copy of another runtime's DLL; mark unsupported builds explicitly.

### Migrating from an old or private CommonLib to CommonLibSSE-NG

Treat this as its own stage — it is the longest and riskiest part of a port:

1. Pin a CommonLibSSE-NG commit/tag whose docs cover every target runtime; check APIs against its headers.
2. List every touchpoint (types, hooks, IDs, events, init) with its NG equivalent or `"none"`.
3. Audit every direct read of fields whose layout moved (`Actor`, `TESObjectREFR`, menus), including raw offsets and
   `reinterpret_cast`. Switch to NG runtime accessors (e.g. `GetActorRuntimeData()`). **A clean compile does NOT prove
   layout safety.**
4. Build and verify the runtime the mod already supported first, then add AE/other runtimes.

## Step 3: Plugins (ESP / ESM / ESL)

- Light plugins (`ESL`) with TES4 header `1.70` and object IDs `0x800`–`0xFFF` work on every SE and AE build.
- From SE/AE `1.6.1130`, header `1.71` allows object IDs from `0x001`. Older builds (`< 1.6.1126`) need
  `BackportedESLSupport.dll` (`BEES`); VR needs `skyrimvresl.dll`. Run `python scripts\esp\plugin_check.py` to verify.
- Creation Club plugins are mostly ESL-flagged (some `.esm`); check `plugins.txt` before assuming they exist.
- Masters and ONAM rules match SE.

## Step 4: Scripts, meshes, textures

- `.pex` files compiled for SE run unchanged on AE (same Papyrus VM). Check SKSE version for SKSE natives.
- Meshes (`BSTriShape`) and textures need no conversion.

## Step 5: FOMOD exact-version matching (when shipping one DLL per runtime)

In both MO2 and Vortex, `gameDependency version="X"` means **X or newer**, with no negation operator. A bare
`version="1.6.1170"` rule therefore also matches GOG `1.6.1179` and Steam `1.7.x` and installs the wrong DLL.

Use ordered `typeDescriptor` patterns (first match wins):

1. Next patch version up (`1.6.1170.1`) -> `NotUsable`
2. Exact target version (`1.6.1170.0`) -> `Required`
3. Default -> `NotUsable`

- Install **no DLL** on unrecognized versions rather than falling back to the nearest build.
- For **Skyrim VR** in the same FOMOD, `SkyrimVR.exe` reports `1.0.0.0` in its fixed version resource, so offer an
  explicit visible `"Skyrim VR"` choice instead of trusting a `gameDependency` version check.
- Walk every supported version plus one unsupported version through the pattern list before shipping.

## Step 6: Verification and reporting

- Run `python scripts\misc\archive_triage.py <archive>` to inspect DLL exports and destinations before installing.
- After the user launches on AE, inspect `skse64.log` via `python scripts\logs\skse_load_status.py`.
- Report four buckets: **Works as-is**, **Needs AE build / Address Library**, **Needs rework** (offsets/structs), and
  **Recommended testing**. Never claim AE support is verified until the user has run it on AE.
