"""Survey an SKSE co-save (.skse / .skseco) structurally and print JSON: header, plugin blocks, chunk inventory.

Adapted from skyrim-ai-assistant-toolkit (c) 2026 WingedGuardian, MIT License.
READ-ONLY: never writes a co-save. Walks the SKSE serialization v1 layout:
  20-byte file header   : magic ("SKSE"), formatVersion (1), skseVersion, runtimeVersion, declaredPluginCount
  per-plugin block      : uid (u32), declaredChunkCount (u32), length (u32), followed by length payload bytes
  chunks inside plugin  : opcode (u32), version (u32), length (u32), followed by length payload bytes

Reports structural diagnostics explicitly (truncated headers/payloads, chunks outside plugin bounds, unaccounted
bytes, plugin count mismatch, trailing file bytes, file changed during read). Incomplete structure returns exit 1
with partial JSON even when byte coverage is high.

python cosave_info.py COSAVE.skse              header, plugin blocks summary + inventory (count/bytes per opcode)
python cosave_info.py COSAVE.skse --chunks     also list every chunk inside each plugin block
python cosave_info.py COSAVE.skse --top 5      inventory: only the five largest opcodes

The inventory says WHICH mods stashed co-save data and HOW MUCH: REGS/PLGN/REGE are SKSE's own
registrations, JSTR is JContainers, STRV/STFV/STRL are PapyrusUtil StorageUtil, P3PE is po3's extender;
any other opcode is mod-specific and is reported raw, by size, for the load order's owner to identify.

Exit: 0 parsed and structurally complete - 1 parsed, but incomplete/damaged (inspect diagnostics) -
      2 not a co-save, unreadable, or usage.
"""
import json
import os
import struct
import sys

FILE_HEADER = struct.Struct("<4sIIII")
PLUGIN_HEADER = CHUNK_HEADER = struct.Struct("<III")
FORMAT_VERSION = 1

LEGEND = {
    "PLGN": "plugin list (load order at save time)",
    "MODS": "full mod list (likely)",
    "LMOD": "light plugin (ESL) list",
    "REGS": "SKSE script event registration",
    "REGE": "registration list end",
    "MENR": "menu-open event registrations",
    "KEYR": "key event registrations",
    "CTLR": "control event registrations",
    "JSTR": "JContainers serialized state (likely)",
    "STRV": "PapyrusUtil StorageUtil string vars (likely)",
    "STFV": "PapyrusUtil StorageUtil form vars (likely)",
    "STRL": "PapyrusUtil StorageUtil data (likely)",
    "P3PE": "PO3 Papyrus Extender state (likely)",
}


class CosaveError(ValueError):
    """The input is not a co-save this tool can walk; the message says what it found instead."""


def opcode_name(value):
    fourcc = value.to_bytes(4, "big")
    if all(0x20 <= char <= 0x7E for char in fourcc):
        return fourcc.decode("ascii")
    return "0x%08x" % value


def read_plugin(stream, number, file_size, diagnostics, with_chunks):
    offset = stream.tell()
    raw = stream.read(PLUGIN_HEADER.size)
    if len(raw) != PLUGIN_HEADER.size:
        diagnostics.append({"code": "truncated-plugin-header", "offset": offset, "plugin": number})
        return None, 0, []

    uid, declared_chunks, length = PLUGIN_HEADER.unpack(raw)
    end = stream.tell() + length
    covered = PLUGIN_HEADER.size
    chunks = []
    plugin = {
        "uid": "0x%08x" % uid,
        "uidTag": opcode_name(uid),
        "offset": offset,
        "declaredChunkCount": declared_chunks,
        "length": length,
    }
    available_end = min(end, file_size)
    if end > file_size:
        diagnostics.append({"code": "truncated-plugin-payload", "offset": offset, "plugin": number})
    for _ in range(declared_chunks):
        chunk_offset = stream.tell()
        if chunk_offset + CHUNK_HEADER.size > available_end:
            diagnostics.append({
                "code": "truncated-chunk-header",
                "offset": chunk_offset,
                "plugin": number,
            })
            break
        raw = stream.read(CHUNK_HEADER.size)
        if len(raw) != CHUNK_HEADER.size:
            diagnostics.append({
                "code": "truncated-chunk-header",
                "offset": chunk_offset,
                "plugin": number,
            })
            break
        opcode, version, chunk_length = CHUNK_HEADER.unpack(raw)
        chunk_end = stream.tell() + chunk_length
        if chunk_end > available_end:
            diagnostics.append({
                "code": "chunk-outside-plugin",
                "offset": chunk_offset,
                "plugin": number,
            })
            break
        chunks.append({
            "opcode": opcode_name(opcode),
            "version": version,
            "length": chunk_length,
            "offset": chunk_offset,
        })
        covered += CHUNK_HEADER.size + chunk_length
        stream.seek(chunk_end)
    else:
        if stream.tell() < available_end:
            diagnostics.append({
                "code": "unaccounted-plugin-bytes",
                "offset": stream.tell(),
                "plugin": number,
                "length": available_end - stream.tell(),
            })

    stream.seek(available_end)
    plugin["chunkCount"] = len(chunks)
    plugin["payloadBytes"] = covered - PLUGIN_HEADER.size - len(chunks) * CHUNK_HEADER.size
    if with_chunks:
        plugin["chunks"] = chunks
    return plugin, covered, chunks


def survey(path, with_chunks=False, top=0):
    """Read the co-save and return the report as a dict; raises CosaveError on anything unusable."""
    try:
        stream = open(path, "rb")
    except OSError as exc:
        raise CosaveError("cannot read %s: %s" % (path, exc))
    with stream:
        before = os.fstat(stream.fileno())
        size = before.st_size
        raw = stream.read(FILE_HEADER.size)
        if size < 4 or raw[:4] != b"SKSE":
            raise CosaveError("not an SKSE co-save: magic is %r, not b'SKSE'" % (raw[:4],))
        if len(raw) != FILE_HEADER.size:
            raise CosaveError("%s is %d byte(s), too short for a co-save header" % (path, size))
        _, format_version, skse_version, runtime_version, declared_plugins = FILE_HEADER.unpack(raw)
        if format_version != FORMAT_VERSION:
            raise CosaveError("unsupported SKSE serialization format: %d" % format_version)

        diagnostics = []
        plugins = []
        all_chunks = []
        covered = FILE_HEADER.size
        for number in range(declared_plugins):
            plugin, plugin_covered, chunks = read_plugin(stream, number, size, diagnostics, with_chunks)
            if plugin is None:
                break
            plugins.append(plugin)
            all_chunks.extend(chunks)
            covered += plugin_covered
        if len(plugins) != declared_plugins:
            diagnostics.append({
                "code": "plugin-count-mismatch",
                "expected": declared_plugins,
                "read": len(plugins),
            })
        if stream.tell() < size:
            diagnostics.append({
                "code": "trailing-file-bytes",
                "offset": stream.tell(),
                "length": size - stream.tell(),
            })
        after = os.fstat(stream.fileno())
        if (after.st_size, after.st_mtime_ns) != (size, before.st_mtime_ns):
            diagnostics.append({"code": "file-changed-during-read"})

    totals = {}
    for chunk in all_chunks:
        op = chunk["opcode"]
        entry = totals.setdefault(op, {
            "opcode": op,
            "count": 0,
            "bytes": 0,
            "meaning": LEGEND.get(op, ""),
        })
        entry["count"] += 1
        entry["bytes"] += chunk["length"]
    inventory = sorted(totals.values(), key=lambda item: -item["bytes"])
    if top > 0:
        inventory = inventory[:top]
    return {
        "ok": True,
        "op": "cosave-info",
        "path": path,
        "size": size,
        "magic": "SKSE",
        "formatVersion": format_version,
        "skseVersion": "0x%08x" % skse_version,
        "runtimeVersion": "0x%08x" % runtime_version,
        "declaredPluginCount": declared_plugins,
        "pluginCount": len(plugins),
        "plugins": plugins,
        "chunkCount": len(all_chunks),
        "distinctOpcodes": len(totals),
        "bytesCovered": covered,
        "coveragePct": round(100.0 * covered / size, 1) if size else 0.0,
        "inventory": inventory,
        "complete": not diagnostics,
        "diagnostics": diagnostics,
        "note": "Structural survey only. Payload contents and plugin identity depend on the writer.",
    }


def usage_error(message):
    print("cosave_info: %s" % message, file=sys.stderr)
    print(__doc__.strip(), file=sys.stderr)
    return 2


def main(argv):
    try:
        sys.stdout.reconfigure(encoding="utf-8")
    except (AttributeError, ValueError):
        pass
    if not argv or argv[0] in ("-h", "--help"):
        print(__doc__.strip())
        return 0 if argv else 2
    path, with_chunks, top = None, False, 0
    i = 0
    while i < len(argv):
        arg = argv[i]
        if arg == "--chunks":
            with_chunks = True
            i += 1
            continue
        if arg == "--top":
            if i + 1 >= len(argv):
                return usage_error("--top needs a number")
            try:
                top = int(argv[i + 1])
            except ValueError:
                return usage_error("--top needs a number, not %r" % argv[i + 1])
            if top < 0:
                return usage_error("--top cannot be negative")
            i += 2
            continue
        if arg.startswith("-"):
            return usage_error("unknown flag %r" % arg)
        if path is not None:
            return usage_error("takes one co-save; %r is extra" % arg)
        path = arg
        i += 1
    if path is None:
        return usage_error("name one co-save file")
    try:
        report = survey(path, with_chunks, top)
    except (CosaveError, struct.error, OSError) as exc:
        print(json.dumps({"ok": False, "error": str(exc)}, ensure_ascii=False))
        return 2
    print(json.dumps(report, indent=2, ensure_ascii=False))
    if not report["complete"]:
        print(json.dumps({"warning": "incomplete co-save structure; inspect diagnostics"}), file=sys.stderr)
        return 1
    if report["declaredPluginCount"] > 0 and report["chunkCount"] == 0:
        print(json.dumps({"warning": "no chunks parsed inside declared plugin blocks"}), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
