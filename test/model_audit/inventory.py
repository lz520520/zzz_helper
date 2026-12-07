"""Replay a private inventory against embedded models and compare constrained searches."""

import argparse
from collections import Counter
import json
import math
from pathlib import Path
import yaml

from seed import ALLY, SEED, isolated_server, mcp, op, save


def run(app, snapshot, scope, receipt, reference=False):
    catalog = Path(__file__).resolve().parents[2] / "res" / "agents.yml"
    rotations = {a["name"]: a["rotation"]["name"] for a in yaml.safe_load(catalog.read_text("utf-8")) if a.get("rotation")}
    source_discs = snapshot["discs"]
    max_level = [d for d in source_discs if d.get("level") == 15]
    scoped_ids = {d["id"]:d["set"] for d in max_level}
    assert len(scoped_ids)==len(max_level) and "" not in scoped_ids
    assert scoped_ids==scope["discInstances"], "Frozen physical inventory does not match the audited scope"
    results = {"counts": {"agents": len(scope["agents"]), "engineTypes": len(scope["engines"]),
                         "level15Instances": len(max_level), "sets": len(scope["sets"])},
               "sets": {}, "agents": {}, "comparisons": {}}
    with isolated_server(app, receipt) as base:
        # Release defaults must exist before importing any record or saved rule.
        empty = op(base, "workspace", {})
        assert not empty["discs"] and not empty["agents"]
        assert set(scope["sets"]) <= set(empty["sets"]), set(scope["sets"]) - set(empty["sets"])
        for a in snapshot["agents"]:
            op(base, "agent_save", a)
        replay_ids={}
        for d in source_discs:
            disc = {k: v for k, v in d.items() if k not in ("id", "image")}
            saved=op(base, "disc_save", {"disc": disc, "distinct": True})
            replay_ids[d["id"]]=saved["id"]
        imported = op(base, "workspace", {})["discs"]
        def signature(d):
            return (d["set"], d["slot"], d.get("owner"), d.get("level"),
                    json.dumps([d.get("main"), d.get("sub"), d.get("subUpgrades")], sort_keys=True))
        assert Counter(map(signature, source_discs)) == Counter(map(signature, imported)), "physical disc changed during replay"
        by_id={d["id"]:d for d in imported}
        assert len(set(replay_ids.values()))==len(source_discs)
        for d in max_level:
            assert signature(d)==signature(by_id[replay_ids[d["id"]]])
        results["counts"]["verifiedPhysicalInstances"]=len(max_level)
        for name in scope["agents"]:
            r = mcp(base, "evaluate", {"agent": name})
            assert math.isfinite(r["baseline"]["score"]) and r["baseline"]["score"] > 0, name
            assert not any("二件效果未建模" in w for w in r["discFree"].get("warnings",[]) if any(s in w for s in scope["sets"])), name
            results["agents"][name] = {"score": r["baseline"]["score"], "weights": r["weights"]["source"],
                                       "basis": r["discFree"]["source"], "warnings": r.get("warnings", [])}
        input_seed = {"agent": SEED, "team": [{"name": ALLY, "mode": "imported"}]}
        preview = op(base, "set_preview", {**input_seed, "fourPieceSets": list(scope["sets"])})
        for row in preview["sets"]:
            results["sets"][row["name"]] = {key: row[key] for key in
                ("source", "twoGain", "fourGain", "note", "trigger", "additionalTriggers") if key in row}
        for name in scope["agents"]:
            team = input_seed["team"] if name == SEED else [{"name":"知更鸟","mode":"max"}] if name == "挽昼" else []
            selection = op(base, "set_preview", {"agent":name,"team":team})["candidates"]
            worn = Counter(d["set"] for d in source_discs if d.get("owner") == name)
            four = set(selection["four"]) | {s for s, n in worn.items() if n >= 4}
            two = set(selection["two"]) | {s for s, n in worn.items() if 2 <= n < 4}
            if name == SEED:
                four.update(["啄木鸟电音","河豚电音","激素朋克"])
                two.update(["折枝剑歌","啄木鸟电音","雷暴重金属"])
            four, two = sorted(four.intersection(scoped_ids.values())), sorted(two.intersection(scoped_ids.values()))
            assert four and two, (name,selection)
            # The server prunes occupied discs and physically identical representatives.
            config = {"agent":name, "fourPieceSets":four, "twoPieceSets":two, "team":team,
                      "minLevel":15, "includeOccupied":False}
            if reference:
                config["referenceRotation"] = rotations[name]
            fixed = op(base,"set_preview",config)
            if reference:
                assert fixed["weights"]["source"] == "preset", (name, fixed["weights"])
            options = [d for d in max_level if d["set"] in four + two and not d.get("unverified") and d.get("owner","") in ("",name)]
            missing = sorted(set(range(1,7)) - {d["slot"] for d in options})
            try:
                result = mcp(base, "optimize", config)
            except ValueError as err:
                if not missing or "号位没有符合占用和过滤条件" not in str(err):
                    raise
                results["comparisons"][name] = {"config":config, "fixed":fixed["sets"],"missingSlots":missing,
                                                 "evaluated":0,"winner":None}
                continue
            rows = result["setComparisons"]
            best = result.get("alternative")
            if best:
                assert all(d and d["level"] == 15 and d.get("owner", "") in ("", name) for d in best["discs"])
                assert math.isclose(best["score"],max(r["bestScore"] for r in rows if "bestScore" in r))
            results["comparisons"][name] = {"config":config, "fixed":fixed["sets"],"pairResults":rows, "score":best and best["score"],
                "original":result["baseline"]["score"], "evaluated":result["evaluated"],
                "warnings":result.get("warnings",[]), "winner":best and best["sets"]}
        save(receipt, results)
    print(results["counts"])
    print("Evaluated agents", sum("score" in a for a in results["agents"].values()))
    assert set(results["comparisons"]) == set(scope["agents"])
    print("Compared set candidates for",len(results["comparisons"]),"agents;",
          sum(r["winner"] is not None for r in results["comparisons"].values()),"had a legal six-piece build")
    for name in (SEED,"挽昼"):
        result = results["comparisons"][name]
        print(name, result["winner"], result.get("score"), "searches", result["evaluated"])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for flag in ("app","snapshot","scope","receipt"):
        parser.add_argument("--"+flag,type=Path,required=True)
    parser.add_argument("--reference", action="store_true", help="Use each character's named action sequence")
    args = parser.parse_args()
    run(args.app, json.loads(args.snapshot.read_text(encoding="utf-8")),
        json.loads(args.scope.read_text(encoding="utf-8")), args.receipt, args.reference)
