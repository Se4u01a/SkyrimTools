# Integrating an SKSE plugin with DevBench (C-ABI & build fingerprinting)

Two techniques for SKSE plugins you author or debug alongside SkyrimTools: exposing your plugin's own live
inspection/debug tools through DevBench instead of tailing a log file, and logging a one-line struct-layout
fingerprint at `kDataLoaded`.

Source: DevBench v1.43.0 `include/DevBenchAPI.h` (LGPL-3.0-or-later) and `skyrim-ai-assistant-toolkit`
`docs/skse-devbench-tools.md` (c) 2026 WingedGuardian, MIT License.

---

## 1. Cross-plugin C-ABI (`DevBenchAPI.h` / `DevBenchAPI.cpp`)

Instead of inventing a custom named pipe, socket, or log-polling protocol, register tools and events into the
running DevBench host (`http://127.0.0.1:8920` on SE/AE, `8921` on VR, plus MCP `/mcp` and `devbench-bridge`).

### Licensing and how to consume it

- The DevBench SKSE plugin and bridge are **GPL-3.0-or-later** (with Modding & Linking Exceptions), **but**
  `include/DevBenchAPI.h` and `include/DevBenchAPI.cpp` in v1.43.0 are **LGPL-3.0-or-later** (keep
  `include/COPYING` and `include/COPYING.LESSER` if vendored — safe for non-GPL plugins without making your mod GPL).
- Prefer upstream's vcpkg overlay port (`cmake/ports/devbench-api/` in `alandtse/devbench`) over copying the two
  files, because vendored copies drift:

```cmake
find_package(devbench-api CONFIG REQUIRED)
target_link_libraries(YourPlugin PRIVATE DevBench::API)
```

- Check the overlay port's `portfile.cmake` pin and verify host build gates against the DevBench version you target.

### Lifecycle timing: call at `kDataLoaded`, NOT `kPostLoad`

DevBench initializes its host API and cross-plugin listener during its own `kPostLoad`. A consumer plugin running
`kPostLoad` earlier in load order gets `nullptr` silently. On **Skyrim**, call `DevBenchAPI::GetDevBenchInterface001()`
from your **`kDataLoaded`** handler (on Fallout 4: `kPostPostLoad`).

- Returning `nullptr` when DevBench is absent is **normal**, not an error: DevBench must never become a hard
  dependency or load-order requirement. Never dereference without a null check.

### C-ABI & threading contract

```cpp
#include <DevBenchAPI.h>

// Invoked on DevBench's HTTP LISTENER thread — NOT the game's main thread.
// Plain C function or captureless lambda: no std::function or C++ objects across DLL boundaries.
static void StatusTool(void* /*ctx*/, const char* /*argsJson*/, void* sink, DevBenchAPI::WriteFn write)
{
    const auto json = MyMod::Snapshot();   // thread-safe copy kept current by the main thread
    write(sink, json.c_str());             // call exactly once before returning
}

void OnMessage(SKSE::MessagingInterface::Message* msg)
{
    if (msg->type != SKSE::MessagingInterface::kDataLoaded) return;
    if (auto* dvb = DevBenchAPI::GetDevBenchInterface001()) {
        dvb->RegisterTool(
            "mymod.status",
            R"({"description":"MyMod live state","inputSchema":{"type":"object","properties":{}},"readOnly":true})",
            &StatusTool,
            nullptr);
    }
}
```

- **Threading:** `ToolFn` runs on DevBench's listener thread. Never read or write live engine objects there without
  marshaling to the main thread (`SKSE::GetTaskInterface()->AddTask` or a locked/atomic snapshot updated on the main
  thread).
- **Ownership:** call `a_write(a_sink, resultJson)` **exactly once** before returning; DevBench owns the buffer.
- **Descriptor:** `{"description": str, "inputSchema": obj, "readOnly": bool}`. Set `"readOnly": true` for
  non-mutating tools so clients can distinguish reads from writes.
- **Names:** namespace top-level tools (`mymod.status`). Re-registering the same name returns `false` and replaces
  the previous handler.

### `GetBuildNumber()` version gates

`GetBuildNumber()` returns `VERSION_MAJOR * 10000 + VERSION_MINOR * 100 + PATCH`. Calling a vtable slot below its
gate jumps past the end of the interface:

| Min build | Version | Methods | Notes |
|---|---|---|---|
| base | 1.0.0+ | `RegisterTool`, `EmitEvent` | Namespace events as `yourmod.<topic>` |
| `>= 10400` | 1.4.0+ | `RegisterMenuHandler(menuName, ...)` | Alias for `RegisterToolExtension("menu", ...)` |
| `>= 10500` | 1.5.0+ | `RegisterToolExtension(baseTool, key, desc, fn, ctx)` | Base tools: `"inspect"`, `"menu"`, `"capture"`. Include `inputSchema` so DevBench merges extra params into `tools/list` and keeps unknown-arg checking active. Only extend a base tool whose description semantically matches; otherwise use a top-level tool. Renderer mods can override `inspect kind=draws` with `"source"`. |
| `>= 12000` | 1.20.0+ | `SetTimeScale(scale, leaseMs, owner)`, `GetTimeScale()` | Non-blocking, safe from any thread |
| `>= 13400` | 1.34.0+ | `PostNotice(key, source, severity, text, ttlMs)`, `ClearNotice(key)` | Surfaces on every tool reply |
| `>= 14200` | 1.42.0+ | `RegisterProbe(name, desc, ProbeFn, ctx)`, `UnregisterProbe(name)` | Main-thread per-frame scalar sampler (`*a_value`, `*a_sourceFrame` for delayed GPU readbacks). Must be fast and non-blocking; max 32 probes. |

### Tool design & live verification

- Follow the "agentic-renderdoc" pattern: return data synchronously, multiplex related operations under `action`,
  publish complete JSON Schemas, and return actionable error strings.
- Check live registration via:
  - `python scripts\live\devbench.py inspect registrants`
  - `python scripts\live\devbench.py call devbench.selftest "{\"ping\":1}"`
  - `python scripts\live\devbench.py call mymod.status "{}"   # allowed without --write when /api/tools declares readOnly=true`
- DevBench appends `"blockedBy"` (and `"notices"`) to object replies while a modal/main menu is open; tests must
  tolerate those host-added fields.

---

## 2. Build-fingerprint logging at `kDataLoaded`

CommonLibSSE-NG `static_assert`s prove the headers agree with themselves at compile time, not that the DLL sitting in
`mods/` is the runtime or header revision you intended. Log a single line at `kDataLoaded` covering only the types
and offsets your plugin reads:

```cpp
SKSE::log::info("runtime {} | Actor {} | PlayerCharacter {} | TESObjectREFR::loadedData +{:#x}",
    REL::Module::IsVR() ? "VR" : "SE/AE",
    sizeof(RE::Actor),
    sizeof(RE::PlayerCharacter),
    offsetof(RE::TESObjectREFR, loadedData));
```

- **VR sizes differ:** e.g. `BSGeometry` is 416 bytes on VR vs 344 bytes on AE.
- **Multi-runtime NG caveat:** in one DLL targeting SE+AE+VR, members whose offset varies by runtime are moved behind
  accessors, so `sizeof(RE::Actor)` is smaller than the real engine object (e.g. `192` bytes in one test build). Use
  it to fingerprint the headers the DLL was compiled with, not as the engine's true struct size.
- Idea credited to `LayoutValidator` in `ByteBard97/skyrim-re-toolkit` (MIT).

## Not yet verified in-game

- Only the `10500` gate (`RegisterToolExtension`) was exercised on Skyrim VR against DevBench 1.35.0; gates `12000`,
  `13400`, and `14200` are read from DevBench v1.43.0 `include/DevBenchAPI.h` and not yet exercised in game here.
