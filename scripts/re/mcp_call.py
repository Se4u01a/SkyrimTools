"""Call a running pyghidra-mcp (streamable HTTP) from the command line; run with re\\venv\\Scripts\\python.

python mcp_call.py [--url http://127.0.0.1:8765/mcp] [--timeout 120] [--allow-remote] tools
python mcp_call.py [--url ...] <tool> '{"arg": "value", ...}'                     call one tool, print its result
"""
import asyncio
import json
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
        elif a == "--allow-remote":
            allow_remote = True
            i += 1
        else:
            rest.append(a)
            i += 1
    if not rest:
        raise ValueError("expected 'tools' or <tool> [JSON]")
    _check_url(url, allow_remote)
    tool = rest[0]
    args = {}
    if len(rest) > 1:
        args = json.loads(rest[1])
        if not isinstance(args, dict):
            raise ValueError("tool arguments must be a JSON object")
    return url, timeout, tool, args


async def _run(url, timeout, tool, args):
    from mcp import ClientSession
    try:  # MCP Python SDK 2
        from mcp.client.streamable_http import streamable_http_client as _http
    except ImportError:  # SDK 1
        from mcp.client.streamable_http import streamablehttp_client as _http

    async def _body():
        async with _http(url) as streams:
            read, write = streams[0], streams[1]
            async with ClientSession(read, write) as session:
                await session.initialize()
                if tool == "tools":
                    for t in (await session.list_tools()).tools:
                        schema = getattr(t, "input_schema", None) or getattr(t, "inputSchema", None) or {}
                        props = schema.get("properties", {})
                        first_line = (t.description or "").strip().splitlines()[0] if t.description else ""
                        print("%s(%s): %s" % (t.name, ", ".join(props), first_line))
                    return
                result = await session.call_tool(tool, args)
                for c in result.content:
                    print(getattr(c, "text", c))

    await asyncio.wait_for(_body(), timeout=timeout)


def main(argv=None):
    args = list(sys.argv[1:] if argv is None else argv)
    help_flag = "-h" in args or "--help" in args
    if help_flag or not args:
        print(__doc__.strip())
        return 0 if help_flag else 2
    try:
        url, timeout, tool, payload = _parse(args)
    except (ValueError, json.JSONDecodeError) as exc:
        print("mcp_call: %s" % exc, file=sys.stderr)
        print(__doc__.strip(), file=sys.stderr)
        return 2
    try:
        asyncio.run(_run(url, timeout, tool, payload))
    except asyncio.TimeoutError:
        print("mcp_call: timed out after %.1fs" % timeout, file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
