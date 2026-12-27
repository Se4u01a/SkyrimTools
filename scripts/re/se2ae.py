"""Cross-runtime Skyrim SE 1.5.97 <-> AE 1.6.x REL::ID and offset lookup using REL_ID_Offset_data.

python se2ae.py se-id 35565 35578              SE REL::ID -> SE 1.5.97 RVA, AE REL::ID, AE 1.6.318/1.6.1170 RVAs
python se2ae.py ae-id 36564                    AE REL::ID -> AE 1.6.318/1.6.1170 RVAs, SE REL::ID, SE 1.5.97 RVA
python se2ae.py off 1.6.1170 645EA0            RVA or VA (1.5.97 / 1.6.318 / 1.6.1170) -> nearest REL::ID + mapping
python se2ae.py diff 0x1405B2FF0               lookup address in SE2AE.txt diff table
Options: --data-dir <dir> (default: skyrim_paths.REL_ID_DATA_DIR), --json
"""
import bisect
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import skyrim_paths  # noqa: E402

IMAGE_BASE = 0x140000000
OFFSET_FILES = {
    "1.5.97": "offsets-1.5.97.0.txt",
    "1.6.318": "offsets-1-6-318-0.txt",
    "1.6.1170": "offsets-1-6-1170-0.txt",
}
ID_MAP_FILE = "SE2AE_ids.txt"
DIFF_FILE = "SE2AE.txt"
NAMES_TSV = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "data", "se_id_names.tsv")


def load_names():
    out = {}
    if os.path.isfile(NAMES_TSV):
        with open(NAMES_TSV, encoding="utf-8") as f:
            for line in f.read().splitlines()[1:]:
                parts = line.split("\t")
                if len(parts) >= 3:
                    try:
                        out[int(parts[0])] = "%s [%s]" % (parts[1], parts[2])
                    except ValueError:
                        continue
    return out


def require_file(data_dir, filename):
    path = os.path.join(data_dir, filename)
    if not os.path.isdir(data_dir):
        raise SystemExit(
            "REL_ID_Offset_data directory not found: %s (set SKYRIM_IDA_DB_DIR or pass --data-dir)" % data_dir
        )
    if not os.path.isfile(path):
        raise SystemExit("missing table %s in %s" % (filename, data_dir))
    return path


def load_offsets(data_dir, version):
    if version not in OFFSET_FILES:
        raise SystemExit("unknown runtime %r (expected one of: %s)" % (version, ", ".join(OFFSET_FILES)))
    path = require_file(data_dir, OFFSET_FILES[version])
    by_id = {}
    with open(path, encoding="utf-8", errors="replace") as f:
        for line in f:
            line = line.strip()
            if not line:
                continue
            parts = line.split("\t")
            if len(parts) < 2:
                parts = line.split()
            if len(parts) < 2:
                continue
            try:
                rid = int(parts[0], 10)
                rva = int(parts[1], 16)
            except ValueError:
                continue
            by_id[rid] = rva
    return by_id


def load_id_map(data_dir):
    path = require_file(data_dir, ID_MAP_FILE)
    se_to_ae = {}
    ae_to_se = {}
    with open(path, encoding="utf-8", errors="replace") as f:
        for line in f:
            line = line.strip()
            if not line:
                continue
            parts = line.split("\t")
            if len(parts) < 2:
                parts = line.split()
            if len(parts) < 2:
                continue
            try:
                se_id = int(parts[0], 10)
                ae_id = int(parts[1], 10)
            except ValueError:
                continue
            se_to_ae[se_id] = ae_id
            ae_to_se.setdefault(ae_id, []).append(se_id)
    return se_to_ae, ae_to_se


def parse_addr(text):
    cleaned = text.strip().lower().replace("skyrimse.exe+", "")
    if cleaned.startswith("0x"):
        cleaned = cleaned[2:]
    try:
        val = int(cleaned, 16)
    except ValueError:
        raise SystemExit("invalid hex address: %r" % text)
    if val >= IMAGE_BASE:
        return val - IMAGE_BASE, val
    return val, val + IMAGE_BASE


def parse_id(text):
    try:
        return int(text.strip(), 0)
    except ValueError:
        raise SystemExit("invalid REL::ID: %r" % text)


def fmt_addr(rva):
    if rva is None:
        return None
    return {"rva": "0x%X" % rva, "va": "0x%X" % (IMAGE_BASE + rva)}


def load_optional_offsets(data_dir, version):
    path = os.path.join(data_dir, OFFSET_FILES[version])
    if not os.path.isfile(path):
        return {}
    return load_offsets(data_dir, version)


def build_se_record(se_id, se_offs, ae318, ae1170, se_to_ae, names):
    ae_id = se_to_ae.get(se_id)
    return {
        "se_id": se_id,
        "name": names.get(se_id),
        "se_1_5_97": fmt_addr(se_offs.get(se_id)),
        "ae_id": ae_id,
        "ae_1_6_318": fmt_addr(ae318.get(ae_id)) if ae_id is not None else None,
        "ae_1_6_1170": fmt_addr(ae1170.get(ae_id)) if ae_id is not None else None,
    }


def build_ae_record(ae_id, se_offs, ae318, ae1170, ae_to_se, names):
    se_ids = ae_to_se.get(ae_id, [])
    return {
        "ae_id": ae_id,
        "ae_1_6_318": fmt_addr(ae318.get(ae_id)),
        "ae_1_6_1170": fmt_addr(ae1170.get(ae_id)),
        "se_matches": [
            {
                "se_id": sid,
                "name": names.get(sid),
                "se_1_5_97": fmt_addr(se_offs.get(sid)),
            }
            for sid in se_ids
        ],
    }


def print_addr(label, addr):
    if addr:
        return "%s=%s (%s)" % (label, addr["rva"], addr["va"])
    return "%s=-" % label


def print_se_record(rec):
    ae = rec["ae_id"] if rec["ae_id"] is not None else "-"
    parts = [
        "SE ID %d" % rec["se_id"],
        print_addr("1.5.97", rec["se_1_5_97"]),
        "AE ID %s" % ae,
        print_addr("1.6.318", rec["ae_1_6_318"]),
        print_addr("1.6.1170", rec["ae_1_6_1170"]),
    ]
    if rec["name"]:
        parts.append(rec["name"])
    print("  ".join(parts))


def print_ae_record(rec):
    parts = [
        "AE ID %d" % rec["ae_id"],
        print_addr("1.6.318", rec["ae_1_6_318"]),
        print_addr("1.6.1170", rec["ae_1_6_1170"]),
    ]
    if rec["se_matches"]:
        items = []
        for m in rec["se_matches"]:
            s = "SE ID %d" % m["se_id"]
            if m["se_1_5_97"]:
                s += " (%s)" % m["se_1_5_97"]["rva"]
            if m["name"]:
                s += " %s" % m["name"]
            items.append(s)
        parts.append("-> " + ", ".join(items))
    else:
        parts.append("-> SE ID -")
    print("  ".join(parts))


def lookup_diff(data_dir, queries):
    path = require_file(data_dir, DIFF_FILE)
    wanted = {}
    for q in queries:
        rva, va = parse_addr(q)
        wanted[va] = q
    hits = {va: [] for va in wanted}
    with open(path, encoding="utf-8", errors="replace") as f:
        for line in f:
            stripped = line.strip()
            if not stripped or stripped.startswith(("Source", "=")):
                continue
            unmatched = stripped.startswith("!")
            tokens = stripped[1:].split() if unmatched else stripped.split()
            if not tokens:
                continue
            try:
                src_va = int(tokens[0], 16)
            except ValueError:
                continue
            if unmatched:
                if src_va in hits:
                    hits[src_va].append({
                        "matched": False,
                        "source": "0x%X" % src_va,
                        "target": None,
                        "type": tokens[1] if len(tokens) > 1 else None,
                        "extra": " ".join(tokens[2:]) if len(tokens) > 2 else None,
                    })
                continue
            tgt_va = None
            if len(tokens) > 1:
                try:
                    tgt_va = int(tokens[1], 16)
                except ValueError:
                    tgt_va = None
            if src_va in hits or (tgt_va is not None and tgt_va in hits):
                entry = {
                    "matched": True,
                    "source": "0x%X" % src_va,
                    "target": "0x%X" % tgt_va if tgt_va is not None else None,
                    "offset": tokens[2] if len(tokens) > 2 else None,
                    "type": tokens[3] if len(tokens) > 3 else None,
                    "score": tokens[4] if len(tokens) > 4 else None,
                    "difference": tokens[5] if len(tokens) > 5 else None,
                    "complexity": tokens[6] if len(tokens) > 6 else None,
                    "debug": tokens[7] if len(tokens) > 7 else None,
                }
                if src_va in hits:
                    hits[src_va].append(entry)
                if tgt_va is not None and tgt_va in hits and tgt_va != src_va:
                    hits[tgt_va].append(entry)
    results = []
    for q in queries:
        _, va = parse_addr(q)
        results.append({"query": q, "va": "0x%X" % va, "matches": hits[va]})
    return results


def parse_args(argv):
    data_dir = skyrim_paths.REL_ID_DATA_DIR
    as_json = False
    rest = []
    i = 0
    while i < len(argv):
        a = argv[i]
        if a in ("-h", "--help"):
            print(__doc__.strip())
            sys.exit(0)
        if a == "--json":
            as_json = True
            i += 1
        elif a == "--data-dir":
            if i + 1 >= len(argv):
                raise SystemExit("--data-dir requires a path")
            data_dir = argv[i + 1]
            i += 2
        else:
            rest.append(a)
            i += 1
    return data_dir, as_json, rest


def main():
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    data_dir, as_json, args = parse_args(sys.argv[1:])
    if not args:
        print(__doc__.strip())
        sys.exit(2)
    cmd, rest = args[0], args[1:]
    if cmd == "se-id":
        if not rest:
            print(__doc__.strip())
            sys.exit(2)
        se_offs = load_optional_offsets(data_dir, "1.5.97")
        ae318 = load_optional_offsets(data_dir, "1.6.318")
        ae1170 = load_optional_offsets(data_dir, "1.6.1170")
        se_to_ae, _ = load_id_map(data_dir)
        names = load_names()
        out = [build_se_record(parse_id(x), se_offs, ae318, ae1170, se_to_ae, names) for x in rest]
        if as_json:
            print(json.dumps(out, indent=2))
        else:
            for rec in out:
                print_se_record(rec)
    elif cmd == "ae-id":
        if not rest:
            print(__doc__.strip())
            sys.exit(2)
        se_offs = load_optional_offsets(data_dir, "1.5.97")
        ae318 = load_optional_offsets(data_dir, "1.6.318")
        ae1170 = load_optional_offsets(data_dir, "1.6.1170")
        _, ae_to_se = load_id_map(data_dir)
        names = load_names()
        out = [build_ae_record(parse_id(x), se_offs, ae318, ae1170, ae_to_se, names) for x in rest]
        if as_json:
            print(json.dumps(out, indent=2))
        else:
            for rec in out:
                print_ae_record(rec)
    elif cmd == "off":
        if len(rest) < 2:
            print(__doc__.strip())
            sys.exit(2)
        version, addrs = rest[0], rest[1:]
        primary = load_offsets(data_dir, version)
        sorted_offs = sorted((rva, rid) for rid, rva in primary.items())
        rva_keys = [r for r, _ in sorted_offs]
        se_offs = primary if version == "1.5.97" else load_optional_offsets(data_dir, "1.5.97")
        ae318 = primary if version == "1.6.318" else load_optional_offsets(data_dir, "1.6.318")
        ae1170 = primary if version == "1.6.1170" else load_optional_offsets(data_dir, "1.6.1170")
        se_to_ae, ae_to_se = load_id_map(data_dir)
        names = load_names()
        out = []
        for a in addrs:
            rva, va = parse_addr(a)
            idx = bisect.bisect_right(rva_keys, rva) - 1
            if idx < 0:
                out.append({"version": version, "query": a, "rva": "0x%X" % rva, "va": "0x%X" % va, "found": False})
                continue
            base_rva, rid = sorted_offs[idx]
            delta = rva - base_rva
            entry = {
                "version": version,
                "query": a,
                "rva": "0x%X" % rva,
                "va": "0x%X" % va,
                "found": True,
                "matched_id": rid,
                "base_rva": "0x%X" % base_rva,
                "delta": "0x%X" % delta,
            }
            if version == "1.5.97":
                entry["mapping"] = build_se_record(rid, se_offs, ae318, ae1170, se_to_ae, names)
            else:
                entry["mapping"] = build_ae_record(rid, se_offs, ae318, ae1170, ae_to_se, names)
            out.append(entry)
        if as_json:
            print(json.dumps(out, indent=2))
        else:
            for e in out:
                if not e["found"]:
                    print("%s %s: below every ID" % (e["version"], e["rva"]))
                    continue
                print("%s %s (%s) = ID %d +%s (base %s)" % (
                    e["version"], e["rva"], e["va"], e["matched_id"], e["delta"], e["base_rva"],
                ))
                print("  ", end="")
                if version == "1.5.97":
                    print_se_record(e["mapping"])
                else:
                    print_ae_record(e["mapping"])
    elif cmd == "diff":
        if not rest:
            print(__doc__.strip())
            sys.exit(2)
        out = lookup_diff(data_dir, rest)
        if as_json:
            print(json.dumps(out, indent=2))
        else:
            for item in out:
                if not item["matches"]:
                    print("%s (%s): not found in %s" % (item["query"], item["va"], DIFF_FILE))
                    continue
                for m in item["matches"]:
                    if m["matched"]:
                        print("%s -> %s  type=%s  score=%s  diff=%s  complexity=%s  off=%s" % (
                            m["source"], m["target"], m["type"], m["score"],
                            m["difference"], m["complexity"], m["offset"],
                        ))
                    else:
                        print("! %s  type=%s  %s" % (m["source"], m["type"] or "-", m["extra"] or ""))
    else:
        print(__doc__.strip())
        sys.exit(2)


if __name__ == "__main__":
    main()
