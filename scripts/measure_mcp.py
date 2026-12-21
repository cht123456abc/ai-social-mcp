#!/usr/bin/env python3
"""Measure a compiled AI Social MCP binary with a fresh ledger on every launch."""

import argparse
import ctypes
import json
import os
from pathlib import Path
import platform
import selectors
import statistics
import struct
import subprocess
import sys
import tempfile
import time


def process_usage(pid):
    """Return current RSS in bytes and cumulative process CPU time in seconds."""
    if sys.platform == "darwin":
        # libproc PROC_PIDTASKINFO (see sys/proc_info.h).
        task_info = struct.Struct("=6Q12i")
        buffer = ctypes.create_string_buffer(task_info.size)
        libproc = ctypes.CDLL("/usr/lib/libproc.dylib", use_errno=True)
        proc_pidinfo = libproc.proc_pidinfo
        proc_pidinfo.argtypes = (
            ctypes.c_int, ctypes.c_int, ctypes.c_uint64, ctypes.c_void_p, ctypes.c_int,
        )
        if proc_pidinfo(pid, 4, 0, buffer, task_info.size) != task_info.size:
            raise OSError(ctypes.get_errno(), f"proc_pidinfo failed for PID {pid}")
        _, rss, user_ticks, system_ticks, *_ = task_info.unpack(buffer.raw)
        # Mach timebase converts absolute ticks to nanoseconds, including on ARM.
        timebase = (ctypes.c_uint32 * 2)()
        if libproc.mach_timebase_info(ctypes.byref(timebase)) != 0 or not timebase[1]:
            raise OSError("mach_timebase_info failed")
        numerator, denominator = timebase
        return rss, (user_ticks + system_ticks) * numerator / denominator / 1_000_000_000

    # Remove PID and comm from /proc stat; comm can contain spaces and ')'.
    proc = Path(f"/proc/{pid}")
    fields = (proc / "stat").read_text().rsplit(")", 1)[1].split()
    cpu = (int(fields[11]) + int(fields[12])) / os.sysconf("SC_CLK_TCK")
    resident_pages = int((proc / "statm").read_text().split()[1])
    return resident_pages * os.sysconf("SC_PAGE_SIZE"), cpu


def send(process, message):
    line = json.dumps({"jsonrpc": "2.0", **message}, separators=(",", ":")).encode() + b"\n"
    process.stdin.write(line)
    process.stdin.flush()
    return len(line)


def response_lines(stream, deadline):
    pending = bytearray()
    with selectors.DefaultSelector() as selector:
        selector.register(stream, selectors.EVENT_READ)
        while True:
            remaining = deadline - time.monotonic()
            if remaining <= 0 or not selector.select(remaining):
                raise TimeoutError("timed out waiting for an MCP response")
            chunk = os.read(stream.fileno(), 65536)
            if not chunk:
                raise EOFError("MCP server closed stdout before its response")
            pending.extend(chunk)
            while (end := pending.find(b"\n")) >= 0:
                line = bytes(pending[:end + 1])
                del pending[:end + 1]
                yield json.loads(line), len(line)


def receive(lines, request_id):
    received = 0
    for message, size in lines:
        received += size
        if message.get("id") == request_id:
            if "error" in message:
                raise ValueError(f"MCP request {request_id} failed: {message['error']}")
            return message["result"], received


def measure(binary, timeout, idle_seconds, tool_count):
    sample = {}
    with tempfile.TemporaryDirectory(prefix="measure-mcp-") as data_dir, tempfile.TemporaryFile() as stderr:
        env = {"AI_SOCIAL_DATA_DIR": data_dir, "PATH": os.defpath, "AI_SOCIAL_TOOLS": str(tool_count)}
        try:
            started = time.monotonic()
            process = subprocess.Popen(
                [str(binary)], cwd=data_dir, env=env, stdin=subprocess.PIPE,
                stdout=subprocess.PIPE, stderr=stderr,
            )
        except OSError as exc:
            return {"error": str(exc)}

        lines = response_lines(process.stdout, started + timeout)
        try:
            initialize_sent = send(process, {
                "id": 1, "method": "initialize", "params": {
                    "protocolVersion": "2025-06-18", "capabilities": {},
                    "clientInfo": {"name": "measure-mcp", "version": "1"},
                },
            })
            initialized, initialize_received = receive(lines, 1)
            initialize_sent += send(process, {"method": "notifications/initialized"})
            sample.update(
                version=initialized["serverInfo"]["version"],
                protocol_version=initialized["protocolVersion"],
                initialize_request_bytes=initialize_sent,
                initialize_response_bytes=initialize_received,
            )
            if not sample["version"]:
                raise ValueError("MCP initialize response omitted the server version")

            tools = []
            list_sent = 0
            list_received = 0
            request_id = 2
            params = {}
            seen_cursors = set()
            while True:
                list_sent += send(process, {"id": request_id, "method": "tools/list", "params": params})
                page, page_received = receive(lines, request_id)
                list_received += page_received
                tools.extend(tool["name"] for tool in page["tools"])
                cursor = page.get("nextCursor")
                if not cursor:
                    break
                if cursor in seen_cursors:
                    raise ValueError("MCP server repeated a tools/list cursor")
                seen_cursors.add(cursor)
                params = {"cursor": cursor}
                request_id += 1
            startup_ms = (time.monotonic() - started) * 1_000
            if len(tools) != tool_count:
                raise ValueError(f"expected {tool_count} tools, got {len(tools)}")
            if len(set(tools)) != len(tools):
                raise ValueError("MCP server returned duplicate tool names")

            sample.update(
                tools=sorted(tools),
                list_request_bytes=list_sent,
                list_response_bytes=list_received,
                discovery_bytes=initialize_sent + initialize_received + list_sent + list_received,
                startup_ms=round(startup_ms, 3),
            )
            idle_started = time.monotonic()
            _, cpu_before = process_usage(process.pid)
            time.sleep(idle_seconds)
            rss, cpu_after = process_usage(process.pid)
            elapsed = time.monotonic() - idle_started
            sample.update(
                idle_rss_bytes=rss,
                idle_cpu_ms=round((cpu_after - cpu_before) * 1_000, 3),
                idle_cpu_percent=round((cpu_after - cpu_before) / elapsed * 100, 4),
            )
        except (OSError, EOFError, ValueError, KeyError, TypeError, AttributeError) as exc:
            sample["error"] = str(exc)
        finally:
            lines.close()
            try:
                process.stdin.close()
            except BrokenPipeError:
                sample.setdefault("error", "MCP server closed stdin")
            try:
                exit_code = process.wait(timeout=2)
            except subprocess.TimeoutExpired:
                process.kill()
                exit_code = process.wait()
                sample.setdefault("error", "MCP server did not exit after stdin closed")
            process.stdout.close()
            sample["exit_code"] = exit_code
            if exit_code:
                sample.setdefault("error", f"MCP server exited with code {exit_code}")
            if "error" in sample:
                stderr.seek(0)
                diagnostic = stderr.read(4096).decode(errors="replace").strip()
                if diagnostic:
                    sample["stderr"] = diagnostic
    return sample


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path, help="path to an already compiled MCP server")
    parser.add_argument("--runs", type=int, default=3, help="number of fresh processes (minimum 3)")
    parser.add_argument("--timeout", type=float, default=10, help="startup and discovery timeout in seconds")
    parser.add_argument("--idle-seconds", type=float, default=1, help="idle sampling window in seconds")
    parser.add_argument("--tools", choices=(5, 11), type=int, default=11)
    args = parser.parse_args()
    if args.runs < 3 or not (0 < args.timeout < float("inf") and 0 < args.idle_seconds < float("inf")):
        parser.error("use at least three runs and finite, positive time windows")
    if sys.platform not in ("darwin", "linux"):
        parser.error("process metrics require macOS or Linux")
    binary = args.binary.resolve()
    if not binary.is_file() or not os.access(binary, os.X_OK):
        parser.error(f"binary is not an executable file: {binary}")
    binary_bytes = binary.stat().st_size

    runs = [measure(binary, args.timeout, args.idle_seconds, args.tools) for _ in range(args.runs)]
    successful = [sample for sample in runs if "error" not in sample]
    metrics = (
        "startup_ms", "initialize_request_bytes", "initialize_response_bytes", "list_request_bytes",
        "list_response_bytes", "discovery_bytes", "idle_rss_bytes", "idle_cpu_ms", "idle_cpu_percent",
    )
    summary = {
        "successes": len(successful),
        "failures": len(runs) - len(successful),
        "versions": sorted({sample["version"] for sample in successful}),
        "tool_sets": sorted({tuple(sample["tools"]) for sample in successful}),
        "median": {
            metric: statistics.median(sample[metric] for sample in successful)
            for metric in metrics
        } if successful else {},
    }
    print(json.dumps({
        "binary": str(binary),
        "binary_bytes": binary_bytes,
        "system": platform.platform(),
        "idle_seconds": args.idle_seconds,
        "timeout_seconds": args.timeout,
        "runs": runs,
        "summary": summary,
    }, indent=2, ensure_ascii=False))
    return int(bool(summary["failures"]) or len(summary["versions"]) != 1 or len(summary["tool_sets"]) != 1)


if __name__ == "__main__":
    sys.exit(main())
