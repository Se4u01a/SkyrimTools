"""Check a built Skyrim mod package before release with vendored CodeHair (CageTV/codehair, MIT).

Adapted from skyrim-ai-assistant-toolkit (c) 2026 WingedGuardian, MIT License.
CodeHair reads a built mod package (zip or staged folder) against 55 static rules covering packaging,
FOMODs, TES4/TES5 plugins, NIF headers, Papyrus/VMAD cross-checks, secrets/PII, and baseline diffs.
It never edits the package.

Safeguards added by this wrapper:
  - verifies vendor/codehair/ against vendor/codehair.lock.json (LF-normalized SHA-256) before running;
  - refuses game installs (skyrimse.exe, skyrimvr.exe, skyrim.esm, etc.) and any path under a folder named Data;
  - defaults report.json, report.md, caches and temp files into --out (never beside the checker);
  - requires --target se|ae|vr|le (or a --config codehair.json declaring target) for verify;
  - runs CodeHair isolated (-I -B -X utf8) with CREATE_NO_WINDOW and cleans up the child tree on interrupt;
  - auto-passes optional Champollion (CHAMPOLLION_EXE, %SKYRIM_TOOLS_HOME%/Champollion, or tools/Champollion).

Usage:
  python mod_verify.py verify <zip|folder> --out DIR --target se|ae|vr|le [CodeHair verify options]
  python mod_verify.py scan <zip|folder> --out DIR [CodeHair scan options]
  python mod_verify.py manifest <zip|folder> -o FILE --version X.Y.Z
  python mod_verify.py rules | explain RULE-ID
  python mod_verify.py -h | --help

Exit: 0 clean - 1 findings at --fail-on - 2 bad usage or refusal - 3 strict rule could not run -
      4 CodeHair stopped without confirming completion.
"""
from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import uuid

HERE = Path(__file__).resolve().parent
REPO = HERE.parent.parent
VENDOR = REPO / "vendor" / "codehair"
LOCK = REPO / "vendor" / "codehair.lock.json"
LOCK_BASE = "vendor/codehair/"
COMMANDS = ("verify", "scan", "manifest", "rules", "explain")
TARGETS = ("se", "ae", "vr", "le")
GAME_FILES = ("skyrimse.exe", "skyrimvr.exe", "skyrim.exe", "tesv.exe", "skyrim.esm")
FINDINGS = 10
NO_WINDOW = 0x08000000 if os.name == "nt" else 0
BOOT = (
    "import sys; sys.path.insert(0, sys.argv[1]); from codehair.cli import main; "
    "rc = main(sys.argv[2:]); sys.exit(%d if rc == 1 else rc)" % FINDINGS
)


class Refused(Exception):
    """A reason not to start CodeHair; exits 2."""


def find_champollion():
    env_exe = os.environ.get("CHAMPOLLION_EXE", "")
    if env_exe and Path(env_exe).is_file():
        return Path(env_exe)
    home = os.environ.get("SKYRIM_TOOLS_HOME") or os.path.join(os.environ.get("LOCALAPPDATA", ""), "SkyrimTools")
    for cand in (
        Path(home) / "Champollion" / "Champollion.exe" if home else None,
        REPO / "tools" / "Champollion" / "Champollion.exe",
    ):
        if cand is not None and cand.is_file():
            return cand
    return None


def vendor_problems():
    try:
        lock = json.loads(LOCK.read_text(encoding="utf-8"))
        files = lock["files"]
        if not isinstance(files, dict) or not files:
            raise ValueError("empty files map")
    except (OSError, ValueError, KeyError, TypeError) as exc:
        return ["cannot read %s (%s)" % (LOCK.name, exc)]
    problems = []
    actual = {
        LOCK_BASE + p.relative_to(VENDOR).as_posix()
        for p in VENDOR.rglob("*")
        if p.is_file() and "__pycache__" not in p.relative_to(VENDOR).parts
    }
    for rel in sorted(set(files) - actual):
        problems.append("missing: " + rel[len(LOCK_BASE):])
    for rel in sorted(actual - set(files)):
        problems.append("not in the lock: " + rel[len(LOCK_BASE):])
    normalize_lf = lock.get("hash_eol") == "lf"
    for rel in sorted(set(files) & actual):
        try:
            data = (VENDOR / rel[len(LOCK_BASE):]).read_bytes()
        except OSError as exc:
            problems.append("unreadable: %s (%s)" % (rel[len(LOCK_BASE):], exc))
            continue
        if normalize_lf:
            data = data.replace(b"\r\n", b"\n")
        if hashlib.sha256(data).hexdigest() != files[rel]:
            problems.append("changed: " + rel[len(LOCK_BASE):])
    return problems


def data_ancestor(rp):
    found = next((p for p in (rp, *rp.parents) if p.name.lower() == "data"), None)
    if found is None and rp.drive.startswith(("\\\\", "//")):
        share = rp.drive.replace("/", "\\").rstrip("\\").rsplit("\\", 1)[-1]
        if share.lower() == "data":
            found = type(rp)(rp.anchor)
    return found


def under_data(path):
    return data_ancestor(path.resolve())


def game_install(path):
    if not path.is_dir():
        return None
    for folder in (path, path / "Data", path / "data"):
        try:
            names = {c.name.lower(): c for c in folder.iterdir()} if folder.is_dir() else {}
        except OSError:
            continue
        hit = next((names[n] for n in GAME_FILES if n in names), None)
        if hit is not None:
            return hit
    return None


def _refuse_data(path, what):
    if path is not None:
        anc = under_data(Path(path))
        if anc is not None:
            raise Refused(
                "%s %s is in a folder named Data (%s). Run it on the built zip or a staged copy, and write "
                "reports elsewhere." % (what, path, anc)
            )


def _unused_cache():
    return HERE / ("mod-verify-" + uuid.uuid4().hex)


def _codehair_args(cmd, rest):
    def detach_modules():
        return {k: sys.modules.pop(k) for k in list(sys.modules) if k == "codehair" or k.startswith("codehair.")}

    previous = sys.dont_write_bytecode, sys.pycache_prefix
    loaded = detach_modules()
    sys.dont_write_bytecode = True
    sys.pycache_prefix = str(_unused_cache())
    sys.path.insert(0, str(VENDOR))
    try:
        from codehair import cli
        return cli.build_parser().parse_args([cmd, *rest])
    except SystemExit as exc:
        if exc.code == 0:
            raise
        raise Refused("CodeHair cannot read these arguments (see message above)") from exc
    finally:
        detach_modules()
        sys.modules.update(loaded)
        sys.path.pop(0)
        sys.dont_write_bytecode, sys.pycache_prefix = previous


def _check_output(path, what, package):
    target = Path(path).resolve()
    _refuse_data(target, what)
    if package is not None and target.is_relative_to(package):
        raise Refused("%s %s would write into the package %s" % (what, path, package))
    if target.is_file() and target.stat().st_nlink > 1:
        raise Refused("%s %s has multiple hard links" % (what, path))
    if target.is_relative_to(VENDOR.resolve()):
        raise Refused("%s %s would write into the vendored checker" % (what, path))
    return target


def _config(path):
    try:
        data = json.loads(Path(path).read_text(encoding="utf-8"))
        return data if isinstance(data, dict) else {}
    except (OSError, ValueError):
        return {}


def build(argv):
    if not argv or argv[0] not in COMMANDS:
        raise Refused("expected command one of: %s" % ", ".join(COMMANDS))
    cmd, rest = argv[0], list(argv[1:])
    problems = vendor_problems()
    if problems:
        raise Refused("vendored CodeHair at %s does not match %s:\n  %s"
                      % (VENDOR, LOCK.name, "\n  ".join(problems)))
    out = None
    for i, a in enumerate(rest):
        if cmd not in ("verify", "scan") or a == "--":
            break
        if a == "--out" and i + 1 < len(rest):
            out = rest[i + 1]
            del rest[i:i + 2]
            break
        if a.startswith("--out="):
            out = a.split("=", 1)[1]
            del rest[i]
            break
    ns = _codehair_args(cmd, rest)
    package = Path(os.path.abspath(ns.package)) if hasattr(ns, "package") else None
    if package is not None:
        _refuse_data(package, "the package")
        if not package.exists():
            raise Refused("%s does not exist" % package)
        hit = game_install(package)
        if hit is not None:
            raise Refused("%s is a game install (%s is there), not a mod package." % (package, hit.name))
        package = package.resolve()
    if cmd == "manifest" and ns.output not in (None, "-"):
        _check_output(ns.output, "the manifest", package)
    if cmd == "rules" and ns.output:
        _check_output(ns.output, "the rules", None)

    env = {k: v for k, v in os.environ.items() if k.upper() not in ("PYTHONPATH", "PYTHONHOME", "PYTHONSTARTUP")}
    pyc = _unused_cache()
    if cmd in ("verify", "scan"):
        if out is None:
            raise Refused("--out DIR is required: reports, caches and temp files all go there")
        out = _check_output(out, "--out", package)
        for subdir in (out / "tmp", out / "tmp" / "codehair-mif-cache"):
            if _check_output(subdir, "the temporary directory", None) != subdir:
                raise Refused("%s redirects temporary files" % subdir)
            if package.is_relative_to(subdir):
                raise Refused("the package %s is inside temporary directory %s" % (package, subdir))
        reports = set()
        for value, flag, name in ((ns.json, "--json", "report.json"), (ns.markdown, "--markdown", "report.md")):
            if value == "-":
                continue
            if value == "":
                raise Refused("%s needs a destination" % flag)
            target = _check_output(value or out / name, flag, package)
            if target in reports:
                raise Refused("both reports would overwrite %s" % target)
            reports.add(target)
        cfg = _config(ns.config) if ns.config else {}
        defaults = []
        if cmd == "verify":
            if ns.target is None:
                if not ns.config:
                    raise Refused("specify --target se|ae|vr|le (or a --config codehair.json naming target)")
                if cfg.get("target") not in TARGETS:
                    raise Refused("%s does not name a valid target (%s)" % (ns.config, "|".join(TARGETS)))
            champ = find_champollion()
            if ns.champollion is None and not cfg.get("champollion") and champ is not None:
                defaults += ["--champollion", str(champ)]
        if ns.fail_on is None and not cfg.get("fail_on"):
            defaults += ["--fail-on", "none"]
        if ns.json is None:
            defaults += ["--json", str(out / "report.json")]
        if ns.markdown is None:
            defaults += ["--markdown", str(out / "report.md")]
        if not ns.strict:
            defaults.append("--strict")
        rest += defaults
        (out / "tmp").mkdir(parents=True, exist_ok=True)
        env.update(TEMP=str(out / "tmp"), TMP=str(out / "tmp"), TMPDIR=str(out / "tmp"))

    return [
        sys.executable, "-I", "-B", "-X", "utf8", "-X", "pycache_prefix=" + str(pyc),
        "-c", BOOT, str(VENDOR), cmd, *rest,
    ], env


def _stop_tree(proc):
    if proc.poll() is not None:
        return
    if os.name == "nt":
        subprocess.run(
            ["taskkill", "/T", "/F", "/PID", str(proc.pid)],
            stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
            creationflags=NO_WINDOW, check=False,
        )
    else:
        proc.kill()


def main(argv=None):
    try:
        sys.stdout.reconfigure(encoding="utf-8")
    except (AttributeError, ValueError):
        pass
    args = list(sys.argv[1:] if argv is None else argv)
    if not args or args[0] in ("-h", "--help"):
        print(__doc__.strip())
        return 0 if args else 2
    try:
        cmd, env = build(args)
    except SystemExit as exc:
        return exc.code if isinstance(exc.code, int) else 2
    except (Refused, OSError, RuntimeError) as exc:
        print("mod_verify: %s" % exc, file=sys.stderr)
        return 2
    sys.stdout.flush()
    proc = subprocess.Popen(
        cmd, env=env, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT, creationflags=NO_WINDOW,
    )
    out = getattr(sys.stdout, "buffer", None)
    try:
        for line in iter(proc.stdout.readline, b""):
            if out is not None:
                out.write(line)
                out.flush()
            else:
                sys.stdout.write(line.decode("utf-8", "replace"))
        rc = proc.wait()
    finally:
        _stop_tree(proc)
    if rc == FINDINGS:
        return 1
    if rc == 1:
        print(
            "mod_verify: CodeHair stopped without confirming completion. Ignore any previous report.",
            file=sys.stderr,
        )
        return 4
    return rc


if __name__ == "__main__":
    sys.exit(main())
