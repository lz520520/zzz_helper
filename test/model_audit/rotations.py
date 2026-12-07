"""Replay every selected rotation with different effective skill levels, through Web and MCP."""

import argparse
import math
from pathlib import Path

import yaml

from seed import ALLY, SEED, isolated_server, mcp, op, save
from skills import ROOT, SKILLS
from training_catalog import read


def near(actual, expected):
    assert math.isclose(actual, expected, rel_tol=1e-8, abs_tol=1e-7), (actual, expected)


def run(directory, app, receipt):
    scope = read(directory / "wiki" / "scope.json")["agents"]
    agents = read(directory / "inventory.json")["agents"]
    tables = read(ROOT / "res" / "agent_skills.json")
    presets = {r["name"]: r["rotation"] for r in yaml.safe_load((ROOT / "res" / "agents.yml").read_text("utf-8")) if r.get("rotation")}
    assert set(scope) <= presets.keys()
    results = {}
    with isolated_server(app, receipt) as base:
        for a in agents:
            op(base, "agent_save", a)
        for name in scope:
            ref = presets[name]
            actions = {t["name"]: t for t in tables[name]}
            steps = ref["actions"]
            first = actions[steps[0]["technique"]]["skill"]
            config = {"agent": name, "referenceRotation": ref["name"]}
            if name == SEED:
                config["team"] = [{"name": ALLY, "mode": "imported"}]
            cases = {}
            for scenario, levels in (("低练度", dict.fromkeys(SKILLS, 1)), ("高练度", dict.fromkeys(SKILLS, 12)),
                                     ("单独提升首招", {**dict.fromkeys(SKILLS, 1), first: 12})):
                cfg = {**config, "training": {"rank": 0, "core": 6, "skills": levels}}
                report = mcp(base, "evaluate", cfg)
                weights = report["weights"]
                seq = weights["sequence"]
                assert weights["source"] == "preset" and len(steps) == len(seq["steps"]), name
                total = 0
                for selected, displayed in zip(steps, seq["steps"]):
                    t = actions[selected["technique"]]
                    row = next(r for r in t["rows"] if r["name"] == selected["stage"])
                    level = levels[t["skill"]]
                    rate = row["damage"][level - 1]
                    assert displayed["level"] == level and displayed["count"] == selected["count"]
                    near(displayed["damage"], rate)
                    total += rate * selected["count"]
                near(seq["total"], total)
                for step in seq["steps"]:
                    near(step["share"], step["count"] * step["damage"] / total)
                baseline = report["baseline"]
                near(sum(baseline["actionDamage"]), baseline["score"] * total / 100)
                assert all(v > 0 for v in baseline["actionDamage"]), (name, scenario, baseline)
                web = op(base, "set_preview", cfg)
                assert web["weights"]["sequence"] == seq, (name, scenario)
                cases[scenario] = {"coefficient": total, "baseShares": weights["shares"], "damage": sum(baseline["actionDamage"])}
            assert cases["高练度"]["coefficient"] > cases["低练度"]["coefficient"], name
            cases["停用手法"] = op(base, "set_preview", {"agent": name, "referenceRotation": "none"})["weights"]["source"]
            assert cases["停用手法"] == "default"
            results[name] = {"reference": ref["name"], "cases": cases}
    save(receipt, results)
    print(len(results), "rotations;", len(results) * 3, "independent coefficient and Web/MCP comparisons")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    for key in ("directory", "app", "receipt"):
        p.add_argument("--" + key, type=Path, required=True)
    args = p.parse_args()
    run(args.directory, args.app, args.receipt)
