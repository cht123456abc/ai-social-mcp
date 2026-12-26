"""Drive the extension fixture over stdio and report compact per-call wire costs."""

from contextlib import closing, contextmanager
import json
import os
from pathlib import Path
import re
import sqlite3
import subprocess
import sys
import time


root = Path(sys.argv[1])
home = "https://community.example/"
slot = "community"
rules = "community.rules"
origin = "community.origin"
measurements = {}
surface = None
encoding = None
if os.getenv("AI_SOCIAL_COST_TOKENIZER") == "o200k_base":
    import tiktoken
    encoding = tiktoken.get_encoding("o200k_base")


@contextmanager
def launch(binary, phase):
    global surface
    env = {"AI_SOCIAL_DATA_DIR": str(root / "data"), "EXTENSION_PHASE": phase}
    with subprocess.Popen([str(root / binary)], env=env, cwd=(root / binary).parent, stdin=subprocess.PIPE,
                          stdout=subprocess.PIPE) as server:
        request_id = 0

        def request(method, params=None, *, notify=False, metric=None):
            nonlocal request_id
            message = {"jsonrpc": "2.0", "method": method}
            if params is not None:
                message["params"] = params
            if not notify:
                request_id += 1
                message["id"] = request_id
            payload = (json.dumps(message, separators=(",", ":")) + "\n").encode()
            started = time.monotonic()
            server.stdin.write(payload)
            server.stdin.flush()
            if notify:
                return None
            raw = server.stdout.readline()
            assert raw, f"{phase}: no response to {method}"
            response = json.loads(raw)
            assert response.get("id") == request_id and "error" not in response, response
            if metric:
                sample = measurements.setdefault(metric, dict(calls=0, request_bytes=0, response_bytes=0, elapsed_ms=0))
                sample["calls"] += 1
                sample["request_bytes"] += len(payload)
                sample["response_bytes"] += len(raw)
                sample["elapsed_ms"] = round(sample["elapsed_ms"] + (time.monotonic() - started) * 1000, 3)
                if encoding:
                    sample["wire_tokens"] = sample.get("wire_tokens", 0) + sum(
                        len(encoding.encode_ordinary(frame.decode())) for frame in (payload, raw))
            return response["result"]

        def call(name, *, metric=None, code=None, **inputs):
            params = {"name": "social_" + name, "arguments": inputs}
            result = request("tools/call", params, metric=metric)["structuredContent"]
            assert result.get("code") == code, (phase, name, result)
            return result

        try:
            request("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                                   "clientInfo": {"name": "extension-check", "version": "1"}})
            request("notifications/initialized", notify=True)
            listing = request("tools/list", {}, metric=phase + ".tools_list")
            assert sorted(t["name"] for t in listing["tools"]) == [
                "social_browser", "social_connect", "social_inspect", "social_run", "social_task"
            ], listing
            if surface is None:
                surface = listing
            assert surface == listing, phase
            yield call
        finally:
            server.stdin.close()
            try:
                status = server.wait(timeout=5)
            except subprocess.TimeoutExpired:
                server.kill()
                server.wait()
                raise
            assert status == 0, (phase, status)


def expect_capabilities(call, actions):
    result = call("inspect", platform=slot)
    assert sorted(result.get("capabilities", [])) == sorted(actions), result
    assert result.get("data", {}).get("home") == home, result


def explore(call, key, *, expected=False, metric=None):
    result = call("browser", platform=slot, action="open", url=home + "rules", metric=metric)
    assert result["data"]["text"] == "Community rules", result
    args = {} if key is None else {"business": rules, "key": key}
    result = call("browser", platform=slot, action="close", metric=metric, **args)
    evidence = result["data"]
    assert evidence["closed"] and bool(evidence.get("evolution")) == expected, result
    if expected:
        assert evidence["evolution"]["count"] == 3, result


def read_rules(call, *, discover=False, metric=None):
    if discover:
        result = call("inspect", platform=slot, action=rules, metric=metric)
        assert result["data"]["effect"] == "read", result
    result = call("run", platform=slot, action=rules, metric=metric)
    assert result["data"]["section"] == "rules", result


with launch("stock-empty", "stock") as call:
    assert not call("inspect").get("data", {}).get("platforms")
    call("run", platform=slot, action=rules, code="unsupported")

with launch("empty", "seed") as call:
    initial = call("inspect")
    assert not initial.get("data", {}).get("platforms"), initial
    connected = call("connect", platform=slot, url=home, metric="connect")
    assert connected["data"]["connected"], connected

with launch("empty", "explore") as call:
    expect_capabilities(call, [])
    call("run", platform=slot, action=rules, code="unsupported")
    explore(call, None)
    explore(call, "one", metric="explore")
    explore(call, "one")
    explore(call, "two")
    # Reporting after an unopened/failed exploration cannot count as success.
    call("browser", platform=slot, action="open", url=home + "invalid", code="page_changed")
    result = call("browser", platform=slot, action="close", business=rules, key="incomplete")
    assert not result["data"]["closed"] and "evolution" not in result["data"], result
    explore(call, "three", expected=True)
    call("browser", platform=slot, action="decline", business=rules)
    explore(call, "four")

with launch("first", "first") as call:
    expect_capabilities(call, [rules])
    read_rules(call, discover=True, metric="first_discovery_and_read")
    read_rules(call, metric="known_read")
    explore(call, "covered")

with launch("second", "second") as call:
    expect_capabilities(call, [rules, origin])
    read_rules(call)
    result = call("run", platform=slot, action=origin)
    assert result["data"]["same_origin"], result

with launch("managed", "managed") as call:
    expect_capabilities(call, [rules, origin])
    action = "item.archive"
    assert call("inspect", platform=slot)["data"]["browser_actions"] == [action]
    managed = call("inspect", platform=slot, action=action)["data"]
    assert managed["tool"] == "social_browser" and managed["url"] == home + "items"
    assert managed["authorize"]["values"] == ["id"] and managed["verify"]["action"] == "verify"
    call("run", platform=slot, action=action, code="unsupported")

with launch("stale", "stale") as call:
    failure = call("run", platform=slot, action=rules, code="page_changed")
    assert failure["next"] == "explore" and failure["submission"] == "not_sent", failure
    page = call("browser", platform=slot, action="open", url=home + "rules")
    assert page["data"]["text"] == "Community rules"
    delivered = call("browser", platform=slot, action="close", business=rules, key="stale")
    assert delivered["next"] == "deliver_then_repair" and "evolution" not in delivered["data"]
    assert call("run", platform=slot, action=origin)["data"]["same_origin"]

with launch("modified", "modified") as call:
    expect_capabilities(call, [rules, origin])
    assert call("run", platform=slot, action=rules)["data"] == {"section": "rules", "revision": 2}
    assert call("run", platform=slot, action=origin)["data"]["same_origin"]

with launch("removed-one", "removed_one") as call:
    expect_capabilities(call, [origin])
    call("run", platform=slot, action=rules, code="unsupported")
    assert call("run", platform=slot, action=origin)["data"]["same_origin"]
    explore(call, "removed-one")

with launch("removed-all", "removed_all") as call:
    expect_capabilities(call, [])
    explore(call, "removed-all")

with launch("restored", "restored") as call:
    expect_capabilities(call, [rules])
    read_rules(call, metric="restored_read")
    explore(call, "covered-after-restore")

db = root / "data" / "tasks.sqlite"
with closing(sqlite3.connect(db)) as ledger:
    rows = ledger.execute("SELECT platform,home,ready,busy_until FROM connected_platforms").fetchall()
    assert rows == [(slot, home, 1, 0)], rows
    count, digests, declines = ledger.execute(
        "SELECT count(*),count(CASE WHEN length(task_key)=64 THEN 1 END),count(declined) "
        "FROM browser_usage WHERE platform=? AND business=?", (slot, rules)).fetchone()
    assert (count, digests, declines) == (6, 6, 1), (count, digests, declines)
    # Advance only the synthetic records across the silence window without sleeping.
    with ledger:
        ledger.execute(
            "UPDATE browser_usage SET completed=completed-?, "
            "prompted=prompted-?,declined=declined-? WHERE platform=?",
            (31 * 86400, 31 * 86400, 31 * 86400, slot),
        )

with launch("removed-all", "after_silence") as call:
    explore(call, "one")
    explore(call, "two")
    explore(call, "three", expected=True)

# The normal entry uses the v3 directory. Seed only disposable accounts and
# receipts so each removed site can still be looked up as a connected home.
def discover(call, name):
    info = call("inspect", platform=name)
    details = {}
    for action in info.get("capabilities", []) + info["data"].get("browser_actions", []):
        details[action] = call("inspect", platform=name, action=action)["data"]
    return info, details


with launch(Path("release/ai-social-mcp"), "standalone") as call:
    sites = {name: discover(call, name) for name in call("inspect")["data"]["platforms"]}

# Product contracts are independent of the withdrawal comparison below.
for name, terms in {
    "x": ["首页", "280", "受众", "id", "提交证据"],
    "douyin": ["MP4", "仅自己可见", "preflight_only", "published", "card_"],
    "wechat_channels": ["公开", "位置", "preflight_only", "published", "matched_receipt"],
    "xiaohongshu": ["1–18", "仅互关好友可见", "is_ai_generated", "关联作品证据"],
}.items():
    detail = sites[name][1]["post.publish"]
    assert detail["tool"] == "social_run" and detail["verify"]["tool"] == "social_task"
    assert all(term in json.dumps(detail, ensure_ascii=False) for term in terms), name
managed = sites["xiaohongshu"][1]["video.delete"]
assert managed["tool"] == "social_browser" and "resume_task" in managed["resume"]
assert managed["authorize"]["values"] == ["video_id", "title", "published", "owner_id"]
assert managed["verify"]["action"] == "verify" and "本人主页" in managed["verify"]["note"]

source = root / "production"
registry = source / "internal/platforms/registry.go"
original = registry.read_text()
packages = re.findall(r'^\s*(\w+)\.Platform\(\),', original, re.M)
assert len(packages) == len(sites)
with closing(sqlite3.connect(root / "data/v3/tasks.sqlite")) as ledger, ledger:
    for name, (info, _) in sites.items():
        ledger.execute("INSERT INTO connected_platforms VALUES(?,?,1,0)", (name, info["data"]["home"]))
        receipt = dict(task_id=name, platform=name, state="verified", submission="verified", receipt="demo")
        ledger.execute("INSERT INTO tasks(id,result) VALUES(?,?)", (name, json.dumps(receipt).encode()))

withdrawn = []
for package in packages:
    folder = registry.parent / package
    folder.rename(root / "withdrawn")
    try:
        registry.write_text("".join(line for line in original.splitlines(True)
                                    if f'/platforms/{package}"' not in line and
                                    line.strip() != package + ".Platform(),"))
        subprocess.run(["go", "build", "-o", root / "without", "."], cwd=source, check=True)
        with launch("without", "without_" + package) as call:
            assert set(call("inspect")["data"]["platforms"]) == set(sites)
            removed = []
            for name, baseline in sites.items():
                current = discover(call, name)
                if current == baseline:
                    continue
                assert current[0]["data"]["home"] == baseline[0]["data"]["home"]
                assert not current[1] and not current[0]["data"].get("read_pages")
                assert call("task", task_id=name)["receipt"] == "demo"
                removed.append(name)
            assert len(removed) == 1, removed
            withdrawn.extend(removed)
    finally:
        (root / "withdrawn").rename(folder)
        registry.write_text(original)
assert sorted(withdrawn) == sorted(sites)

first_lines = len((root / "first.go").read_text().splitlines())
print(json.dumps({
    "first_extension": {"files": 2, "site_source_lines": first_lines,
                        "registry_source_delta": len((root / "registered.go").read_text().splitlines())
                        - len((root / "empty.go").read_text().splitlines()),
                        "core_files": 0, "edit_and_build_seconds": float(sys.argv[2])},
    "second_extension": {"files": 1, "site_source_delta": len((root / "second.go").read_text().splitlines())
                         - first_lines, "core_files": 0, "edit_and_build_seconds": float(sys.argv[3])},
    "withdrawn": withdrawn,
    "wire_cost": measurements,
    "ledger": {"registrations": len(rows), "distinct_completed_reports": count, "declines": declines},
}, ensure_ascii=False, indent=2))
