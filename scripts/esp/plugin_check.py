"""Read-only active load-order preflight using TES4 headers (no houseCARL or xEdit needed).

Adapted from skyrim-ai-assistant-toolkit (c) 2026 WingedGuardian, MIT License.
Checks active plugins from plugins.txt (MO2 profile when SKYRIM_MO2_DIR is set, else explicit flags or
LOCALAPPDATA/<game folder>/plugins.txt):
  missing                 active plugin not found on disk (MO2 overwrite, enabled mods, or Data)
  unreadable              plugin whose TES4 header cannot be parsed
  master-missing          required master not found on disk
  master-inactive         required master present on disk but not active
  master-order            master loads after the plugin that requires it (engine master-first order)
  over-limit              more than 254 full plugins or 4096 light plugins (255 full on VR without ESL)
  light-unsupported       light plugin on Skyrim VR without SKSE/Plugins/skyrimvresl.dll
  header-unsupported      active TES4 header 1.71 on SE < 1.6.1126 without BackportedESLSupport.dll,
                          or on VR without skyrimvresl.dll
  header-runtime-unknown  active TES4 header 1.71 when runtime support cannot be established

Usage:
  python plugin_check.py [--plugins-txt PATH] [--data DIR] [--game-dir DIR]
                         [--profile NAME] [--no-mo2] [--json]
  python plugin_check.py -h | --help

Exit: 0 clean - 1 findings reported - 2 could not check (never treated as clean) or usage error.
"""
from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import struct
import sys

HERE = Path(__file__).resolve().parent
SCRIPTS = HERE.parent
if str(HERE) not in sys.path:
    sys.path.insert(0, str(HERE))
if str(SCRIPTS / "logs") not in sys.path:
    sys.path.insert(0, str(SCRIPTS / "logs"))

import _mo2    # noqa: E402
import _paths  # noqa: E402

BASE = ("Skyrim.esm", "Update.esm", "Dawnguard.esm", "HearthFires.esm", "Dragonborn.esm")
FULL_SLOTS = 254
LIGHT_SLOTS = 4096
VR_ESL_SUPPORT = "SKSE/Plugins/skyrimvresl.dll"
SE_ESL_BACKPORT = "SKSE/Plugins/BackportedESLSupport.dll"


class HeaderError(ValueError):
    """Unreadable or malformed plugin list or TES4 header."""


def plain_plugin(name):
    cleaned = name.strip()
    if not cleaned or "/" in cleaned or "\\" in cleaned or ".." in cleaned or ":" in cleaned or "\x00" in cleaned:
        raise HeaderError("invalid plugin name: %r" % name)
    return cleaned


def plugin_header(path, include_version=True):
    """Read flags, masters, master/light booleans, and optional HEDR float version from a TES4 header."""
    with Path(path).open("rb") as stream:
        raw = stream.read(24)
        if len(raw) != 24 or raw[:4] != b"TES4":
            raise HeaderError("not a readable TES4 plugin: %s" % path)
        size, flags = struct.unpack_from("<II", raw, 4)
        if size > 16 * 1024 * 1024:
            raise HeaderError("unreasonable TES4 header size: %s" % path)
        body = stream.read(size)
    if len(body) != size:
        raise HeaderError("truncated TES4 header: %s" % path)
    masters, pos, extended, version = [], 0, None, None
    while pos < len(body):
        if pos + 6 > len(body):
            raise HeaderError("truncated TES4 subrecord: %s" % path)
        sig = body[pos:pos + 4]
        length = struct.unpack_from("<H", body, pos + 4)[0]
        pos += 6
        if sig == b"XXXX":
            if length != 4 or pos + 4 > len(body) or extended is not None:
                raise HeaderError("malformed extended TES4 subrecord: %s" % path)
            extended = struct.unpack_from("<I", body, pos)[0]
            pos += 4
            continue
        if extended is not None:
            length, extended = extended, None
        if pos + length > len(body):
            raise HeaderError("truncated TES4 subrecord payload: %s" % path)
        if sig == b"MAST":
            masters.append(plain_plugin(body[pos:pos + length].rstrip(b"\0").decode("cp1252", errors="replace")))
        elif include_version and sig == b"HEDR" and length >= 4:
            version = round(struct.unpack_from("<f", body, pos)[0], 2)
        pos += length
    if extended is not None:
        raise HeaderError("dangling extended TES4 subrecord: %s" % path)
    header = {
        "flags": flags,
        "masters": masters,
        "master": bool(flags & 1) or Path(path).suffix.lower() in (".esm", ".esl"),
        "light": bool(flags & 0x200) or Path(path).suffix.lower() == ".esl",
    }
    if include_version:
        header["version"] = version
    return header


def parse_plugins(raw, encoding="cp1252"):
    """Parse plugins.txt bytes into [(name, active)] preserving order."""
    text = raw.decode("utf-8-sig" if raw.startswith(b"\xef\xbb\xbf") else encoding, errors="replace")
    rows, seen = [], set()
    for line in text.splitlines():
        line = line.strip()
        if not line or line.startswith("#"):
            continue
        active = line.startswith("*")
        name = line[1:] if active else line
        if name.lower().endswith(".ghost"):
            name = name[:-6]
        name = plain_plugin(name)
        key = name.casefold()
        if key in seen:
            raise HeaderError("duplicate plugin in plugins.txt: %s" % name)
        seen.add(key)
        rows.append((name, active))
    return rows


def is_vr(game, data):
    return (game is not None and (game / "SkyrimVR.exe").is_file()) or (data / "SkyrimVR.esm").is_file()


def locate(name, data, folders):
    rel = name.replace("/", os.sep)
    for folder in folders:
        hit = Path(folder) / rel
        if hit.is_file():
            return hit
    hit = Path(data) / rel
    return hit if hit.is_file() else None


def implicit_masters(game, data, folders):
    names = list(BASE)
    if locate("SkyrimVR.esm", data, folders) is not None:
        names.append("SkyrimVR.esm")
    if game is not None:
        ccc = Path(game) / "Skyrim.ccc"
        if ccc.is_file():
            seen = {n.casefold() for n in names}
            for line in ccc.read_text(encoding="utf-8", errors="replace").splitlines():
                raw = line.strip()
                if not raw:
                    continue
                name = plain_plugin(raw)
                if locate(name, data, folders) is not None and name.casefold() not in seen:
                    names.append(name)
                    seen.add(name.casefold())
    return names


def header_compatibility(headers, data, game, folders):
    plugins = [name for name, h in headers.items() if h.get("version") == 1.71]
    if not plugins:
        return None
    vr = game is not None and (Path(game) / "SkyrimVR.exe").is_file()
    se = game is not None and (Path(game) / "SkyrimSE.exe").is_file()
    support = None
    if vr != se:
        if vr:
            support = VR_ESL_SUPPORT
        else:
            version = _paths.exe_version(Path(game) / "SkyrimSE.exe")
            if version is not None and version >= (1, 6, 1130):
                return None
            if version is not None and version < (1, 6, 1126):
                support = SE_ESL_BACKPORT
    if support and locate(support, data, folders) is not None:
        return None
    kind = "header-unsupported" if support else "header-runtime-unknown"
    detail = (
        "expected support DLL is missing: %s" % support
        if support else "could not establish runtime support for TES4 header 1.71"
    )
    return {
        "kind": kind,
        "plugin": "(load order)",
        "plugins": plugins,
        "detail": "%d active plugin(s) with TES4 header 1.71; %s: %s" % (len(plugins), detail, ", ".join(plugins)),
    }


def check(plugins_txt, data, game, folders):
    encoding = "mbcs" if os.name == "nt" else "cp1252"
    rows = parse_plugins(Path(plugins_txt).read_bytes(), encoding=encoding)
    listed_active = [name for name, active in rows if active]
    listed_active_keys = {name.casefold() for name in listed_active}
    order, seen = [], set()
    for name in implicit_masters(game, data, folders) + listed_active:
        key = name.casefold()
        if key not in seen:
            order.append(name)
            seen.add(key)

    findings, headers, on_disk, kept_order = [], {}, [], []
    for name in order:
        path = locate(name, data, folders)
        if path is not None:
            on_disk.append(name)
            kept_order.append(name)
        else:
            if name in BASE[2:] and name.casefold() not in listed_active_keys:
                continue
            kept_order.append(name)
            findings.append({"kind": "missing", "plugin": name})
            continue
        try:
            headers[name] = plugin_header(path, include_version=True)
        except (OSError, HeaderError) as exc:
            findings.append({"kind": "unreadable", "plugin": name, "detail": str(exc)})

    order = kept_order

    def is_master(name):
        h = headers.get(name)
        return h["master"] if h is not None else name.lower().endswith((".esm", ".esl"))

    order = [n for n in order if is_master(n)] + [n for n in order if not is_master(n)]
    position = {n.casefold(): i for i, n in enumerate(order)}
    for i, name in enumerate(order):
        h = headers.get(name)
        if h is None:
            continue
        for master in h["masters"]:
            j = position.get(master.casefold())
            if j is None:
                kind = "master-inactive" if locate(master, data, folders) is not None else "master-missing"
                findings.append({"kind": kind, "plugin": name, "master": master})
            elif j > i:
                findings.append({"kind": "master-order", "plugin": name, "master": master})

    def is_light(name):
        h = headers.get(name)
        return h["light"] if h is not None else name.lower().endswith(".esl")

    light = [n for n in on_disk if is_light(n)]
    vr_without_esl = is_vr(game, data) and locate(VR_ESL_SUPPORT, data, folders) is None
    full = len(on_disk) if vr_without_esl else len(on_disk) - len(light)
    full_slots = FULL_SLOTS + 1 if vr_without_esl else FULL_SLOTS
    if full > full_slots:
        findings.append({
            "kind": "over-limit",
            "plugin": "(load order)",
            "detail": "%d full (ESM/ESP) plugins active; the engine has %d slots" % (full, full_slots),
        })
    if len(light) > LIGHT_SLOTS:
        findings.append({
            "kind": "over-limit",
            "plugin": "(load order)",
            "detail": "%d light plugins active; the engine has %d slots" % (len(light), LIGHT_SLOTS),
        })
    if light and vr_without_esl:
        for name in light:
            findings.append({
                "kind": "light-unsupported",
                "plugin": name,
                "detail": "Skyrim VR has no native ESL support and %s is not installed" % VR_ESL_SUPPORT,
            })

    compat = header_compatibility(headers, data, game, folders)
    if compat:
        findings.append(compat)

    return {
        "plugins_txt": str(plugins_txt),
        "data": str(data),
        "game_dir": str(game) if game is not None else "",
        "active": len(order),
        "full": full,
        "light": len(light),
        "findings": findings,
    }


def _default_plugins_txt():
    local = os.environ.get("LOCALAPPDATA")
    if not local:
        return None
    for name in _paths.runtime_folders():
        cand = Path(local) / name / "plugins.txt"
        if cand.is_file():
            return cand
    return None


def main(argv=None):
    try:
        sys.stdout.reconfigure(encoding="utf-8")
    except (AttributeError, ValueError):
        pass
    args_list = list(sys.argv[1:] if argv is None else argv)
    if args_list and args_list[0] in ("-h", "--help"):
        print(__doc__.strip())
        return 0
    ap = argparse.ArgumentParser(description="Read-only active load-order preflight using TES4 headers.",
                                 add_help=False)
    ap.add_argument("--plugins-txt")
    ap.add_argument("--data")
    ap.add_argument("--game-dir")
    ap.add_argument("--profile")
    ap.add_argument("--no-mo2", action="store_true")
    ap.add_argument("--json", action="store_true")
    try:
        args = ap.parse_args(args_list)
    except SystemExit as exc:
        print(__doc__.strip(), file=sys.stderr)
        return exc.code if isinstance(exc.code, int) else 2

    try:
        mo2 = "" if args.no_mo2 else _mo2.mo2_dir()
        folders = []
        if mo2:
            folders = _mo2.mo2_search_roots(mo2, args.profile)
        game_str = args.game_dir or _mo2.game_dir(mo2)
        game = Path(game_str) if game_str else None
        if args.data:
            data = Path(args.data)
        elif game is not None:
            data = game / "Data"
        else:
            raise ValueError("game Data folder not found; set SKYRIM_GAME_DIR / SKYRIM_MO2_DIR or pass --data")
        if args.plugins_txt:
            plugins_txt = Path(args.plugins_txt)
        elif mo2:
            prof_path, _prof = _mo2.profile_dir(mo2, args.profile)
            plugins_txt = Path(prof_path) / "plugins.txt" if prof_path else None
        else:
            plugins_txt = _default_plugins_txt()
        if plugins_txt is None or not plugins_txt.is_file():
            raise ValueError("plugins.txt not found: %s" % plugins_txt)
        if not data.is_dir():
            raise ValueError("Data folder not found: %s" % data)
        report = check(plugins_txt, data, game, folders)
    except (OSError, ValueError, HeaderError) as exc:
        print("COULD NOT CHECK: %s -- this is not a clean result." % exc, file=sys.stderr)
        return 2

    if args.json:
        print(json.dumps(report, indent=2, ensure_ascii=False))
    else:
        print("%d active plugins (%d full, %d light) from %s; %d finding(s)"
              % (report["active"], report["full"], report["light"], report["plugins_txt"], len(report["findings"])))
        for f in report["findings"]:
            master = (" <- needs %s" % f["master"]) if "master" in f else ""
            detail = (": %s" % f["detail"]) if "detail" in f else ""
            print("  %-22s %s%s%s" % (f["kind"], f["plugin"], master, detail))
    return 1 if report["findings"] else 0


if __name__ == "__main__":
    sys.exit(main())
