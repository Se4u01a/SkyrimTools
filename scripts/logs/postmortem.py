"""One-command read-only summary of the last Skyrim session from the logs it left.

Adapted from skyrim-ai-assistant-toolkit (c) 2026 WingedGuardian, MIT License.
Reuses crash_triage.py, papyrus_triage.py and skse_load_status.py in this folder:
  session  newest Papyrus.*.log: when it opened and its last entry
  crash    newest dump in SKSE/ or SKSE/Crashlogs/, whether it is from THIS session, signature and ruling
  papyrus  errors and warnings from that log, most frequent shapes first
  skse     every SKSE plugin that did NOT load cleanly, plus loader summary

Usage:
  python postmortem.py [--top N] [--known FILE] [--json]
  python postmortem.py -h | --help

Environment overrides (via _paths.py): SKYRIM_DOCUMENTS_DIR, PAPYRUS_LOG_DIR, SKSE_CRASH_DIR, SKSE_LOG_DIR.
Exit: 0 report printed - 2 no Papyrus session log found or usage error.
"""
from __future__ import annotations

import argparse
from datetime import datetime
import json
from pathlib import Path
import re
import sys

HERE = Path(__file__).resolve().parent
if str(HERE) not in sys.path:
    sys.path.insert(0, str(HERE))

import _paths            # noqa: E402
import crash_triage      # noqa: E402
import papyrus_triage    # noqa: E402
import skse_load_status  # noqa: E402

STAMP = re.compile(r"^\[(\d{2}/\d{2}/\d{4} - \d{2}:\d{2}:\d{2}[AP]M)\]")


def stamp(line):
    m = STAMP.match(line)
    if not m:
        return None
    try:
        return datetime.strptime(m.group(1), "%m/%d/%Y - %I:%M:%S%p")
    except ValueError:
        return None


def newest(paths):
    items = [p for p in paths if p.is_file()]
    return max(items, key=lambda p: p.stat().st_mtime) if items else None


def report(papyrus_dir, skse_dir, top=5, known_path=None):
    log = newest(papyrus_dir.glob("Papyrus.*.log")) if papyrus_dir.is_dir() else None
    if log is None:
        raise FileNotFoundError("no Papyrus.*.log in %s" % papyrus_dir)
    lines = log.read_text(encoding="utf-8", errors="replace").splitlines()
    stamps = [s for s in map(stamp, lines) if s]
    opened, last = (stamps[0], stamps[-1]) if stamps else (None, None)
    out = {
        "session": {
            "papyrus_log": str(log),
            "opened": opened and opened.isoformat(" "),
            "last_entry": last and last.isoformat(" "),
        }
    }

    rulings = {}
    if known_path:
        rulings, bad = crash_triage.load_known(Path(known_path))
        if bad:
            out["known_warnings"] = bad

    dump = None
    if skse_dir.is_dir():
        primary, extra, _sub, _pop, _near = crash_triage.collect(skse_dir)
        dump = newest(primary + extra)
    crash = None
    if dump is not None:
        try:
            when = datetime.fromtimestamp(dump.stat().st_mtime)
            parsed = crash_triage.parse(dump)
            crash = {
                "file": str(dump),
                "written": when.isoformat(" ", "seconds"),
                "this_session": bool(opened and when >= opened),
            }
            if parsed is None:
                crash["signature"] = "no exception line (not a crash dump this tool can read)"
            else:
                status, note = crash_triage.known(rulings, parsed)
                crash.update(
                    signature="%s+%s" % (parsed["module"], parsed["offset"]),
                    type=parsed["type"],
                    game=parsed.get("game", ""),
                    known=status,
                    note=note,
                    complete=parsed["complete"],
                    top_frames=parsed["frames"][:5],
                )
        except OSError as exc:
            crash = {
                "file": str(dump),
                "written": None,
                "this_session": False,
                "signature": "unreadable crash dump (%s)" % exc,
            }
    out["crash"] = crash

    entries, _unparsed, _lines = papyrus_triage.parse(log)
    papyrus = {}
    for severity in ("error", "warning"):
        subset = [(msg, stack) for sev, msg, stack in entries if sev == severity]
        shapes, who, _total, _examples = papyrus_triage.bucket(subset)
        papyrus[severity] = {
            "count": len(subset),
            "top": [
                {
                    "shape": shape,
                    "count": count,
                    "benign": papyrus_triage.benign_reason(shape),
                    "from": who[shape].most_common(1)[0][0] if who[shape] else "",
                }
                for shape, count in shapes.most_common(top)
            ],
        }
    out["papyrus"] = papyrus

    skse_log, looked, _others, skse_folder = skse_load_status.find_log()
    if skse_log is None:
        out["skse"] = {"log": None, "note": looked, "loader": skse_load_status.loader_lines(skse_folder)}
    else:
        rows, _orphans, checked, _verdicts = skse_load_status.parse(
            skse_log.read_text(encoding="utf-8", errors="replace").splitlines()
        )
        out["skse"] = {
            "log": str(skse_log),
            "checked": checked,
            "not_loaded": [
                {"dll": r["dll"], "kind": r["kind"], "status": r["status"], "code": r["code"]}
                for r in rows if r["kind"] != "loaded"
            ],
            "loader": skse_load_status.loader_lines(skse_folder),
        }
    return out


def main(argv=None):
    try:
        sys.stdout.reconfigure(encoding="utf-8")
    except (AttributeError, ValueError):
        pass
    args_list = list(sys.argv[1:] if argv is None else argv)
    if args_list and args_list[0] in ("-h", "--help"):
        print(__doc__.strip())
        return 0
    ap = argparse.ArgumentParser(description="One-command read-only summary of the last Skyrim session.",
                                 add_help=False)
    ap.add_argument("--top", type=int, default=5)
    ap.add_argument("--known", help="optional known-crash rulings file passed to crash_triage.load_known")
    ap.add_argument("--json", action="store_true")
    try:
        args = ap.parse_args(args_list)
    except SystemExit as exc:
        print(__doc__.strip(), file=sys.stderr)
        return exc.code if isinstance(exc.code, int) else 2
    if args.top < 0:
        print("postmortem: --top cannot be negative", file=sys.stderr)
        return 2

    papyrus_dir, _ = _paths.resolve_dir("PAPYRUS_LOG_DIR", "Logs/Script")
    skse_dir, _ = _paths.resolve_dir("SKSE_CRASH_DIR", "SKSE")
    try:
        out = report(Path(papyrus_dir), Path(skse_dir), args.top, args.known)
    except (OSError, FileNotFoundError, ValueError) as exc:
        print("COULD NOT REPORT: %s" % exc, file=sys.stderr)
        return 2

    if args.json:
        print(json.dumps(out, indent=2, ensure_ascii=False, default=str))
        return 0

    s = out["session"]
    print("Session: %s  (opened %s, last entry %s)" % (s["papyrus_log"], s["opened"], s["last_entry"]))
    c = out["crash"]
    if c is None:
        print("Crash: no crash dump found")
    else:
        tag = "THIS SESSION" if c["this_session"] else "older dump"
        print("Crash: %s %s, %s" % (tag, c["written"], c["file"]))
        if "known" in c:
            print("  %s  %s  [%s] %s" % (c["signature"], c["type"], c["known"], c["note"]))
            for frame in c["top_frames"]:
                print("    %s" % frame)
        else:
            print("  %s" % c["signature"])
    for severity in ("error", "warning"):
        p = out["papyrus"][severity]
        print("Papyrus %ss: %d" % (severity, p["count"]))
        for row in p["top"]:
            origin = ("  (from %s)" % row["from"]) if row["from"] else ""
            benign = ("  [benign: %s]" % row["benign"]) if row["benign"] else ""
            print("  %5d  %s%s%s" % (row["count"], row["shape"][:110], origin, benign))
    k = out["skse"]
    if k.get("log") is None:
        print("SKSE: no log (%s)" % k["note"])
    else:
        print("SKSE: %d plugins checked, %d not loaded (%s)" % (k["checked"], len(k["not_loaded"]), k["log"]))
        for row in k["not_loaded"]:
            print("  %-40s %s: %s" % (row["dll"], row["kind"], row["status"]))
    for line in k.get("loader", []):
        print(line)
    return 0


if __name__ == "__main__":
    sys.exit(main())
