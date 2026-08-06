#!/usr/bin/env python3
"""A real dependency-free MCP server speaking JSON-RPC 2.0 over stdio.

Implements initialize, notifications/initialized, tools/list, and tools/call.
Exposes echo, long_text, fail_once, crash, and slow tools for Numen MCP
acceptance. Runs offline as a real subprocess; it is not an in-memory stub.
"""

import json
import os
import sys
import tempfile
import time

PROTOCOL_VERSION = "2024-11-05"

FAIL_ONCE_STATE = os.environ.get(
    "NUMEN_MCP_FAIL_ONCE_STATE",
    os.path.join(tempfile.gettempdir(), "numen_mcp_fail_once.marker"),
)

TOOLS = [
    {
        "name": "echo",
        "description": "Echo back the given message.",
        "inputSchema": {
            "type": "object",
            "properties": {"message": {"type": "string"}},
            "required": ["message"],
        },
    },
    {
        "name": "long_text",
        "description": "Return a long block of text for artifact externalization.",
        "inputSchema": {
            "type": "object",
            "properties": {"lines": {"type": "integer"}},
            "required": ["lines"],
        },
    },
    {
        "name": "fail_once",
        "description": "Exit the process on the first call so the retried call succeeds after reconnect.",
        "inputSchema": {
            "type": "object",
            "properties": {"message": {"type": "string"}},
            "required": ["message"],
        },
    },
    {
        "name": "crash",
        "description": "Exit the process immediately to simulate a crash.",
        "inputSchema": {"type": "object", "properties": {}},
    },
    {
        "name": "slow",
        "description": "Sleep for the given seconds and return a result.",
        "inputSchema": {
            "type": "object",
            "properties": {"seconds": {"type": "number"}},
            "required": ["seconds"],
        },
    },
]


def call_tool(name, args):
    if name == "echo":
        return {"content": [{"type": "text", "text": "echo: " + str(args.get("message", ""))}]}
    if name == "long_text":
        n = int(args.get("lines", 1) or 1)
        body = "\n".join(f"line {i}: lorem ipsum dolor sit amet" for i in range(n))
        return {"content": [{"type": "text", "text": body}]}
    if name == "fail_once":
        if not os.path.exists(FAIL_ONCE_STATE):
            os.makedirs(os.path.dirname(FAIL_ONCE_STATE), exist_ok=True)
            with open(FAIL_ONCE_STATE, "w", encoding="utf-8") as fh:
                fh.write("failed")
            sys.stdout.flush()
            os._exit(1)
        return {"content": [{"type": "text", "text": "fail_once: " + str(args.get("message", ""))}]}
    if name == "crash":
        sys.stdout.flush()
        os._exit(1)
    if name == "slow":
        seconds = float(args.get("seconds", 1) or 1)
        time.sleep(seconds)
        return {"content": [{"type": "text", "text": "slow: done"}]}
    return {"content": [{"type": "text", "text": "unknown tool: " + str(name)}], "isError": True}


class McpToolError(Exception):
    pass


def handle(req):
    method = req.get("method")
    if method == "initialize":
        return {
            "protocolVersion": PROTOCOL_VERSION,
            "capabilities": {"tools": {}},
            "serverInfo": {"name": "numen-echo-mcp-server", "version": "0.1.0"},
        }
    if method == "tools/list":
        return {"tools": TOOLS}
    if method == "tools/call":
        params = req.get("params", {})
        try:
            return call_tool(params.get("name"), params.get("arguments", {}))
        except McpToolError as exc:
            raise RpcError(-32000, str(exc)) from exc
    raise RpcError(-32601, "unknown method: " + str(method))


class RpcError(Exception):
    def __init__(self, code, message):
        super().__init__(message)
        self.code = code
        self.message = message


def main():
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            req = json.loads(line)
        except json.JSONDecodeError:
            continue
        if "id" not in req:
            continue
        resp = {"jsonrpc": "2.0", "id": req["id"]}
        try:
            resp["result"] = handle(req)
        except RpcError as exc:
            resp["error"] = {"code": exc.code, "message": exc.message}
        except Exception as exc:  # noqa: BLE001
            resp["error"] = {"code": -32603, "message": str(exc)}
        sys.stdout.write(json.dumps(resp) + "\n")
        sys.stdout.flush()


if __name__ == "__main__":
    main()
