"""Adds the keys of the dist ini missing from the deployed one. Every existing value and line stays as it is.

    python merge_ini.py <dist.ini> <deployed.ini>      (writes deployed.ini only when a key was added; keeps its BOM/EOL)
"""
import os
from pathlib import Path
import re
import sys
import tempfile


def is_comment(line):
    return line.lstrip().startswith((";", "#"))


def detect_encoding(raw):
    if raw.startswith(b"\xff\xfe"):
        return "utf-16-le", True
    if raw.startswith(b"\xfe\xff"):
        return "utf-16-be", True
    if raw.startswith(b"\xef\xbb\xbf"):
        return "utf-8-sig", False
    try:
        raw.decode("utf-8")
        return "utf-8", False
    except UnicodeDecodeError:
        return "cp1252", False


def parse(lines):
    section, keys = None, {}
    for line in lines:
        m = re.match(r"\s*\[(.+?)\]", line)
        if m:
            section = m.group(1).lower()
            keys.setdefault(section, set())
        elif section and not is_comment(line):
            k = line.split("=", 1)[0].strip().lower() if "=" in line else None
            if k:
                keys[section].add(k)
    return keys


def main(argv=None):
    args = list(sys.argv[1:] if argv is None else argv)
    help_flag = "-h" in args or "--help" in args
    if help_flag or len(args) < 2:
        print(__doc__.strip())
        return 0 if help_flag else 2

    dist_path, deployed_path = args[0], args[1]
    dep = Path(deployed_path)
    if dep.name.lower() == "modorganizer.ini":
        print("merge_ini: refusing to edit ModOrganizer.ini (MO2 rewrites it from memory on exit)", file=sys.stderr)
        return 2
    if dep.is_symlink():
        print("merge_ini: refusing to write through symlink %s" % deployed_path, file=sys.stderr)
        return 2
    try:
        raw = dep.read_bytes()
        dist_raw = Path(dist_path).read_bytes()
    except OSError as exc:
        print("merge_ini: %s" % exc, file=sys.stderr)
        return 2

    encoding, utf16_bom = detect_encoding(raw)
    newline_bytes = b"\r\x00\n\x00" if encoding == "utf-16-le" else (
        b"\x00\r\x00\n" if encoding == "utf-16-be" else b"\r\n"
    )
    newline = "\r\n" if newline_bytes in raw else "\n"
    deployed = raw.decode(encoding)[1 if utf16_bom else 0:].splitlines()
    dist_enc, dist_utf16_bom = detect_encoding(dist_raw)
    dist = dist_raw.decode(dist_enc)[1 if dist_utf16_bom else 0:].splitlines()
    have = parse(deployed)

    section, comments, added = None, [], []
    for line in dist:
        m = re.match(r"\s*\[(.+?)\]", line)
        if m:
            section, comments = m.group(1), []
            continue
        if is_comment(line):
            comments.append(line)
            continue
        if not section or "=" not in line:
            comments = []
            continue
        key = line.split("=", 1)[0].strip()
        low = section.lower()
        if key.lower() not in have.get(low, set()):
            block = comments + [line]
            if low not in have:
                deployed += ["", f"[{section}]"] + block
                have[low] = set()
            else:
                at = next(i for i, l in enumerate(deployed) if re.match(rf"\s*\[{re.escape(section)}\]", l, re.I))
                end = at + 1
                while end < len(deployed) and not deployed[end].lstrip().startswith("["):
                    end += 1
                while end > at + 1 and not deployed[end - 1].strip():
                    end -= 1
                deployed[end:end] = block
            have[low].add(key.lower())
            added.append(f"[{section}] {key}")
        comments = []

    if added:
        out_text = newline.join(deployed) + newline
        if encoding == "utf-16-le":
            payload = b"\xff\xfe" + out_text.encode("utf-16-le")
        elif encoding == "utf-16-be":
            payload = b"\xfe\xff" + out_text.encode("utf-16-be")
        else:
            payload = out_text.encode(encoding)
        fd, tmp_name = tempfile.mkstemp(prefix=".merge-ini-", dir=str(dep.resolve().parent))
        try:
            with os.fdopen(fd, "wb") as f:
                f.write(payload)
            os.replace(tmp_name, dep)
        except BaseException:
            if os.path.exists(tmp_name):
                os.unlink(tmp_name)
            raise
    print("added:", added or "nothing")
    return 0


if __name__ == "__main__":
    sys.exit(main())
