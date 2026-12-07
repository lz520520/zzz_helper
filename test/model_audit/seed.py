"""Exercise the shipped Web/MCP entry points on isolated copies of local game data."""

import argparse
import copy
from contextlib import contextmanager
import json
import math
import os
from pathlib import Path
import socket
import subprocess
import time
import urllib.request
import uuid


SEED = "「席德」"
ALLY = "零号·安比"
WOOD, DAWN, ENGINE = "啄木鸟电音", "拂晓生花", "机巧心种"
REFER = {"agent": SEED, "team": [{"name": ALLY, "mode": "imported"}],
         "fourPieceSets": [WOOD, DAWN], "twoPieceSets": ["折枝剑歌"]}
HTTP = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def request(base, path, payload):
    req = urllib.request.Request(base + path, data=json.dumps(payload).encode(),
                                 headers={"Content-Type": "application/json", "Accept": "application/json, text/event-stream"})
    with HTTP.open(req, timeout=20) as response:
        return json.load(response)


def op(base, name, payload):
    return request(base, "/api/op/" + name, payload)


def mcp(base, name, payload):
    reply = request(base, "/mcp", {"jsonrpc": "2.0", "id": 1, "method": "tools/call",
                                   "params": {"name": name, "arguments": payload}})["result"]
    if reply.get("isError"):
        raise ValueError(reply["content"])
    return reply.get("structuredContent") or json.loads(reply["content"][0]["text"])


def save(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def freeze(base, path):
    # Deliberately export only modeling inputs, never account identities or login data.
    ws = op(base, "workspace", {})
    agents = [op(base, "agent_read", {"name": a["name"]}) for a in ws["agents"]]
    snapshot = {"agents": agents, "discs": ws["discs"], "setDescriptions": ws.get("setDescriptions", {})}
    save(path, snapshot)
    return snapshot


def seed_profile(base, data, label, basic=None, rank=None):
    profile = op(base, "profile_add", {"label": label})
    for a in data["agents"]:
        if a["name"] not in (SEED, ALLY):
            continue
        a = copy.deepcopy(a)
        if a["name"] == SEED:
            if basic is not None:
                next(s for s in a["skills"] if s["kind"] == "basic_attack")["level"] = basic
            if rank is not None:
                a["rank"] = rank
        op(base, "agent_save", a)
    for d in data["discs"]:
        if d.get("owner") in (SEED, ALLY):
            disc = {k: v for k, v in d.items() if k not in ("id", "image")}
            op(base, "disc_save", {"disc": disc, "distinct": True})
    return profile["id"]


def observe(base, config):
    r = mcp(base, "evaluate", config)
    p = op(base, "set_preview", config)
    triggers = {s["name"]: [s["trigger"]["value"], s["trigger"]["source"]]
                for s in p["sets"] if s.get("trigger")}
    engine = p.get("engine")
    return {"weights": r["weights"]["shares"], "source": r["weights"]["source"], "reason": r["weights"]["reason"],
            "score": r["baseline"]["score"], "moveShares": r["baseline"].get("moveShares"),
            "sets": triggers, "engine": [engine["value"], engine["source"]] if engine else None}


def isolated_server(app, destination, web=None):
    tmp = destination.parent.resolve() / ("run-" + uuid.uuid4().hex)
    tmp.mkdir(parents=True)
    flags = ["-db", str(tmp / "isolated.db"), "-conf", str(tmp / "empty")]
    if web is not None:
        flags.extend(["-web", str(web.resolve())])
    return server_in(app, tmp, flags)


@contextmanager
def server_in(app, directory, flags=()):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    base = f"http://127.0.0.1:{port}"
    with (directory / "server.log").open("wb") as log:
        args = [str(app.resolve()), "-listen", f"127.0.0.1:{port}", *flags]
        proc = subprocess.Popen(args, stdout=log, stderr=log, cwd=directory,
                                creationflags=subprocess.CREATE_NO_WINDOW if os.name == "nt" else 0)
        try:
            for _ in range(80):
                try:
                    op(base, "profile_list", {})
                    break
                except OSError:
                    if proc.poll() is not None:
                        raise RuntimeError(f"Isolated application exited during startup, code {proc.returncode}. See {log.name}")
                    time.sleep(.1)
            else:
                raise TimeoutError("Local application did not start within eight seconds")
            yield base
        finally:
            proc.terminate()
            proc.wait(timeout=10)


def run(app, data, destination, check_current=False):
    with isolated_server(app, destination) as base:
        a = seed_profile(base, data, "A")
        rows = {"A": observe(base, REFER)}
        b = seed_profile(base, data, "B")
        rows["B"] = observe(base, REFER)
        op(base, "profile_switch", {"id": a})
        op(base, "weights_save", {"agent": SEED, "scenario": "默认", "shares": {"ultimate": 1}, "reason": "此账号只测试终结技"})
        rows["A_override"] = observe(base, REFER)
        op(base, "profile_switch", {"id": b})
        rows["B_after_override"] = observe(base, REFER)
        rows["no_attack_ally"] = observe(base, {**REFER, "team": []})
        rows["zero_triggers"] = observe(base, {**REFER, "engineStacks": 0, "setTriggers": {WOOD: 0, DAWN: 0}})
        seed_profile(base, data, "basic-1", basic=1)
        rows["basic_1"] = observe(base, REFER)
        seed_profile(base, data, "mindscape-0", rank=0)
        rows["rank_0"] = observe(base, REFER)
        if check_current:
            op(base, "profile_switch", {"id": b})
            rows["hand_disabled"] = observe(base, {**REFER, "referenceRotation": "none"})
            rows["hand_custom"] = observe(base, {**REFER, "scenario": "持续站场"})
            rows["basic_1_override"] = observe(base, {**REFER, "training": {"skills": {"basic_attack": 1}}})
            rows["original_after_training"] = observe(base, REFER)
            # MCP estimates, human settings via Web, and explicit inputs are independent layers.
            hand = {"agent": SEED, "scenario": "持续站场", "shares": {"basic": 1}, "reason": "本场景只用普攻"}
            mcp(base, "weights_save", hand)
            mcp(base, "set_trigger_save", {"agent": SEED, "scenario": "持续站场", "set": WOOD,
                                           "value": 1.5, "reason": "测试循环内的平均层数"})
            rows["hand_agent"] = observe(base, {**REFER, "scenario": "持续站场"})
            op(base, "weights_save", {**hand, "shares": {"special": 1}})
            op(base, "set_trigger_save", {"agent": SEED, "scenario": "持续站场", "set": WOOD,
                                          "value": 0, "reason": "本次测试关闭四件效果"})
            rows["hand_user"] = observe(base, {**REFER, "scenario": "持续站场"})
            rows["hand_input"] = observe(base, {**REFER, "scenario": "持续站场", "moveShares": {"dodge": 1},
                                                 "setTriggers": {WOOD: 1}})
            op(base, "profile_switch", {"id": a})
            rows["other_account_hand"] = observe(base, {**REFER, "scenario": "持续站场"})
        save(destination, rows)
        for k, row in rows.items():
            basic = 100 * sum(v for m, v in row["weights"].items() if m.startswith("basic"))
            print(k, row["source"], "unknown" if row["source"] == "default" else round(basic, 4),
                  row["sets"], row["engine"], round(row["score"], 3))
        assert rows["A"] == rows["B"] == rows["B_after_override"]
        assert rows["A_override"]["weights"] == {"ultimate": 1}
        return rows


def verify(rows):
    assert rows["original_after_training"] == rows["B"]
    assert rows["basic_1_override"]["weights"] == rows["basic_1"]["weights"]
    assert math.isclose(rows["basic_1_override"]["score"], rows["basic_1"]["score"], rel_tol=1e-12)
    for name, heavy, part1, part2 in [("B", 333.8, 1057.4, 1979.4), ("basic_1", 166.6, 528.3, 989.4)]:
        coefficients = {"basic.slaughter": 2 * heavy, "basic.downfall": 3 * (part1 + part2),
                        "special.ex": 2 * 1305.4, "ultimate": 6204.7}
        for move, damage in coefficients.items():
            assert math.isclose(rows[name]["weights"][move], damage / sum(coefficients.values()), abs_tol=1e-10), (name, move)
        assert rows[name]["sets"] == {WOOD: [2, "preset"], DAWN: [1, "preset"]}
        assert rows[name]["engine"] == [2, "preset"]
    assert rows["rank_0"]["weights"] == rows["B"]["weights"]
    assert rows["rank_0"]["moveShares"]["basic.downfall"] < rows["B"]["moveShares"]["basic.downfall"]
    assert rows["no_attack_ally"]["source"] == "default"
    assert rows["no_attack_ally"]["sets"] == {WOOD: [1, "generic"], DAWN: [1, "generic"]}
    assert rows["no_attack_ally"]["engine"] == [1, "generic"]
    assert rows["A_override"]["engine"] == [1, "generic"]
    assert rows["zero_triggers"]["sets"] == {WOOD: [0, "input"], DAWN: [0, "input"]}
    assert rows["zero_triggers"]["engine"] == [0, "input"]
    for name in ("hand_disabled", "hand_custom", "other_account_hand"):
        assert rows[name]["weights"] == {"other": 1} and rows[name]["source"] == "default"
        assert rows[name]["sets"] == rows["no_attack_ally"]["sets"]
        assert rows[name]["engine"] == [1, "generic"]
    for name, source, move, stacks in (("hand_agent", "agent", "basic", 1.5),
                                        ("hand_user", "user", "special", 0),
                                        ("hand_input", "input", "dodge", 1)):
        assert rows[name]["weights"] == {move: 1} and rows[name]["source"] == source
        assert rows[name]["sets"][WOOD] == [stacks, source]


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", default="http://127.0.0.1:34119")
    parser.add_argument("--snapshot", type=Path, required=True, help="Private local JSON, reused when present")
    parser.add_argument("--app", type=Path, required=True)
    parser.add_argument("--receipt", type=Path, required=True)
    parser.add_argument("--verify", action="store_true", help="Assert the corrected training and eligibility behavior")
    args = parser.parse_args()
    data = json.loads(args.snapshot.read_text(encoding="utf-8")) if args.snapshot.exists() else freeze(args.source, args.snapshot)
    rows = run(args.app, data, args.receipt, args.verify)
    if args.verify:
        verify(rows)
