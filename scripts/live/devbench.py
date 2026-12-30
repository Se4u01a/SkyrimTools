"""Stdlib-only REST client for a running Skyrim SE/AE/VR with DevBench (127.0.0.1 only).

Client transport patterns adapted from devbench/clients/python (c) 2026 Alan Tse, MIT License.
Safety gate, PID pinning, and snapshot/diff adapted from skyrim-ai-assistant-toolkit
(c) 2026 WingedGuardian, MIT License.

Read calls run without extra flags; every mutating call requires --write (and checks /api/health first
unless --force is passed). On Skyrim, `console` defaults capture=false server-side, so `console` here
always sends capture=true.

Usage:
  python devbench.py [--vr] [--port N | --url URL] [--pid PID] [--timeout SEC] [--json] health [--alive]
  python devbench.py tools
  python devbench.py inspect <kind> [--arg key=val]... [--json-args JSON]
  python devbench.py memory <addr> [--type TYPE] [--count N] [--resolve]
  python devbench.py log [file] [--grep REGEX] [--tail N] [--list]
  python devbench.py events [--since N]
  python devbench.py console <command> --write [--force]
  python devbench.py call <tool> [JSON] [--write] [--force]
  python devbench.py snapshot <out.json>
  python devbench.py diff <before.json> <after.json>
  python devbench.py -h | --help

Discovery order: --url / DEVBENCH_URL -> --port / DEVBENCH_PORT -> freshest runtime.json across
%LOCALAPPDATA%/devbench/<se|vr>, MO2 overwrite/SKSE/Plugins/devbench, and <game>/Data/SKSE/Plugins/devbench
-> default port 8920 (SE/AE) or 8921 (--vr).

Exit: 0 ok (diff: identical) - 1 diff found or unreachable - 2 usage / write refused / incomplete snapshot -
      3 paused/loading/main-menu (--alive) - 4 hung (--alive) - 7 write blocked by health gate.
"""
from __future__ import annotations

import argparse
import datetime
import http.client
import json
import os
from pathlib import Path
import sys
import tempfile
import time
import urllib.parse

HERE = Path(__file__).resolve().parent
SCRIPTS = HERE.parent
if str(SCRIPTS / "esp") not in sys.path:
    sys.path.insert(0, str(SCRIPTS / "esp"))

import _mo2  # noqa: E402

LOOPBACK_HOSTS = {"127.0.0.1", "localhost", "::1"}
DEFAULT_PORT_SE = 8920
DEFAULT_PORT_VR = 8921
SEQ_END = 2**64 - 1

READ_ONLY_TOOLS = {
    "ping", "inspect", "forms", "log", "mcp_bridge_setup", "devbench.selftest",
}
READ_ONLY_ACTIONS = {
    "memory": {"resolve", "read"},
    "menu": {"list", "describe"},
    "papyrus": {"list", "describe"},
    "gfx": {"get"},
    "game": {"list", "getTimeScale", "getDifficulty", "getAlwaysActive"},
    "camera": {"get"},
    "map": {"get", "locate"},
    "files": {"list", "read"},
    "probe": {"list", "read"},
    "recordings": {"list", "describe", "validate"},
    "actor": {"listIdles", "status"},
    "input": {"capabilities", "status", "observe", "reachStatus"},
    "notice": {"list"},
    "scenario": {"list", "status"},
    "capture": {"status"},
    "record": {"status"},
}
SNAPSHOT_KINDS = ("state", "player", "inventory", "quests", "effects")
VOLATILE_KEYS = {
    "frame", "lastTaskFrame", "pendingTasks", "time", "timestamp", "gameTime",
    "realTime", "uptime", "blockedBy", "notices",
}
ID_KEYS = ("formId", "formID", "id", "editorId", "editorID", "name")


class DevbenchError(Exception):
    def __init__(self, message, status=None, answer=None):
        super().__init__(message)
        self.status = status
        self.answer = answer


def _parse_loopback_url(url, vr=False):
    parsed = urllib.parse.urlparse(url)
    if parsed.scheme not in ("http", "") or not parsed.hostname:
        raise DevbenchError("invalid DevBench URL: %r" % url)
    if parsed.hostname.lower() not in LOOPBACK_HOSTS:
        raise DevbenchError("refusing non-loopback host %r (DevBench is 127.0.0.1 only)" % parsed.hostname)
    port = parsed.port
    if port is None:
        port = DEFAULT_PORT_VR if vr else DEFAULT_PORT_SE
    if not (1 <= port <= 65535):
        raise DevbenchError("port out of range: %d" % port)
    return parsed.hostname, port


def _runtime_candidates(vr=False):
    sub = "vr" if vr else "se"
    cands = []
    local = os.environ.get("LOCALAPPDATA")
    if local:
        cands.append(Path(local) / "devbench" / sub / "runtime.json")
    mo2 = _mo2.mo2_dir()
    if mo2:
        try:
            ov = _mo2.mo2_settings(mo2)["overwrite"]
            if ov:
                cands.append(Path(ov) / "SKSE" / "Plugins" / "devbench" / "runtime.json")
        except OSError:
            pass
    game = _mo2.game_dir(mo2)
    if game:
        cands.append(Path(game) / "Data" / "SKSE" / "Plugins" / "devbench" / "runtime.json")
    return cands


def discover_endpoint(url=None, port=None, vr=False):
    env_url = url or os.environ.get("DEVBENCH_URL")
    if env_url:
        return _parse_loopback_url(env_url, vr=vr)
    env_port = port if port is not None else (int(os.environ["DEVBENCH_PORT"]) if os.environ.get("DEVBENCH_PORT") else None)
    if env_port is not None:
        if not (1 <= env_port <= 65535):
            raise DevbenchError("port out of range: %d" % env_port)
        return "127.0.0.1", env_port
    best = None
    for path in _runtime_candidates(vr=vr):
        try:
            mtime = path.stat().st_mtime
            data = json.loads(path.read_text(encoding="utf-8"))
            p = int(data["port"])
            if 1 <= p <= 65535 and (best is None or mtime > best[0]):
                best = (mtime, p)
        except (OSError, ValueError, KeyError, TypeError):
            continue
    if best is not None:
        return "127.0.0.1", best[1]
    return "127.0.0.1", DEFAULT_PORT_VR if vr else DEFAULT_PORT_SE


class Client:
    """Loopback HTTP client: kept-alive connection for GET, fresh socket per POST."""

    def __init__(self, host, port, timeout=30.0):
        self.host = host
        self.port = port
        self.timeout = timeout
        self._conn = None

    def close(self):
        if self._conn is not None:
            self._conn.close()
            self._conn = None

    def _request(self, method, path, body=None):
        payload = json.dumps(body).encode("utf-8") if body is not None else None
        headers = {"Content-Type": "application/json"} if payload is not None else {}
        if method != "GET":
            self.close()
        while True:
            if self._conn is None:
                self._conn = http.client.HTTPConnection(self.host, self.port, timeout=self.timeout)
            reused = self._conn.sock is not None
            if reused:
                self._conn.sock.settimeout(self.timeout)
            self._conn.timeout = self.timeout
            try:
                self._conn.request(method, path, body=payload, headers=headers)
                resp = self._conn.getresponse()
                return resp.status, resp.read()
            except ConnectionError:
                self.close()
                if not reused:
                    raise
            except (http.client.HTTPException, OSError):
                self.close()
                raise

    def _json_response(self, status, raw, label):
        if not raw:
            return {}
        try:
            return json.loads(raw)
        except ValueError:
            text = raw[:200].decode("utf-8", errors="replace")
            raise DevbenchError("%s: HTTP %d, not JSON: %r" % (label, status, text), status=status)

    def health(self):
        status, raw = self._request("GET", "/api/health")
        data = self._json_response(status, raw, "health")
        if status != 200:
            raise DevbenchError("health: HTTP %d %s" % (status, data), status=status, answer=data)
        return data

    def tools(self):
        status, raw = self._request("GET", "/api/tools")
        data = self._json_response(status, raw, "tools")
        if status != 200 or not isinstance(data, dict) or not isinstance(data.get("tools"), list):
            raise DevbenchError("tools: HTTP %d %s" % (status, data), status=status, answer=data)
        return data["tools"]

    def events(self, since=None):
        q = SEQ_END if since is None else int(since)
        status, raw = self._request("GET", "/api/events?since=%d" % q)
        data = self._json_response(status, raw, "events")
        if status != 200 or not isinstance(data, dict):
            raise DevbenchError("events: HTTP %d %s" % (status, data), status=status, answer=data)
        return data

    def call(self, tool, args=None):
        if not tool or tool in (".", "..") or "/" in tool or "\\" in tool or "\x00" in tool:
            raise DevbenchError("invalid tool name: %r" % tool)
        encoded = urllib.parse.quote(tool, safe=".")
        status, raw = self._request("POST", "/api/tool/" + encoded, args or {})
        data = self._json_response(status, raw, tool)
        if status != 200 or (isinstance(data, dict) and data.get("ok") is False):
            err = data.get("error", data) if isinstance(data, dict) else data
            raise DevbenchError("%s: %s" % (tool, err), status=status, answer=data)
        return data


def is_read_only_call(tool, args):
    if tool in READ_ONLY_TOOLS:
        return True
    if tool == "wait" and isinstance(args, dict):
        return "hours" not in args and ("ms" in args or "until" in args)
    allowed = READ_ONLY_ACTIONS.get(tool)
    if not allowed or not isinstance(args, dict):
        return False
    action = args.get("op") if tool == "gfx" else args.get("action")
    return action in allowed


def is_server_read_only(client, tool):
    """For custom mod tools not in the static allowlist, honor explicit readOnly=true from /api/tools."""
    if "." not in tool:
        return False
    try:
        for entry in client.tools():
            if entry.get("name") == tool and entry.get("readOnly") is True:
                return True
    except (DevbenchError, OSError):
        return False
    return False


def classify_alive(first, second):
    f1 = first.get("frame", -1)
    f2 = second.get("frame", -1)
    if isinstance(f2, int) and f2 < 0:
        return "main-menu", 3
    if isinstance(f1, int) and isinstance(f2, int) and f2 > f1:
        return "running", 0
    pending = second.get("pendingTasks", 0)
    t1 = first.get("lastTaskFrame", -1)
    t2 = second.get("lastTaskFrame", -1)
    if isinstance(pending, int) and pending > 0 and t1 == t2:
        return "hung", 4
    return "paused/loading", 3


def check_write_gate(client):
    h = client.health()
    if h.get("lastLifecycle") == "preLoadGame":
        return "a load is in progress (lastLifecycle=preLoadGame)"
    frame = h.get("frame")
    if isinstance(frame, int) and frame < 0:
        return "no save is loaded (frame=%d)" % frame
    pending = h.get("pendingTasks", 0)
    if isinstance(pending, int) and pending > 0:
        return "main-thread task queue has %d pending task(s)" % pending
    return ""


def check_pid(client, expected_pid):
    if expected_pid is None:
        return
    h = client.health()
    actual = h.get("pid")
    if actual != expected_pid:
        raise DevbenchError("PID mismatch: expected %d, got %r" % (expected_pid, actual))


def _coerce_arg(raw):
    if "=" not in raw:
        raise ValueError("expected key=value, got %r" % raw)
    key, val = raw.split("=", 1)
    try:
        return key, json.loads(val)
    except ValueError:
        return key, val


def _settled(health, when):
    if health.get("lastLifecycle") == "preLoadGame":
        raise DevbenchError("a load was in progress %s the capture" % when)
    frame = health.get("frame")
    if isinstance(frame, int) and frame < 0:
        raise DevbenchError("no save is loaded (frame=%d)" % frame)


def take_snapshot(client, out_path):
    before = client.health()
    _settled(before, "at the start of")
    snap = {
        "schema": 1,
        "taken": datetime.datetime.now().astimezone().isoformat(),
        "devbench": "http://%s:%d" % (client.host, client.port),
        "game": {k: before.get(k) for k in ("pid", "exe", "vr") if k in before},
        "kinds": {},
    }
    for kind in SNAPSHOT_KINDS:
        try:
            snap["kinds"][kind] = client.call("inspect", {"kind": kind})
        except DevbenchError as exc:
            if exc.status != 404:
                raise DevbenchError("could not read inspect kind=%s (%s)" % (kind, exc), status=exc.status)
            snap["kinds"][kind] = {"_unsupported": "HTTP 404"}
    state = snap["kinds"].get("state") or {}
    if isinstance(state, dict) and state.get("playerLoaded") is False:
        raise DevbenchError("no save is loaded (playerLoaded=false)")
    after = client.health()
    _settled(after, "at the end of")
    if before.get("pid") is not None and after.get("pid") != before.get("pid"):
        raise DevbenchError("game PID changed during capture (%s -> %s)" % (before.get("pid"), after.get("pid")))
    out = Path(out_path)
    if out.is_symlink():
        raise DevbenchError("refusing to write snapshot to symlink: %s" % out_path)
    out.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(prefix=".devbench-snap-", dir=str(out.resolve().parent))
    try:
        with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as fh:
            fh.write(json.dumps(snap, indent=2, ensure_ascii=False) + "\n")
        os.replace(tmp_name, out)
    except BaseException:
        if os.path.exists(tmp_name):
            os.unlink(tmp_name)
        raise
    return snap


def _entry_key(entry):
    if isinstance(entry, dict):
        for name in ID_KEYS:
            if entry.get(name) not in (None, ""):
                return "%s=%s" % (name, entry[name])
    return None


def flatten(value, path="", out=None):
    out = {} if out is None else out
    if isinstance(value, dict):
        for name, child in value.items():
            if name in VOLATILE_KEYS:
                continue
            flatten(child, "%s.%s" % (path, name) if path else name, out)
    elif isinstance(value, list):
        keys = [_entry_key(entry) for entry in value]
        keyed = bool(keys) and all(keys)
        if keyed and len(set(keys)) != len(keys):
            seen = {}
            for idx, k in enumerate(keys):
                seen[k] = seen.get(k, 0) + 1
                if seen[k] > 1:
                    keys[idx] = "%s#%d" % (k, seen[k])
        for idx, entry in enumerate(value):
            flatten(entry, "%s[%s]" % (path, keys[idx] if keyed else idx), out)
        if not value:
            out[path] = []
    else:
        out[path] = value
    return out


def diff_snapshots(before, after):
    for name, snap in (("before", before), ("after", after)):
        bad = [k for k, v in (snap.get("kinds") or {}).items() if isinstance(v, dict) and "_error" in v]
        if bad:
            raise DevbenchError("%s snapshot holds failed reads (%s)" % (name, ", ".join(sorted(bad))))
    a = flatten(before.get("kinds", before))
    b = flatten(after.get("kinds", after))
    rows = []
    for path in sorted(set(a) | set(b)):
        if path not in b:
            rows.append(("removed", path, a[path], None))
        elif path not in a:
            rows.append(("added", path, None, b[path]))
        elif a[path] != b[path]:
            rows.append(("changed", path, a[path], b[path]))
    return rows


def _emit(obj, as_json):
    if as_json or not isinstance(obj, str):
        print(json.dumps(obj, indent=2, ensure_ascii=False))
    else:
        print(obj)


def main(argv=None):
    try:
        sys.stdout.reconfigure(encoding="utf-8")
    except (AttributeError, ValueError):
        pass
    args_list = list(sys.argv[1:] if argv is None else argv)
    if not args_list or args_list[0] in ("-h", "--help"):
        print(__doc__.strip())
        return 0 if args_list else 2

    top = argparse.ArgumentParser(description="Loopback REST client for DevBench.", add_help=False)
    top.add_argument("--vr", action="store_true")
    top.add_argument("--port", type=int)
    top.add_argument("--url")
    top.add_argument("--pid", type=int)
    top.add_argument("--timeout", type=float, default=30.0)
    top.add_argument("--json", action="store_true")
    sub = top.add_subparsers(dest="cmd", required=True)

    p_health = sub.add_parser("health", add_help=False)
    p_health.add_argument("--alive", action="store_true")

    sub.add_parser("tools", add_help=False)

    p_insp = sub.add_parser("inspect", add_help=False)
    p_insp.add_argument("kind")
    p_insp.add_argument("--arg", action="append", default=[])
    p_insp.add_argument("--json-args")

    p_mem = sub.add_parser("memory", add_help=False)
    p_mem.add_argument("addr")
    p_mem.add_argument("--type", default="u64")
    p_mem.add_argument("--count", type=int, default=1)
    p_mem.add_argument("--resolve", action="store_true")

    p_log = sub.add_parser("log", add_help=False)
    p_log.add_argument("file", nargs="?")
    p_log.add_argument("--grep")
    p_log.add_argument("--tail", type=int, default=80)
    p_log.add_argument("--list", action="store_true")

    p_ev = sub.add_parser("events", add_help=False)
    p_ev.add_argument("--since", type=int)

    p_con = sub.add_parser("console", add_help=False)
    p_con.add_argument("command")
    p_con.add_argument("--write", action="store_true")
    p_con.add_argument("--force", action="store_true")

    p_call = sub.add_parser("call", add_help=False)
    p_call.add_argument("tool")
    p_call.add_argument("payload", nargs="?", default="{}")
    p_call.add_argument("--write", action="store_true")
    p_call.add_argument("--force", action="store_true")

    p_snap = sub.add_parser("snapshot", add_help=False)
    p_snap.add_argument("out")

    p_diff = sub.add_parser("diff", add_help=False)
    p_diff.add_argument("before")
    p_diff.add_argument("after")

    try:
        args = top.parse_args(args_list)
    except SystemExit as exc:
        print(__doc__.strip(), file=sys.stderr)
        return exc.code if isinstance(exc.code, int) else 2

    if args.cmd == "diff":
        try:
            before = json.loads(Path(args.before).read_text(encoding="utf-8"))
            after = json.loads(Path(args.after).read_text(encoding="utf-8"))
            rows = diff_snapshots(before, after)
        except (OSError, ValueError, DevbenchError) as exc:
            print("devbench: %s" % exc, file=sys.stderr)
            return 2
        if args.json:
            print(json.dumps(
                {"differences": [{"kind": k, "path": p, "old": o, "new": n} for k, p, o, n in rows]},
                indent=2, ensure_ascii=False,
            ))
        else:
            for k, p, o, n in rows:
                print("%-8s %s: %s -> %s" % (k, p, json.dumps(o), json.dumps(n)))
            print("%d difference(s)" % len(rows))
        return 1 if rows else 0

    if args.timeout <= 0:
        print("devbench: --timeout must be positive", file=sys.stderr)
        return 2

    try:
        host, port = discover_endpoint(args.url, args.port, args.vr)
    except (DevbenchError, ValueError) as exc:
        print("devbench: %s" % exc, file=sys.stderr)
        return 2

    client = Client(host, port, timeout=args.timeout)
    try:
        if args.cmd == "health":
            first = client.health()
            if args.pid is not None and first.get("pid") != args.pid:
                raise DevbenchError("PID mismatch: expected %d, got %r" % (args.pid, first.get("pid")))
            if not args.alive:
                _emit(first, args.json)
                return 0
            time.sleep(0.4)
            second = client.health()
            state, rc = classify_alive(first, second)
            out = {"state": state, "first": first, "second": second}
            _emit(out if args.json else json.dumps(out, indent=2, ensure_ascii=False), args.json)
            return rc

        check_pid(client, args.pid)

        if args.cmd == "tools":
            tools = client.tools()
            if args.json:
                _emit(tools, True)
            else:
                for t in tools:
                    ro = "ro" if t.get("readOnly") else "rw"
                    desc = (t.get("description") or "").splitlines()[0][:80]
                    print("%-20s [%s]  %s" % (t.get("name", "?"), ro, desc))
            return 0

        if args.cmd == "inspect":
            payload = json.loads(args.json_args) if args.json_args else {}
            if not isinstance(payload, dict):
                raise DevbenchError("--json-args must be a JSON object")
            for pair in args.arg:
                k, v = _coerce_arg(pair)
                payload[k] = v
            payload["kind"] = args.kind
            _emit(client.call("inspect", payload), args.json)
            return 0

        if args.cmd == "memory":
            payload = {"action": "resolve" if args.resolve else "read", "addr": args.addr}
            if not args.resolve:
                payload["type"] = args.type
                payload["count"] = args.count
            _emit(client.call("memory", payload), args.json)
            return 0

        if args.cmd == "log":
            if args.list:
                payload = {"action": "list"}
            else:
                payload = {"action": "tail", "tail": args.tail}
                if args.file:
                    payload["file"] = args.file
                if args.grep:
                    payload["grep"] = args.grep
            _emit(client.call("log", payload), args.json)
            return 0

        if args.cmd == "events":
            _emit(client.events(args.since), args.json)
            return 0

        if args.cmd == "console":
            if not args.write:
                print("devbench: refusing console command without --write", file=sys.stderr)
                return 2
            if not args.force:
                why = check_write_gate(client)
                if why:
                    print("devbench: blocked by health gate (%s); wait or pass --force" % why, file=sys.stderr)
                    return 7
            # On Skyrim capture defaults to false; always request lines explicitly.
            _emit(client.call("console", {"action": "exec", "command": args.command, "capture": True}), args.json)
            return 0

        if args.cmd == "call":
            payload = json.loads(args.payload)
            if not isinstance(payload, dict):
                raise DevbenchError("call payload must be a JSON object")
            if not is_read_only_call(args.tool, payload) and not is_server_read_only(client, args.tool):
                if not args.write:
                    print("devbench: refusing mutating call %s without --write" % args.tool, file=sys.stderr)
                    return 2
                if not args.force:
                    why = check_write_gate(client)
                    if why:
                        print("devbench: blocked by health gate (%s); wait or pass --force" % why, file=sys.stderr)
                        return 7
            _emit(client.call(args.tool, payload), args.json)
            return 0

        if args.cmd == "snapshot":
            snap = take_snapshot(client, args.out)
            _emit({"captured": args.out, "kinds": sorted(snap["kinds"])}, args.json)
            return 0
    except DevbenchError as exc:
        print("devbench: %s" % exc, file=sys.stderr)
        return 2
    except (OSError, http.client.HTTPException) as exc:
        print("devbench: unreachable at http://%s:%d (%s)" % (host, port, exc), file=sys.stderr)
        return 1
    except ValueError as exc:
        print("devbench: %s" % exc, file=sys.stderr)
        return 2
    finally:
        client.close()
    return 2


if __name__ == "__main__":
    sys.exit(main())
