"""Check every in-scope engine's five refinements and exercise its passive in a clean install."""

import argparse
from collections import Counter
import math
from pathlib import Path
import re

from growth import components, plain
from seed import ENGINE, isolated_server, mcp, op, save
from training_catalog import read


FIVE = re.compile(r"\d+(?:\.\d+)?%?(?:\s*[/／]\s*\d+(?:\.\d+)?%?){4}")
PANEL = {"hp": 10000, "attack": 1000, "defense": 1000, "impact": 100, "energy_regen": 1.2,
         "anomaly_mastery": 100, "anomaly_proficiency": 410, "critical_rate": .12,
         "critical_damage": .50, "sharp_crit_damage": 1.5}


def wiki_vectors(doc):
    tables = components(doc, "multi_table")[0]["tables"]
    cells = [plain(cell).replace("％", "%") for table in tables for row in table["row"] for cell in row]
    body = next(cell for cell in cells if FIVE.search(cell))
    vectors = set()
    for match in FIVE.finditer(body):
        values = [float(v) for v in re.findall(r"\d+(?:\.\d+)?", match[0])]
        percent = "%" in match[0] or body[match.end():].lstrip().startswith("%")
        vectors.add(tuple(round(v / (100 if percent else 1), 8) for v in values))
    return body, vectors


def compare_sources(rule, doc):
    body, published = wiki_vectors(doc)
    modeled = set()
    if rule["name"] == ENGINE:
        # Rank tables for this discrete two-stack engine predate independent windows.
        for extract in (lambda s: s["inGame"]["critical_rate"],
                        lambda s: s["stacks"]["perStack"]["electric_damage_bonus"],
                        lambda s: s["stacks"]["atMax"][0]["inGame"]["defense_reduction"]):
            modeled.add(tuple(extract(s) for s in rule["stars"]))
    for condition in rule.get("conditions", []):
        for bonus in condition["bonuses"]:
            for values in bonus["stats"].values():
                if len(values) == 5:
                    modeled.add(tuple(round(abs(v), 8) for v in values))
                else:
                    assert len(values) == 1 and rule["name"] == "日冕遗蜕"
                    assert "暴击率提升20%" in body and values == [.2]
    if rule["name"] == "啜泣摇篮":
        steps = next(c for c in rule["conditions"] if c["key"] == "持续命中")
        modeled.add(tuple(round(steps["max"]*v, 8) for v in steps["bonuses"][0]["stats"]["common_damage_bonus"]))
    assert modeled == published, (rule["name"], "missing", published-modeled, "unexpected", modeled-published)
    return len(published)


def add(target, stats, scale=1):
    for key, value in stats.items():
        target[key] = target.get(key, 0) + scale * value


def assert_number(a, b, label):
    assert math.isclose(a, b, rel_tol=1e-8, abs_tol=1e-8), (*label, a, b)


def select_wearer(rule, roster):
    conds = rule.get("conditions", [])
    named = {c["wearer"] for c in conds if c.get("wearer")}
    elements = {c["wearerElement"] for c in conds if c.get("wearerElement")}
    elements.update(elt for c in conds for b in c["bonuses"] for elt in b.get("elements", []))
    eligible = [a for a in roster if a["specialty"] == rule["specialty"]]
    return max(eligible, key=lambda a: (a["name"] in named, a["element"] in elements,
                                        a.get("engine") == rule["name"], a.get("level") == 60))


def matched(move, bonus):
    moves = bonus.get("moves")
    return not moves or move in moves or move.split(".")[0] in moves or "*" in moves


def resolve(rule, wearer, rank, levels, move, base_ap):
    """Assemble manually injected phase stats, independent from Go's equipment calculation."""
    panel, combat, gates = {}, {}, []
    if wearer["specialty"] != rule["specialty"]:
        return panel, combat
    if rule["name"] == ENGINE:
        star = rule["stars"][rank-1]
        add(combat, star["inGame"])
        count = levels[ENGINE]
        add(combat, star["stacks"]["perStack"], count)
        if count == star["stacks"]["limit"]:
            for bonus in star["stacks"]["atMax"]:
                if matched(move, bonus):
                    add(combat, bonus["inGame"])
    for c in rule.get("conditions", []):
        if c.get("wearer", wearer["name"]) != wearer["name"] or c.get("wearerElement", wearer["element"]) != wearer["element"]:
            continue
        for b in c["bonuses"]:
            if not matched(move, b) or b.get("elements") and wearer["element"] not in b["elements"]:
                continue
            n = levels.get(rule["name"]+"/"+c["key"], 1)
            if b.get("atStacks"):
                n = int(n >= b["atStacks"])
            values = {s: vs[min(len(vs), rank)-1]*n for s, vs in b["stats"].items()}
            if b.get("minAP"):
                gates.append((b["minAP"], values))
            else:
                add(panel if b.get("panel") else combat, values)
    for minimum, values in gates:
        if base_ap + panel.get("anomaly_proficiency", 0) + combat.get("anomaly_proficiency", 0) >= minimum:
            add(combat, values)
    return panel, combat


def exercise(url, rule, wearer, rank, levels, move, white, ap, label):
    name = rule["name"]
    agent = {k: wearer[k] for k in ("name", "specialty", "element")}
    nominal = {**PANEL, "anomaly_proficiency": ap}
    identity = {**agent, "level": 60, "rank": 0}
    op(url, "agent_save", {**identity, "base": nominal, "engine": name, "engineRank": rank, "engineLevel": 60})
    config = {"agent": agent["name"], "moveShares": {move: 1}}
    trigger_input = {"engineConditions": levels}
    if name == ENGINE:
        trigger_input = {"engineStacks": levels[name]} if agent["specialty"] == rule["specialty"] else {}
    actual = mcp(url, "evaluate", {**config, **trigger_input})
    # Rebuild the same white stats without an equipped engine. Inject the expected
    # bonuses using independent Web inputs, then compare against equipment handling.
    bonus, combat = resolve(rule, agent, rank, levels, move, ap + white.get("anomaly_proficiency", 0))
    manual = {**nominal}
    add(manual, white)
    add(manual, bonus)
    op(url, "agent_save", {**identity, "base": manual})
    expected = op(url, "evaluate", {**config, "buff": combat})["baseline"]
    got = actual["baseline"]
    where = (name, rank, label, move, agent["name"])
    assert_number(got["score"], expected["score"], (*where, "score"))
    for key in got["panel"].keys() | expected["panel"].keys():
        assert_number(got["panel"].get(key, 0), expected["panel"].get(key, 0), (*where, "panel", key))
    # Single-move common damage is already represented in the rotation average.
    # Other scoped stats are visible on the named move, including buildup and daze.
    observed = dict(got["combat"])
    for key, value in got.get("moveBonuses", {}).get(move, {}).items():
        if key != "common_damage_bonus":
            observed[key] = observed.get(key, 0) + value - expected.get("moveBonuses", {}).get(move, {}).get(key, 0)
    for key in observed.keys() | expected["combat"].keys():
        assert_number(observed.get(key, 0), expected["combat"].get(key, 0), (*where, "combat", key))
    for condition in actual.get("engineConditions", []):
        if condition["source"] == "ineligible":
            assert condition["value"] == 0, where
        else:
            assert_number(condition["value"], levels[condition["name"]], (*where, condition["name"]))
    return round(got["score"], 5)


def check(directory, app, receipt):
    scope = read(directory / "wiki" / "scope.json")
    roster = [a for a in read(directory / "inventory.json")["agents"] if a.get("specialty") and a.get("element")]
    results, counts = {}, Counter()
    with isolated_server(app, receipt) as url:
        installed = {rule["name"]: rule for rule in op(url, "workspace", {})["engineRules"]}
        for name, ident in scope["engines"].items():
            rule = installed[name]
            vectors = compare_sources(rule, read(directory / "wiki" / f"{ident}.json"))
            wearer = select_wearer(rule, roster)
            other = next(a for a in roster if a["specialty"] != rule["specialty"] and a["specialty"] == ("attack" if rule["specialty"]!="attack" else "stun"))
            white = op(url, "training_preview", {"agent": wearer["name"], "training": {"engine":
                       {"name": name, "rank": 1, "level": 60}}})["engine"]["attributes"]
            conds = rule.get("conditions", [])
            maximum = {name+"/"+c["key"]: c["max"] for c in conds if c.get("max")}
            if name == ENGINE:
                maximum = {name: 2}
            off = dict.fromkeys(maximum, 0)
            scoped = sorted({m for c in conds for b in c["bonuses"] for m in b.get("moves", [])})
            if name == ENGINE:
                scoped = ["basic", "ultimate"]
            move = scoped[0] if scoped else "basic"
            cases = [(f"rank{rank}", wearer, rank, maximum, move, 410) for rank in range(1, 6)]
            cases.extend([("zero", wearer, 1, off, move, 410), ("ineligible", other, 1, maximum, move, 410)])
            cases.extend(("only "+key, wearer, 1, {**off, key: limit}, move, 410) for key, limit in maximum.items() if len(maximum)>1)
            cases.extend(("below "+key, wearer, 1, {**maximum, key: limit-1}, move, 410) for key, limit in maximum.items() if limit>1)
            cases.extend(("scope "+m, wearer, 1, maximum, m, 410) for m in scoped[1:]+(["other"] if scoped else []))
            if any(b.get("minAP") for c in conds for b in c["bonuses"]):
                # Drive the same 375 threshold from both sides with the window off.
                cases.extend(("AP "+str(v), wearer, 1, off, "basic", v-white.get("anomaly_proficiency",0)) for v in (374,375))
            if any(c.get("wearer") for c in conds):
                alt = next(a for a in roster if a["specialty"]==wearer["specialty"] and a["name"]!=wearer["name"])
                cases.append(("different eligible wearer", alt, 1, maximum, move, 410))
            result = {key: exercise(url, rule, a, rank, windows, m, white, ap, key)
                      for key, a, rank, windows, m, ap in cases}
            results[name] = {"entry": ident, "wearer": wearer["name"], "publishedVectors": vectors, "cases": result}
            counts.update({"engineTypes":1, "refinements":5, "publishedVectors":vectors, "runtimeCases":len(result)})
    save(receipt, {"totals":dict(counts), "engines":results})
    print(dict(counts))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for flag in ("directory", "app", "receipt"):
        parser.add_argument("--"+flag, type=Path, required=True)
    args = parser.parse_args()
    check(args.directory, args.app, args.receipt)
