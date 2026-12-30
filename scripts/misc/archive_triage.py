"""Preview what a mod archive (.zip, .7z, .rar) would change before installing it.

Adapted from skyrim-ai-assistant-toolkit (c) 2026 WingedGuardian, MIT License.
Never extracts to disk: .zip archives are read directly via Python's stdlib zipfile module; .7z and .rar
archives use 7-Zip ($SEVENZIP, PATH 7z/7zz/7za, or ProgramFiles/7-Zip/7z.exe).

For each archive entry it works out the destination (Data/ or game root), groups FOMOD options by prefix,
compares CRC32 against the installed file (NEW / SAME / CHANGED / NO CRC), flags every destination outside
Data/, and scans DLL bytes in memory for SKSE exports and VR markers against the detected runtime.

Usage:
  python archive_triage.py <archive|dir>... [--data DIR] [--mo2] [--profile NAME]
                           [--game-dir DIR] [--all] [--json OUT.json]
  python archive_triage.py -h | --help

When SKYRIM_MO2_DIR is set and --data is omitted (or --mo2 is passed), each destination is compared against
the MO2 virtual winner (overwrite -> enabled mods in modlist.txt -> game Data).

Exit: 0 printed - 1 accounting mismatch - 2 bad usage, missing 7-Zip for .7z/.rar, or unreadable archive.
"""
from __future__ import annotations

import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import unicodedata
import zipfile
import zlib

MAX_DLL_BYTES = 64 * 1024 * 1024

HERE = Path(__file__).resolve().parent
SCRIPTS = HERE.parent
if str(SCRIPTS / "esp") not in sys.path:
    sys.path.insert(0, str(SCRIPTS / "esp"))
if str(SCRIPTS / "logs") not in sys.path:
    sys.path.insert(0, str(SCRIPTS / "logs"))

import _mo2    # noqa: E402
import _paths  # noqa: E402

ROOTS = {
    "skse", "scripts", "source", "meshes", "textures", "interface", "sound", "music", "seq", "strings",
    "mcm", "nemesis_engine", "pandora_engine", "video", "lodsettings", "grass", "shadersfx", "facegen",
    "dialogueviews", "calientetools", "netscriptframework", "platform", "skypatcher", "tools",
    "pbrnifpatcher", "pbrtexturesets", "pbrmaterialobjects", "lightplacer",
}
PLUGIN_EXT = (".esp", ".esm", ".esl")
ROOT_FILE_EXT = PLUGIN_EXT + (".bsa", ".ini")
GAME_FILE_EXT = (".exe", ".dll", ".asi")
GAME_ROOT_DIRS = {"enbseries", "reshade-shaders", "reshade-presets"}
GAME_ROOT_FOLDER = "root"
GAME_ROOT_FILES = {"enblocal.ini", "enbseries.ini", "reshade.ini", "reshadepreset.ini"}
CODE_EXT = PLUGIN_EXT + GAME_FILE_EXT + (".pex", ".ini", ".toml", ".json", ".bsa", ".ba2")
ARCHIVE_EXT = (".7z", ".zip", ".rar")
KINDS = ("NEW", "SAME", "CHANGED", "NO CRC")
VR_MARKERS = [
    b"CommonLibVR", b"SkyrimVR", b"version-1-4-15", b"1-4-15", b"1.4.15",
    b"VR Address Library", b"openvr", b"SKSEVR",
]
SKSE_EXPORTS = ("SKSEPlugin_Version", "SKSEPlugin_Query", "SKSEPlugin_Load")
OUTSIDE = "outside Data/ -- check this is intended"
HEX8 = re.compile(r"[0-9A-Fa-f]{8}")
SEVENZIP_NAMES = ("7z", "7zz", "7za")
NO_WINDOW = 0x08000000 if os.name == "nt" else 0
FLAT = ("SE", "AE", "SE/AE")


def clean(s):
    out = []
    for ch in str(s):
        if unicodedata.category(ch) in ("Cc", "Cf", "Zl", "Zp"):
            out.append("\\x%02x" % ord(ch) if ord(ch) < 0x100 else "\\u%04x" % ord(ch))
        else:
            out.append(ch)
    return "".join(out)


def find_7zip():
    override = os.environ.get("SEVENZIP")
    if override:
        if Path(override).is_file():
            return override, "SEVENZIP"
        return None, "SEVENZIP is set to %s, which is not a file" % override
    for name in SEVENZIP_NAMES:
        hit = shutil.which(name)
        if hit:
            return hit, "PATH (%s)" % name
    bases = [os.environ.get(v) for v in ("ProgramFiles", "ProgramW6432", "ProgramFiles(x86)")]
    for base in dict.fromkeys(b for b in bases if b):
        exe = Path(base) / "7-Zip" / "7z.exe"
        if exe.is_file():
            return str(exe), "Program Files"
    return None, "7-Zip not found: install 7-Zip, put 7z on PATH, or set SEVENZIP"


def is_dir_entry(entry):
    if entry.get("Folder") == "+":
        return True
    letters = [t for t in entry.get("Attributes", "").split() if not HEX8.fullmatch(t)]
    return any("D" in t for t in letters)


def run_7z(sevenz, args, timeout=600):
    extra = ["-sccUTF-8"] if os.name == "nt" else []
    return subprocess.run(
        [sevenz, *args[:1], *extra, *args[1:]],
        capture_output=True, stdin=subprocess.DEVNULL, timeout=timeout, creationflags=NO_WINDOW,
    )


def list_zip(arc):
    try:
        with zipfile.ZipFile(arc, "r") as zf:
            files = []
            for info in zf.infolist():
                if info.is_dir():
                    continue
                files.append({
                    "Path": info.filename,
                    "CRC": "%08X" % (info.CRC & 0xFFFFFFFF),
                    "Size": str(info.file_size),
                })
            return files, None
    except (OSError, zipfile.BadZipFile, RuntimeError) as exc:
        return None, "zip error: %s" % exc


def list_7z(sevenz, arc):
    if not sevenz:
        return None, "7-Zip is required to inspect %s" % os.path.basename(arc)
    try:
        r = run_7z(sevenz, ["l", "-slt", "-ba", arc])
    except (OSError, subprocess.TimeoutExpired) as exc:
        return None, "7-Zip did not run: %s" % exc
    out = r.stdout.decode("utf-8", "replace")
    if r.returncode != 0:
        msg = (r.stderr.decode("utf-8", "replace") or out).strip()[:300]
        return None, msg or "7-Zip exit %d" % r.returncode
    files, cur = [], {}
    for ln in out.split("\n") + [""]:
        ln = ln[:-1] if ln.endswith("\r") else ln
        if not ln.strip():
            if cur.get("Path") and not is_dir_entry(cur):
                files.append(cur)
            cur = {}
            continue
        if " = " in ln:
            k, v = ln.split(" = ", 1)
            cur[k] = v
    return files, None


def read_member_bytes(sevenz, arc, inner):
    if arc.lower().endswith(".zip"):
        try:
            with zipfile.ZipFile(arc, "r") as zf:
                info = zf.getinfo(inner)
                if info.file_size > MAX_DLL_BYTES:
                    return b""
                with zf.open(info, "r") as stream:
                    data = stream.read(MAX_DLL_BYTES + 1)
                return b"" if len(data) > MAX_DLL_BYTES else data
        except (OSError, KeyError, zipfile.BadZipFile, RuntimeError):
            return b""
    if not sevenz or inner.startswith("@"):
        return b""
    try:
        r = run_7z(sevenz, ["e", "-so", "-spd", arc, "--", inner])
        if r.returncode != 0 or len(r.stdout) > MAX_DLL_BYTES:
            return b""
        return r.stdout
    except (OSError, subprocess.TimeoutExpired):
        return b""


def has_traversal(path):
    if not path or "\x00" in path:
        return True
    if path.startswith(("/", "\\")) or re.match(r"^[A-Za-z]:", path):
        return True
    segs = [s for s in re.split(r"[\\/]", path) if s]
    return any(s == ".." for s in segs)


def map_entry(path):
    segs = [s for s in re.split(r"[\\/]", path) if s]
    for i, s in enumerate(segs):
        sl = s.lower()
        if sl == GAME_ROOT_FOLDER and i + 1 < len(segs):
            return "/".join(segs[:i]), "/".join(segs[i + 1:]), "game"
        if sl in GAME_ROOT_DIRS and i + 1 < len(segs):
            return "/".join(segs[:i]), "/".join(segs[i:]), "game"
        if i == len(segs) - 1 and sl in GAME_ROOT_FILES:
            return "/".join(segs[:i]), s, "game"
        if sl == "data" and i + 1 < len(segs):
            return "/".join(segs[:i]), "/".join(segs[i + 1:]), "data"
        if sl in ROOTS and i + 1 < len(segs):
            nxt = segs[i + 1].lower()
            nested_root = (
                nxt in ROOTS and {sl, nxt} != {"scripts", "source"}
                and sl not in ("meshes", "textures", "sound")
            )
            plugin_inside = i + 2 == len(segs) and nxt.endswith(PLUGIN_EXT + (".bsa",))
            if not (nested_root or plugin_inside):
                return "/".join(segs[:i]), "/".join(segs[i:]), "data"
        if i == len(segs) - 1 and sl.endswith(ROOT_FILE_EXT):
            return "/".join(segs[:i]), s, "data"
        if i == len(segs) - 1 and sl.endswith(GAME_FILE_EXT):
            return "/".join(segs[:i]), s, "game"
    return None, None, None


def is_fomod_meta(path):
    return any(s.lower() == "fomod" for s in re.split(r"[\\/]", path)[:-1])


def destination(rel, base, data, game):
    root = (data if base == "data" else (game if game is not None else data.parent)).resolve()
    dest = Path(os.path.normpath(os.path.join(str(root), rel.replace("/", os.sep))))
    try:
        dest_res = dest.resolve()
        data_res = data.resolve()
        inside = dest_res.is_relative_to(data_res)
        in_root = dest_res.is_relative_to(root)
    except (OSError, ValueError):
        inside = False
        in_root = False
    return dest, inside, in_root


def locate_existing(rel, base, dest, inside, in_root, mo2_roots):
    if not in_root:
        return None
    if inside and mo2_roots and base == "data":
        rel_os = rel.replace("/", os.sep)
        for root in mo2_roots:
            root_res = Path(root).resolve()
            cand = (root_res / rel_os).resolve()
            if cand.is_relative_to(root_res) and cand.is_file():
                return cand
    return dest if dest.is_file() else None


def crc_of(p):
    c = 0
    with open(p, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            c = zlib.crc32(chunk, c)
    return "%08X" % (c & 0xFFFFFFFF)


def dll_markers(sevenz, arc, inner):
    b = read_member_bytes(sevenz, arc, inner)
    if not b:
        return None, None, []
    exports = [e for e in SKSE_EXPORTS if e.encode() in b]
    markers = [m.decode() for m in VR_MARKERS if m in b]
    return len(b), markers, exports


def detect_runtime(game):
    if game is None or not game.is_dir():
        return "unknown"
    vr = (game / "SkyrimVR.exe").is_file()
    se = (game / "SkyrimSE.exe").is_file()
    if vr and se:
        return "ambiguous"
    if vr:
        return "VR"
    if se:
        v = _paths.exe_version(game / "SkyrimSE.exe")
        if v is None:
            return "SE/AE"
        return "AE" if v[:2] >= (1, 6) else "SE"
    return "unknown"


def dll_verdict(d, runtime):
    m = d["vr_markers"]
    if d["size"] is None:
        return "could not be read from the archive: no runtime check"
    if m and runtime in FLAT and "SKSEPlugin_Version" not in d["exports"]:
        v = "VR markers: %s -> WRONG RUNTIME? likely a VR-only build, not loadable on SE/AE" % ", ".join(m)
    elif m and runtime in FLAT:
        v = ("VR markers: %s -> UNPROVEN: a multi-runtime build carries these too; verify SE/AE support"
             % ", ".join(m))
    elif m:
        v = "VR markers: " + ", ".join(m)
    elif runtime in FLAT:
        v = "no VR markers"
    else:
        v = "no VR markers -> UNPROVEN, not proof of an SE-only build"
    if runtime == "unknown":
        v += " [the game runtime was not identified]"
    elif runtime == "ambiguous":
        v += " [runtime ambiguous: SkyrimVR.exe and SkyrimSE.exe are both in the game folder]"
    ex = d["exports"]
    if "SKSEPlugin_Load" in ex:
        if runtime in ("AE", "SE/AE", "unknown", "ambiguous") and "SKSEPlugin_Version" not in ex:
            v += "  !! no SKSEPlugin_Version -> will not load on AE 1.6+"
        if runtime == "SE" and "SKSEPlugin_Query" not in ex:
            v += "  !! no SKSEPlugin_Query -> will not load on SE 1.5.97"
    return v


def triage(sevenz, arc, data, game, runtime, mo2_roots):
    if arc.lower().endswith(".zip"):
        files, err = list_zip(arc)
    else:
        files, err = list_7z(sevenz, arc)
    out = {
        "archive": os.path.basename(arc),
        "path": str(arc),
        "error": err,
        "groups": {},
        "dlls": [],
        "unmapped": [],
        "listed": 0,
        "tally": {k: 0 for k in KINDS},
    }
    if files is None:
        return out
    out["listed"] = len(files)
    for f in files:
        if has_traversal(f["Path"]):
            out["unmapped"].append(f["Path"])
            out.setdefault("traversal", []).append(f["Path"])
            continue
        prefix, rel, base = map_entry(f["Path"])
        if rel is None or has_traversal(rel):
            out["unmapped"].append(f["Path"])
            if rel is not None and has_traversal(rel):
                out.setdefault("traversal", []).append(f["Path"])
            continue
        dest, inside, in_root = destination(rel, base, data, game)
        if not in_root:
            out["unmapped"].append(f["Path"])
            out.setdefault("traversal", []).append(f["Path"])
            continue
        existing = locate_existing(rel, base, dest, inside, in_root, mo2_roots)
        if existing is None:
            kind = "NEW"
        else:
            crc = f.get("CRC", "").strip().upper()
            kind = "NO CRC" if not HEX8.fullmatch(crc) else ("SAME" if crc == crc_of(existing) else "CHANGED")
        out["tally"][kind] += 1
        g = out["groups"].setdefault(prefix or "(root)", {k: [] for k in KINDS})
        shown = ("Data/" + os.path.relpath(dest, data).replace(os.sep, "/")) if inside else str(dest)
        g[kind].append({
            "entry": f["Path"],
            "dest": str(existing if existing is not None else dest),
            "inside": inside,
            "shown": shown,
        })
        if rel.lower().endswith(".dll"):
            size, markers, exports = dll_markers(sevenz, arc, f["Path"])
            out["dlls"].append({
                "entry": f["Path"],
                "group": prefix or "(root)",
                "size": size,
                "vr_markers": markers,
                "exports": exports,
            })
    return out


def show(t, runtime, show_all):
    print("=" * 78)
    print(clean(t["archive"]))
    if t["error"]:
        print("  ERROR listing archive: %s" % clean(t["error"]))
        return True
    outside = []
    for g, d in t["groups"].items():
        print("  [%s]  %s" % (clean(g), " | ".join("%s %d" % (k, len(d[k])) for k in KINDS)))
        for kind in ("CHANGED", "NEW", "NO CRC", "SAME"):
            items = d[kind]
            listed = [x for x in items if show_all or not x["inside"] or x["shown"].lower().endswith(CODE_EXT)]
            if kind == "SAME" and not show_all:
                listed = [x for x in listed if not x["inside"]]
            for x in listed:
                flag = ""
                low = x["shown"].lower()
                if not x["inside"]:
                    flag = "  !! " + OUTSIDE
                    outside.append(x)
                elif kind == "CHANGED" and low.endswith(PLUGIN_EXT):
                    flag = "  ! plugin: an update's change OR your own edit -> compare with the original archive"
                elif kind == "CHANGED" and low.endswith((".ini", ".toml", ".json")):
                    flag = "  ! config: would overwrite YOUR settings -> diff, keep yours"
                print("     %-7s %s%s" % (kind, clean(x["shown"]), flag))
            ids = {id(x) for x in listed}
            folders = {}
            for x in items:
                if id(x) not in ids:
                    folders.setdefault(x["shown"].rsplit("/", 1)[0] + "/", []).append(x)
            for folder, xs in sorted(folders.items()):
                print("     %-7s %d file(s) -> %s" % (kind, len(xs), clean(folder)))
    for d in t["dlls"]:
        ex = ",".join(d["exports"]) or "none found"
        print("  DLL %s [%s]  %s  (SKSE exports: %s)"
              % (clean(d["entry"]), clean(d["group"]), dll_verdict(d, runtime), ex))
    if t.get("traversal"):
        print("  !! TRAVERSAL: %d archive entry(ies) attempt path escape (skipped without stat/CRC):"
              % len(t["traversal"]))
        for u in t["traversal"]:
            print("     !! TRAVERSAL %s" % clean(u))
    if t["unmapped"]:
        installer = [u for u in t["unmapped"] if is_fomod_meta(u)]
        print("  not under a Data root: %d (%d of them the FOMOD installer's own files)"
              % (len(t["unmapped"]), len(installer)))
        for u in t["unmapped"]:
            if not is_fomod_meta(u):
                print("     ?       %s  !! not under a Data root: installed as packaged it lands %s"
                      % (clean(u), OUTSIDE))
            elif show_all:
                print("     -       %s" % clean(u))
    if outside:
        print("  !! %d destination(s) %s" % (len(outside), OUTSIDE))
    tally = t["tally"]
    rows = {k: sum(len(d[k]) for d in t["groups"].values()) for k in KINDS}
    total = sum(tally[k] for k in KINDS) + len(t["unmapped"])
    print("  accounting: %d listed = %s + %d not installed"
          % (t["listed"], " + ".join("%d %s" % (tally[k], k) for k in KINDS), len(t["unmapped"])))
    if total != t["listed"] or any(rows[k] != tally[k] for k in KINDS):
        print("  ACCOUNTING MISMATCH: %d classified for %d listed; rows %s vs counted %s"
              % (total, t["listed"], rows, tally))
        return False
    print("  accounting OK")
    return True


def main(argv=None):
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="backslashreplace")
    except (AttributeError, ValueError):
        pass
    args = list(sys.argv[1:] if argv is None else argv)
    if not args or args[0] in ("-h", "--help"):
        print(__doc__.strip())
        return 0 if args else 2

    jout, data_arg, game_arg, profile_arg = None, None, None, None
    show_all, use_mo2 = False, False
    pos = []
    i = 0
    while i < len(args):
        a = args[i]
        if a in ("--json", "--data", "--game-dir", "--profile"):
            if i + 1 >= len(args):
                print("usage: %s needs a value" % a, file=sys.stderr)
                return 2
            val = args[i + 1]
            if a == "--json":
                jout = val
            elif a == "--data":
                data_arg = val
            elif a == "--game-dir":
                game_arg = val
            else:
                profile_arg = val
            i += 2
        elif a == "--all":
            show_all = True
            i += 1
        elif a == "--mo2":
            use_mo2 = True
            i += 1
        elif a.startswith("-"):
            print("usage: unknown option %s" % a, file=sys.stderr)
            return 2
        else:
            pos.append(a)
            i += 1

    if not pos:
        print(__doc__.strip(), file=sys.stderr)
        return 2

    arcs = []
    for a in (x.strip() for x in pos if x.strip()):
        if os.path.isdir(a):
            try:
                arcs += sorted(os.path.join(a, f) for f in os.listdir(a) if f.lower().endswith(ARCHIVE_EXT))
            except OSError as exc:
                print("ERROR: cannot list %s: %s" % (a, exc), file=sys.stderr)
                return 2
        else:
            arcs.append(a)
    if not arcs:
        print("ERROR: no archives found", file=sys.stderr)
        return 2

    need_7z = any(not a.lower().endswith(".zip") for a in arcs)
    sevenz, how = find_7zip()
    if need_7z and not sevenz:
        print("ERROR: %s" % how, file=sys.stderr)
        return 2

    mo2 = _mo2.mo2_dir() if (use_mo2 or not data_arg) else ""
    mo2_roots = []
    if mo2 and (use_mo2 or not data_arg):
        try:
            mo2_roots = _mo2.mo2_search_roots(mo2, profile_arg)
        except FileNotFoundError as exc:
            print("ERROR: %s" % exc, file=sys.stderr)
            return 2

    game_str = game_arg or _mo2.game_dir(mo2)
    game = Path(game_str) if game_str else None
    if data_arg:
        data = Path(data_arg)
    elif game is not None:
        data = game / "Data"
    else:
        print("ERROR: no Data folder found; set SKYRIM_GAME_DIR / SKYRIM_MO2_DIR or pass --data DIR",
              file=sys.stderr)
        return 2
    if not data.is_dir():
        print("ERROR: Data folder does not exist: %s" % data, file=sys.stderr)
        return 2

    runtime = detect_runtime(game)
    if sevenz:
        print("7-Zip: %s (%s)" % (sevenz, how))
    print("game:  %s (runtime %s)" % (game if game else "(unset)", runtime))
    print("compared against: %s%s" % (data, (" (+ %d MO2 root(s))" % len(mo2_roots)) if mo2_roots else ""))

    results, ok, unreadable = [], True, 0
    for a in arcs:
        t = triage(sevenz, os.path.abspath(a), data, game, runtime, mo2_roots)
        results.append(t)
        ok = show(t, runtime, show_all) and ok
        unreadable += bool(t["error"])
    print("=" * 78)
    print("%d archive(s); %d could not be listed" % (len(arcs), unreadable))
    if jout:
        out_path = Path(jout).resolve()
        if out_path.is_symlink() or (Path(jout).exists() and Path(jout).is_symlink()):
            print("ERROR: refusing to write --json to symlink %s" % jout, file=sys.stderr)
            return 2
        data_res = data.resolve()
        if out_path == data_res or out_path.is_relative_to(data_res):
            print("ERROR: refusing to write --json inside Data folder: %s" % jout, file=sys.stderr)
            return 2
        if game is not None and (out_path == game.resolve() or out_path.is_relative_to(game.resolve())):
            print("ERROR: refusing to write --json inside game folder: %s" % jout, file=sys.stderr)
            return 2
        try:
            out_path.parent.mkdir(parents=True, exist_ok=True)
            fd, tmp_name = tempfile.mkstemp(prefix=".archive-triage-", dir=str(out_path.parent))
            try:
                with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as fh:
                    json.dump(results, fh, indent=2, ensure_ascii=False)
                os.replace(tmp_name, out_path)
            except BaseException:
                if os.path.exists(tmp_name):
                    os.unlink(tmp_name)
                raise
        except OSError as exc:
            print("ERROR: cannot write --json %s: %s" % (jout, exc), file=sys.stderr)
            return 2
    if not ok:
        return 1
    return 2 if unreadable else 0


if __name__ == "__main__":
    sys.exit(main())
