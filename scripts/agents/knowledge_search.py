"""Unified offline search across all 15 SkyrimTools skills, 4 index.jsonl corpora, and data/se_id_names.tsv.

Standard library only. Prints UTF-8. Returns compact ranked excerpts with exact repo-relative file and line ranges.

Usage:
  python knowledge_search.py search <query> [--domain DOMAIN] [--skill NAME] [--limit N] [--json]
  python knowledge_search.py symbol <name-or-id> [--domain DOMAIN] [--limit N] [--json]
  python knowledge_search.py skills [--json]
  python knowledge_search.py -h | --help

Domains: all, papyrus, mutagen, skse, re, engine, troubleshooting, spid, kid, skypatcher, oar, live,
         nexus, toolbox, practices.

Exit: 0 ok - 1 no matches - 2 usage error.
"""
from __future__ import annotations

import argparse
import json
from pathlib import Path
import re
import sys

REPO = Path(__file__).resolve().parents[2]
SKILLS_DIR = REPO / "skills"
ID_NAMES_TSV = REPO / "data" / "se_id_names.tsv"

SKILL_DOMAINS = {
    "papyrus-reference": "papyrus",
    "papyrus-compiler": "papyrus",
    "mutagen-reference": "mutagen",
    "skse-plugin-authoring": "skse",
    "skyrim-reverse-engineering": "re",
    "skyrim-engine-knowledge": "engine",
    "skyrim-troubleshooting": "troubleshooting",
    "spid-authoring": "spid",
    "kid-authoring": "kid",
    "skypatcher-authoring": "skypatcher",
    "open-animation-replacer": "oar",
    "skyrim-live-game": "live",
    "nexus-api-search": "nexus",
    "skyrim-local-toolbox": "toolbox",
    "skyrim-modding-practices": "practices",
}

EVIDENCE_RE = re.compile(r"\b(MEASURED|READ|INFERRED|UNSOURCED|ASSUMED)\b")
TOKEN_RE = re.compile(r"[^a-z0-9_:#.]+")


def _tokens(query):
    out, seen = [], set()
    for part in TOKEN_RE.split(query.lower()):
        if len(part) >= 2 and part not in seen:
            seen.add(part)
            out.append(part)
    return out


def _first_excerpt(lines, max_len=280):
    out, cur = [], 0
    for line in lines:
        s = line.strip()
        if not s or s.startswith("---"):
            continue
        out.append(s)
        cur += len(s) + 1
        if cur >= max_len or len(out) >= 4:
            break
    text = " | ".join(out)
    return text if len(text) <= max_len else text[:max_len] + "..."


def _load_index_jsonl(skill, domain, skill_dir, entries):
    path = skill_dir / "references" / "index.jsonl"
    if not path.is_file():
        return
    with path.open("r", encoding="utf-8", errors="replace") as fh:
        for raw_line in fh:
            raw_line = raw_line.strip()
            if not raw_line:
                continue
            try:
                raw = json.loads(raw_line)
            except ValueError:
                continue
            display = raw.get("name") or raw.get("topic") or ""
            if not display:
                continue
            ls = raw.get("line_start") or raw.get("line") or 0
            le = raw.get("line_end") or ls
            rel_file = raw.get("file") or ""
            if rel_file and not rel_file.startswith("references/"):
                rel_file = "references/" + rel_file
            full_rel = "skills/%s/%s" % (skill, rel_file)
            sig = raw.get("sig") or ""
            aliases = raw.get("aliases") or []
            exact = [s.strip().lower() for s in sig.split(",") if s.strip()]
            exact.extend(str(a).lower() for a in aliases)
            qualified = raw.get("qualified") or ""
            section_str = str(raw.get("section") if raw.get("section") is not None else "")
            note_str = str(raw.get("note") if raw.get("note") is not None else "")
            source_str = str(raw.get("source") if raw.get("source") is not None else "")
            kind_str = str(raw.get("kind") or "entry")
            excerpt_parts = [p for p in (qualified, sig, section_str, note_str) if p]
            search_text = " ".join([
                str(display), str(qualified), kind_str, str(sig), section_str,
                note_str, source_str, " ".join(str(a) for a in aliases),
            ]).lower()
            entries.append({
                "skill": skill,
                "domain": domain,
                "kind": kind_str,
                "name": display,
                "name_lower": display.lower(),
                "qualified": qualified,
                "qual_lower": qualified.lower(),
                "file": full_rel,
                "line_start": ls,
                "line_end": le,
                "excerpt": " | ".join(excerpt_parts)[:240],
                "search_text": search_text,
                "exact_tokens": exact,
                "requires_plugin": raw.get("requires_plugin") or "",
                "evidence_tier": "",
                "aliases": aliases,
                "is_symbol": True,
            })


def _load_markdown_sections(skill, domain, path, entries):
    try:
        lines = path.read_text(encoding="utf-8", errors="replace").splitlines()
    except OSError:
        return
    rel = path.relative_to(REPO).as_posix()
    cur_heading, cur_start, cur_body = "", 1, []
    in_fence = False

    def flush(end_line):
        if not cur_heading:
            return
        body_text = "\n".join(cur_body)
        m = EVIDENCE_RE.search(body_text)
        entries.append({
            "skill": skill,
            "domain": domain,
            "kind": "section",
            "name": cur_heading,
            "name_lower": cur_heading.lower(),
            "qualified": "",
            "qual_lower": "",
            "file": rel,
            "line_start": cur_start,
            "line_end": end_line,
            "excerpt": _first_excerpt(cur_body),
            "search_text": (cur_heading + " " + body_text[:2000]).lower(),
            "exact_tokens": [],
            "requires_plugin": "",
            "evidence_tier": m.group(1) if m else "",
            "aliases": [],
            "is_symbol": False,
        })

    for idx, line in enumerate(lines, 1):
        if line.strip().startswith("```"):
            in_fence = not in_fence
        if not in_fence and (line.startswith("# ") or line.startswith("## ") or line.startswith("### ")):
            flush(idx - 1)
            cur_heading = line.lstrip("# ").strip()
            cur_start = idx
            cur_body = []
            continue
        if cur_heading:
            cur_body.append(line)
    flush(len(lines))


def _load_id_names(entries):
    if not ID_NAMES_TSV.is_file():
        return
    with ID_NAMES_TSV.open("r", encoding="utf-8", errors="replace") as fh:
        for line_no, raw in enumerate(fh, 1):
            if line_no == 1:
                continue
            parts = raw.rstrip("\r\n").split("\t")
            if len(parts) < 3:
                continue
            rid, name, where = parts[0], parts[1], parts[2]
            entries.append({
                "skill": "skyrim-reverse-engineering",
                "domain": "re",
                "kind": "rel_id",
                "name": name,
                "name_lower": name.lower(),
                "qualified": "ID " + rid,
                "qual_lower": "id " + rid.lower(),
                "file": "data/se_id_names.tsv",
                "line_start": line_no,
                "line_end": line_no,
                "excerpt": "SE REL::ID %s -> %s [%s]" % (rid, name, where),
                "search_text": ("%s %s %s" % (rid, name, where)).lower(),
                "exact_tokens": [rid.lower()],
                "requires_plugin": "",
                "evidence_tier": "",
                "aliases": [],
                "is_symbol": True,
            })


def load_entries(repo=None):
    base = Path(repo) if repo else REPO
    skills_dir = base / "skills"
    entries = []
    if not skills_dir.is_dir():
        return entries
    for child in sorted(skills_dir.iterdir()):
        if not child.is_dir():
            continue
        skill_md = child / "SKILL.md"
        if not skill_md.is_file():
            continue
        name = child.name
        domain = SKILL_DOMAINS.get(name, name)
        _load_index_jsonl(name, domain, child, entries)
        _load_markdown_sections(name, domain, skill_md, entries)
        refs_dir = child / "references"
        if refs_dir.is_dir() and name != "papyrus-reference":
            for ref in sorted(refs_dir.glob("*.md")):
                if ref.name.lower() == "_corpus_status.md":
                    continue
                _load_markdown_sections(name, domain, ref, entries)
    _load_id_names(entries)
    return entries


def score_entry(entry, q_lower, tokens):
    score = 0
    if entry["name_lower"] == q_lower or entry["qual_lower"] == q_lower:
        score += 100
    elif q_lower in entry["exact_tokens"]:
        score += 90
    elif entry["name_lower"].startswith(q_lower) or entry["qual_lower"].startswith(q_lower):
        score += 60
    elif q_lower in entry["name_lower"]:
        score += 35
    elif entry["qual_lower"] and q_lower in entry["qual_lower"]:
        score += 30
    if q_lower in entry["search_text"]:
        score += 15
    matched = 0
    for tok in tokens:
        if tok in entry["name_lower"] or tok in entry["qual_lower"]:
            score += 12
            matched += 1
        elif tok in entry["search_text"]:
            score += 4
            matched += 1
    if len(tokens) > 1 and matched == len(tokens):
        score += 20
    return score


def search(query, domain="all", skill="", limit=10, symbols_only=False):
    q_lower = query.strip().lower()
    if not q_lower:
        return [], 0
    tokens = _tokens(q_lower)
    dom = "" if not domain or domain.lower() == "all" else domain.lower()
    sk = (skill or "").lower()
    hits = []
    for e in load_entries():
        if symbols_only and not e["is_symbol"]:
            continue
        if dom and e["domain"].lower() != dom:
            continue
        if sk and e["skill"].lower() != sk:
            continue
        sc = score_entry(e, q_lower, tokens)
        if sc > 0:
            hits.append({
                "skill": e["skill"],
                "domain": e["domain"],
                "kind": e["kind"],
                "name": e["name"],
                "qualified": e["qualified"],
                "file": e["file"],
                "line_start": e["line_start"],
                "line_end": e["line_end"],
                "excerpt": e["excerpt"],
                "score": sc,
                "evidence_tier": e["evidence_tier"],
                "requires_plugin": e["requires_plugin"],
                "aliases": e["aliases"],
            })
    hits.sort(key=lambda h: (-h["score"], h["skill"], h["name"]))
    return hits[:limit], len(hits)


def list_skills():
    out = []
    for child in sorted(SKILLS_DIR.iterdir()):
        if not child.is_dir() or not (child / "SKILL.md").is_file():
            continue
        refs = list((child / "references").rglob("*")) if (child / "references").is_dir() else []
        ref_files = sum(1 for r in refs if r.is_file())
        idx_path = child / "references" / "index.jsonl"
        idx_rows = sum(1 for l in idx_path.read_text(encoding="utf-8").splitlines() if l.strip()) if idx_path.is_file() else 0
        out.append({
            "skill": child.name,
            "domain": SKILL_DOMAINS.get(child.name, child.name),
            "ref_files": ref_files,
            "index_rows": idx_rows,
        })
    return out


def main(argv=None):
    try:
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    except (AttributeError, ValueError):
        pass
    args_list = list(sys.argv[1:] if argv is None else argv)
    if not args_list or args_list[0] in ("-h", "--help"):
        print(__doc__.strip())
        return 0 if args_list else 2

    ap = argparse.ArgumentParser(description="Unified SkyrimTools knowledge search.", add_help=False)
    sub = ap.add_subparsers(dest="cmd", required=True)
    for name in ("search", "symbol"):
        p = sub.add_parser(name, add_help=False)
        p.add_argument("query")
        p.add_argument("--domain", default="all")
        p.add_argument("--skill", default="")
        p.add_argument("--limit", type=int, default=10)
        p.add_argument("--json", action="store_true")
    ps = sub.add_parser("skills", add_help=False)
    ps.add_argument("--json", action="store_true")

    try:
        args = ap.parse_args(args_list)
    except SystemExit as exc:
        print(__doc__.strip(), file=sys.stderr)
        return exc.code if isinstance(exc.code, int) else 2

    if args.cmd == "skills":
        rows = list_skills()
        if args.json:
            print(json.dumps(rows, indent=2, ensure_ascii=False))
        else:
            for r in rows:
                print("%-28s domain=%-15s refs=%-3d index_rows=%d" % (
                    r["skill"], r["domain"], r["ref_files"], r["index_rows"],
                ))
        return 0

    if args.limit < 1 or args.limit > 50:
        print("knowledge_search: --limit must be between 1 and 50", file=sys.stderr)
        return 2

    hits, total = search(args.query, args.domain, args.skill, args.limit, symbols_only=(args.cmd == "symbol"))
    if args.json:
        print(json.dumps({"query": args.query, "total": total, "shown": len(hits), "hits": hits},
                         indent=2, ensure_ascii=False))
    else:
        print("%d match(es) (showing %d):" % (total, len(hits)))
        for h in hits:
            loc = "%s:%d-%d" % (h["file"], h["line_start"], h["line_end"]) if h["line_start"] else h["file"]
            tier = (" [%s]" % h["evidence_tier"]) if h["evidence_tier"] else ""
            print("  [%s/%s] %s%s  (%s)" % (h["skill"], h["kind"], h["name"], tier, loc))
            if h["excerpt"]:
                print("      %s" % h["excerpt"])
    return 0 if hits else 1


if __name__ == "__main__":
    sys.exit(main())
