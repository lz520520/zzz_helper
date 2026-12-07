"""Verify character-specific equipment windows and per-hit effects through published operations."""

import argparse
import math
from pathlib import Path

import yaml

from seed import ALLY, SEED, isolated_server, mcp, op, save
from skills import ROOT
from training_catalog import read


def near(actual, expected):
    assert math.isclose(actual, expected, rel_tol=1e-9, abs_tol=1e-8), (actual, expected)


def controls(preview):
    items = list(preview.get("engineConditions", []))
    if preview.get("engine"):
        items.append(preview["engine"])
    for variant in preview["sets"]:
        items.extend(variant.get("additionalTriggers", []))
        if variant.get("trigger"):
            items.append(variant["trigger"])
    return {item["name"]: item for item in items}


def run(directory, app, receipt):
    data = read(directory / "inventory.json")
    scope = read(directory / "wiki" / "scope.json")["agents"]
    rules = {a["name"]: a for a in yaml.safe_load((ROOT / "res/agents.yml").read_text("utf-8"))}
    results = {}
    with isolated_server(app, receipt) as url:
        for a in data["agents"]:
            op(url, "agent_save", a)
        for name in scope:
            ref = rules[name]["rotation"]
            sets, engines = ref.get("set_triggers", {}), ref.get("engine_stacks", {})
            cfg = {"agent": name, "referenceRotation": ref["name"],
                   "fourPieceSets": sorted({k.split("/")[0] for k in sets})}
            if name == SEED:
                cfg["team"] = [{"name": ALLY, "mode": "imported"}]
            preview = op(url, "set_preview", cfg)
            assert preview == mcp(url, "set_preview", cfg)
            active = controls(preview)
            neutral = controls(op(url, "set_preview", {**cfg, "referenceRotation": "none"}))
            zero = {**cfg, "setTriggers": dict.fromkeys(sets, 0),
                    "engineConditions": {key: 0 for key in engines if "/" in key}}
            if any("/" not in key for key in engines):
                zero["engineStacks"] = 0
            inactive = controls(mcp(url, "set_preview", zero))
            results[name] = {}
            if name == "潘引壶":
                key = "好斗的阿炮/队友命中"
                if key in active:
                    assert active[key]["source"] == "ineligible" and active[key]["value"] == 0
            for key, rule in (sets | engines).items():
                state = active[key]
                assert state["source"] == "preset", (name, key, state)
                expected = rule.get("value")
                if expected is None:
                    steps = preview["weights"]["sequence"]["steps"]
                    assert len(steps) == len(rule["by_action"])
                    expected = sum(s["share"] * x for s, x in zip(steps, rule["by_action"]))
                near(state["value"], expected)
                assert neutral[key]["source"] != "preset", (name, key)
                assert inactive[key]["source"] == "input" and inactive[key]["value"] == 0
                results[name][key] = {"reference": expected, "outsideRotation": neutral[key]["source"]}
            assert results[name], name

        # This synthetic six-piece layout isolates the effect of the two EX casts.
        # Each real roll stays identical across the reference, zero and single-hit cases.
        name, set_name = "般岳", "云岿如我"
        ref = rules[name]["rotation"]
        for slot in range(1, 7):
            src = next(d for d in data["discs"] if d["slot"] == slot and d.get("level") == 15)
            disc = {k: src[k] for k in ("main", "sub", "rarity", "level", "slot")}
            disc.update(owner=name, set=set_name if slot <= 4 else "啄木鸟电音")
            op(url, "disc_save", {"disc": disc, "distinct": True})
        cfg = {"agent": name, "referenceRotation": ref["name"]}
        actual = mcp(url, "evaluate", cfg)["baseline"]["actionDamage"]
        zero = mcp(url, "evaluate", {**cfg, "setTriggers": {set_name: 0}})["baseline"]["actionDamage"]
        for i, (action, layers) in enumerate(zip(ref["actions"], [0, 1, 2])):
            single = op(url, "evaluate", {"agent": name, "actionSequence": [action],
                                         "setTriggers": {set_name: layers}})["baseline"]["actionDamage"][0]
            near(actual[i], single)
        near(actual[0], zero[0])
        assert actual[1] > zero[1] and actual[2] > zero[2]
        save(receipt, {"characters": results, "individualHits": actual, "zeroLayers": zero})
    print(len(results), "character rotations;", sum(map(len, results.values())), "equipment links; 3 standalone hit comparisons")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ("directory", "app", "receipt"):
        parser.add_argument("--" + key, type=Path, required=True)
    args = parser.parse_args()
    run(args.directory, args.app, args.receipt)
