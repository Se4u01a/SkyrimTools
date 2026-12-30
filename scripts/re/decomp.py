"""Decompile functions through a running pyghidra-mcp (HTTP); an ambiguous address resolves to its first named match.

%SKYRIM_RE_DIR%\\venv\\Scripts\\python %SKYRIM_TOOLS_REPO%\\scripts\\re\\decomp.py [--url http://127.0.0.1:8765/mcp] [--timeout 120] [--allow-remote] [--xrefs] <binary_name> <name-or-0xaddr>...
"""
import asyncio
import json
import re
import sys
import urllib.parse

LOOPBACK_HOSTS = {"127.0.0.1", "localhost", "::1"}
DEFAULT_URL = "http://127.0.0.1:8765/mcp"


def _check_url(url, allow_remote):
    parsed = urllib.parse.urlparse(url)
    if parsed.scheme not in ("http", "https") or not parsed.hostname:
        raise ValueError("invalid URL: %r" % url)
    if not allow_remote and parsed.hostname.lower() not in LOOPBACK_HOSTS:
        raise ValueError("refusing non-loopback host %r (pass --allow-remote to override)" % parsed.hostname)


def _parse(argv):
    url = DEFAULT_URL
    timeout = 120.0
    xrefs = False
    allow_remote = False
    rest = []
    i = 0
    while i < len(argv):
        a = argv[i]
        if a == "--url":
            if i + 1 >= len(argv):
                raise ValueError("--url requires a value")
            url = argv[i + 1]
            i += 2
        elif a == "--timeout":
            if i + 1 >= len(argv):
                raise ValueError("--timeout requires seconds")
            timeout = float(argv[i + 1])
            if timeout <= 0:
                raise ValueError("--timeout must be positive")
            i += 2
        elif a == "--xrefs":
            xrefs = True
            i += 1
        elif a == "--allow-remote":
            allow_remote = True
            i += 1
        else:
            rest.append(a)
            i += 1
    if len(rest) < 2:
        raise ValueError("expected <binary_name> and at least one <name-or-0xaddr>")
    _check_url(url, allow_remote)
    return url, timeout, xrefs, rest[0], rest[1:]


async def run(url, timeout, binary, targets, xrefs):
    from mcp import ClientSession
    try:
        from mcp.client.streamable_http import streamable_http_client as _http
    except ImportError:
        from mcp.client.streamable_http import streamablehttp_client as _http

    async def _body():
        async with _http(url) as streams:
            async with ClientSession(streams[0], streams[1]) as session:
                await session.initialize()
                for target in targets:
                    for attempt in range(2):
                        res = await session.call_tool("decompile_function", {
                            "binary_name": binary,
                            "name_or_address": target,
                            "include_xrefs": xrefs,
                        })
                        text = "".join(getattr(c, "text", "") for c in res.content)
                        try:
                            d = json.loads(text)
                        except ValueError:
                            print(text)
                            break
                        if d.get("error") and "Ambiguous" in d["error"] and attempt == 0:
                            m = re.search(r"one of these: ([^@]+?) @", d["error"])
                            if m:
                                target = m.group(1).strip()
                                continue
                        print("=" * 8, d.get("name"), "|", d.get("signature"))
                        if d.get("error"):
                            print("error:", d["error"])
                        print((d.get("code") or "").replace("\r", ""))
                        if xrefs and d.get("xrefs"):
                            print("xrefs:", json.dumps(d["xrefs"])[:3000])
                        break

    await asyncio.wait_for(_body(), timeout=timeout)


def main(argv=None):
    args = list(sys.argv[1:] if argv is None else argv)
    help_flag = "-h" in args or "--help" in args
    if help_flag or not args:
        print(__doc__.strip())
        return 0 if help_flag else 2
    try:
        url, timeout, xrefs, binary, targets = _parse(args)
    except ValueError as exc:
        print("decomp: %s" % exc, file=sys.stderr)
        print(__doc__.strip(), file=sys.stderr)
        return 2
    try:
        asyncio.run(run(url, timeout, binary, targets, xrefs))
    except asyncio.TimeoutError:
        print("decomp: timed out after %.1fs" % timeout, file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
