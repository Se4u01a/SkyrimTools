# MO2 Conflicts, USVFS, FOMODs, and Packaging Facts

Operational findings learned on Mod Organizer 2 (SE/AE/VR) installs. Adapted from `skyrim-ai-assistant-toolkit`
`KNOWLEDGEBASE.md` (c) 2026 WingedGuardian, MIT License.

---

## Two independent winners: records vs files

What appears in game often comes from **two separate conflict winners**:

- **NPC FaceGen (`NPC_` record vs loose files):** the `NPC_` record is won by plugin load order; its loose FaceGen
  (`meshes/actors/character/FaceGenData/FaceGeom/<plugin>/<FormID>.nif` and `FaceTint` DDS) is won by MO2 mod
  priority. Split winners produce missing/wrong or headless NPCs. Rule: the mod winning the `NPC_` record must also
  win its FaceGen. A FaceGen patch instructing users to place mod X above mod Y must patch **every** NPC whose FaceGen
  both mods ship, not just the ones broken on one setup.
- **Loose `.pex` vs BSA `.pex`:** a loose script overrides any `.pex` inside a BSA **regardless of MO2 priority**.
  Two overhauls replacing the same vanilla scripts — one loose, one packed — leave the loose scripts paired with the
  later plugin's records (script/record mismatch). Pick one mod or pack/hide deliberately.
- **Interface SWFs:** resource packs sometimes ship stock `interface/*.swf` (e.g. `Beyond Skyrim Assets`:
  `hudmenu.swf`, `map.swf`, `SkyUI/mapMarkerArt.swf`). Placed above a UI reskin they silently revert it. Diff file
  winners for moved mods after sorting.

## Patch mastering & plugin evolution traps

- **Master every overrider, not just today's winner.** If plugins A and B both override a record and neither masters
  the other, LOOT is free to swap them. A patch mastering only today's winner loses when LOOT reorders them. Scan all
  active plugins for the FormIDs (`housecarl_check` or `espscan.py`) and master every overrider.
- **`.esp` -> `.esl` swaps across major versions** often drop or renumber FormIDs (e.g. proxy records removed). Simply
  rewriting a dependent patch's `MAST` header leaves dangling references.
- **Overhauls reusing vanilla FormIDs under new EditorIDs** (e.g. Scion, Sacrosanct): porting a feature across them
  requires copying records to **new** FormIDs, never sharing vanilla IDs.

## `modlist.txt` semantics

`<instance>/profiles/<profile>/modlist.txt` (CRLF) stores **highest priority first**:
- `+` enabled mod, `-` disabled mod.
- A separator line (`-<name>_separator`) appears **after** its members (its members are the lines *above* it up to the
  previous separator).
- Always assert same line count and same line multiset if generating a sorted copy (and never edit while MO2 runs).

## `usvfs 0.5.7.1` .NET directory-listing bug (MEASURED 2026-10-29)

In `usvfs 0.5.7.1`, `hooks/file_information_utils.h` mapped `FileFullDirectoryInformation` (class 2, used by .NET) to
`FILE_ID_FULL_DIR_INFORMATION`, shifting filenames by 12 bytes (offset 80 vs 68). Reads break duplicate skipping; writes
mangle names (e.g. `1hm_be1hm_be`, `0_mast0_`, `info.iin`). Pandora Behaviour Engine+ and any .NET tool reading the
VFS fail (`Event/variable table mismatch`, `DirectoryNotFoundException`).

- Fixed in **`usvfs 0.5.7.2`** (commit `de356fb2`).
- **Check `usvfs_x64.dll` `FileVersion` specifically:** one install had x86 and both proxy DLLs at `0.5.7.2` while
  `usvfs_x64.dll` remained on `0.5.7.1`.

## FOMOD installers & MO2 behavior (MEASURED 2026-11-01)

- **Layout:** `fomod/info.xml` + `fomod/ModuleConfig.xml` + one folder per option. Assert the set of `<folder source="...">`
  matches the packed directories. Exclude `.DS_Store` / `Thumbs.db`.
- **Offline XSD validation quirk:** `ModConfig5.0.xsd` redefines `gemm/ModConfig5.0.xsd`, which contains a leading
  space (`type=" xs:string"`) that breaks `libxml2`. Fetch both with `curl -L`, strip the space locally, point the
  redefine at the local copy, then validate with `xmllint --noout --nonet --schema ModConfig5.0.xsd ModuleConfig.xml`.
- **Variant plugins vs `SelectAny` add-on:**
  - When a patch needs different master sets, ship one identically named plugin per combination in its own option folder
    and install exactly one.
  - When an optional mod only adds fields onto records the patch already overrides, ship a small separate add-on plugin
    in a `SelectAny` group (`defaultType NotUsable`, `Recommended` when the optional plugin is `Active`).
- **Auto-detection in `SelectExactlyOne`:**
  - Keep one visible step so the user sees which variant is picked (never hide everything in `conditionalFileInstalls`).
  - Exactly **one** option should evaluate to `Recommended` (MO2 source checks first, yet real builds have preselected
    the last of multiple `Recommended` options).
  - MO2 uses the **first matching pattern** in `dependencyType`: put `Optional` when any unneeded plugin is `Active`,
    then `Recommended` when all needed plugins are `Active`, default `Optional` (positive `Active` checks only).
  - **Never use `Required`** for auto-selection in `SelectExactlyOne` / `SelectAtMostOne` — MO2 disables the entire
    group. `NotUsable` defaults behave similarly.
  - **Never hard-gate a patch FOMOD with `moduleDependencies`:** one disabled master fails with opaque `"problem with
    the fomod"` / `"No conditions were successful in an 'OR' clause"`. Let missing-master checks handle it.
- **Two independent choices:** options set `conditionFlags` without installing files; `conditionalFileInstalls` (after
  `</installSteps>`) maps flag pairs to folders. Note FOMODs cannot inspect MO2 loose-file priority.
- **Archive window name guessing:** without a Nexus `-<modid>-` segment (or `.meta`), MO2 truncates the guessed mod
  name at the first non-letter/underscore/space character (`Foo - Bar.zip` -> `Foo`), even if `info.xml` has `<Name>`.
- **MO2 `meta.ini`:** bundled `meta.ini` values are preserved except download metadata (`installationFile`, `author`,
  `uploader`, etc.); quote values containing commas (QSettings reads commas as lists).

## Nexus API & permissions checks

- Nexus v1 `/games/<domain>/mods/<id>.json` omits the Permissions tab; HTML fetches hit Cloudflare 403. Check each
  page individually — sibling mods by the same author often carry different permissions.
- Anonymous GraphQL lookups here: `scripts\misc\nexus_gql.py` (skill `nexus-api-search`).
- Nexus v3 (`https://api.nexusmods.com/v3`, `apikey` header) can only add a version to an existing file
  (`POST /mod-files/{file_id}/versions` via multipart upload); the first file and page are created on the website.

## Minimal Python SSE BSA v105 layout (read-only)

When houseCARL is unavailable and only header/entry inspection is needed for an SSE BSA v105 (flags `3`: directory and
file names, no default compression):
- Header: `struct "<4s8I"` (36 bytes; field 7 is file-name block length).
- Folder records: `struct "<QIIQ"`.
- Per folder: bzstring name + `struct "<QII"` file records (bit `0x40000000` of file size toggles per-file compression;
  compressed payloads start with a 4-byte uncompressed size).
- Followed by the null-terminated file-name block.
