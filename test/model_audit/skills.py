"""Compare public action tables, the shipped skill preview, and actual Web/MCP scoring."""

import argparse
from collections import Counter
from decimal import Decimal
import html
import math
from pathlib import Path
import re
import yaml

from growth import components, plain
from seed import SEED, isolated_server, mcp, op, save
from skill_evidence import NAMED_ROWS, published_curves
from training_catalog import read


SKILLS = ("basic_attack", "special_attack", "chain_attack", "dodge", "assist")
ROOT = Path(__file__).resolve().parents[2]


def near(left, right):
    assert math.isclose(left, right, rel_tol=1e-9, abs_tol=1e-8), (left, right)


def source_sample(document, actions):
    """Read one directly comparable single-hit row without the catalog importer's parsing code."""
    by_name = {a["name"]: a for a in actions}
    for tab in components(document, "role_talent")[0]["list"]:
        for item in tab["children"]:
            action = by_name.get(plain(item["title"]))
            if not action:
                continue
            values = {}
            for group in item.get("growth") or []:
                if not str(group["name"]).isdigit():
                    continue
                level = int(group["name"])
                for table in group["children"]:
                    if table["name"].strip() != "伤害倍率":
                        continue
                    for row in table["row"]:
                        for cell in row:
                            if not isinstance(cell, str):
                                continue
                            text = html.unescape(re.sub(r"<[^>]*>", "\n", cell))
                            for label, number in re.findall(r"(?:^|\n)\s*([^<>:\n：]*?)伤害倍率\s*[：:]\s*(\d+(?:\.\d+)?)\s*[%％](?=\s*(?:\n|$))", text):
                                stage = label.strip() or "合计"
                                values.setdefault(stage, {}).setdefault(level, set()).add(Decimal(number))
            for row in action["rows"]:
                points = values.get(row["name"], {})
                if not set(range(1,13)) <= points.keys() or any(len(v) != 1 for v in points.values()) or not row.get("damage"):
                    continue
                return action["name"], row["name"], {k: float(next(iter(v))) for k,v in points.items()}
    raise AssertionError("Missing independent single-hit source anchor")


def check(directory, app, receipt):
    actors = read(directory/"inventory.json")["agents"]
    scope = read(directory/"wiki"/"scope.json")["agents"]
    catalog = read(ROOT/"res"/"agent_skills.json")
    rules = {a["name"]:a for a in yaml.safe_load((ROOT/"res"/"agents.yml").read_text("utf-8"))}
    assert set(scope) <= catalog.keys()
    result = {"agents": {}, "specialCases": {}}
    totals = Counter()
    with isolated_server(app, receipt) as base:
        for actor in actors:
            op(base, "agent_save", actor)
        for name, ident in scope.items():
            actions = catalog[name]
            t_name, stage, source = source_sample(read(directory/"wiki"/f"{ident}.json"), actions)
            by_name = {a["name"]: a for a in actions}
            actor = next(a for a in actors if a["name"]==name)
            named = NAMED_ROWS.get((actor["gameId"],t_name,stage,"damage"))
            if named:
                pairs = published_curves(read(directory/"public"/"skills"/f"{actor['gameId']}.json"))
                curve, = [rates for rates,action,field in pairs[(by_name[t_name]["skill"],"damage")] if (action,field)==named]
                for level, value in source.items():
                    if abs(value-curve[level-1])>.051:
                        source[level]=curve[level-1]
                        totals["namedGameDataAnchors"] += 1
            for level in range(1,17):
                training = {"skills": dict.fromkeys(SKILLS, level)}
                if rules[name].get("max_potential"):
                    training["potential"] = 1
                preview = op(base, "training_preview", {"agent":name, "training":training})
                active = [t for t in preview["techniques"] if t["skill"] != "core_skill"]
                assert len(active) == len(actions)
                for t in active:
                    original = by_name[t["name"]]
                    assert t["level"]==level and t["move"]==original["move"] and t["skill"]==original["skill"]
                    assert len(t["rows"])==len(original["rows"])
                    for row,expected in zip(t["rows"],original["rows"]):
                        assert row["name"]==expected["name"]
                        for field in ("damage","daze","abloom","flare","polarity","summon"):
                            ref = expected.get("awakened"+field.title(),expected.get(field,[None]*16))[level-1]
                            if field == "damage" and ref is not None:
                                for rank,factor in sorted(expected.get("rankMultiplier",{}).items(), key=lambda v:-int(v[0])):
                                    if actor.get("rank",0) >= int(rank):
                                        ref *= factor
                                        break
                            assert row.get(field)==ref,(name,t["name"],row["name"],level,field,ref,row)
                            totals["publishedNumbers"] += ref is not None
                        if t["name"]==t_name and row["name"]==stage and level in source:
                            near(row["damage"],source[level])
                            totals["independentSourceFields"] += 1
                totals["levelPreviews"] += 1
                if any(t.get("minPotential") for t in actions):
                    original = op(base, "training_preview", {"agent":name,"training":{**training,"potential":0}})
                    available = {t["name"]:t for t in original["techniques"]}
                    for t in actions:
                        if t.get("minPotential"):
                            assert t["name"] not in available
                        for row in t["rows"]:
                            if row.get("awakenedDamage"):
                                shown=next(r for r in available[t["name"]]["rows"] if r["name"]==row["name"])
                                for field in ("damage","daze"):
                                    near(shown[field],row[field][level-1])
                                    totals["unawakenedFields"] += 1
                    totals["unawakenedPreviews"] += 1
            extra=next((t for t in actions if t.get("minPotential")),None)
            if extra:
                step={"technique":extra["name"],"stage":extra["rows"][0]["name"],"count":1}
                for potential in (0,1):
                    cfg={"agent":name,"actionSequence":[step],"training":{"potential":potential,"skills":{extra["skill"]:1}}}
                    if potential:
                        near(mcp(base,"evaluate",cfg)["weights"]["sequence"]["total"],extra["rows"][0]["damage"][0])
                    else:
                        try:
                            mcp(base,"evaluate",cfg)
                        except ValueError as error:
                            assert "潜能" in str(error)
                        else:
                            raise AssertionError((name,step))
            # Compare a homogeneous action to the independently selected pure-move model.
            # Named techniques and aftershocks have further multipliers. Use an
            # unmodified stage for this equivalence and test tagged hits separately.
            scoped = rules[name].get("combat_effects", []) + rules[name].get("aftershocks", [])
            action,row=next((t,r) for element in (actor["element"],None) for t in actions
                if t.get("element")==element and not t.get("minPotential") for r in t["rows"] if r.get("damage") and r["damage"][11] and not r.get("awakenedDamage")
                and not any(t["name"] in f.get("techniques",[]) and
                            (not f.get("stages") or r["name"] in f["stages"]) for f in scoped))
            config={"agent":name,"training":{"skills":{action["skill"]:12}}}
            if actor["specialty"]=="anomaly":
                config["model"]="direct"
            step={"technique":action["name"], "stage":row["name"], "count":3, "element":actor["element"]}
            ranked=mcp(base,"evaluate",{**config,"actionSequence":[step]})
            original=op(base,"evaluate",{**config,"moveShares":{action["move"]:1}})
            seq=ranked["weights"]["sequence"]
            near(seq["total"],3*row["damage"][11])
            near(ranked["baseline"]["actionDamage"][0], original["baseline"]["score"]*seq["total"]/100)
            result["agents"][name]={"actions":len(actions),"publicAnchor":[t_name,stage],"scoredAction":step["technique"]}
            totals["scoredActors"] += 1

        basic="普通攻击：霜蕊轮舞"
        uses=[{"technique":basic,"stage":stage,"count":1,"element":el} for stage,el in (("一段","physical"),("三段","electric"))]
        inputs={"agent":SEED,"actionSequence":uses}
        before=mcp(base,"evaluate",inputs)
        after=op(base,"evaluate",{**inputs,"buff":{"electric_damage_bonus":1}})
        old,new=before["baseline"]["actionDamage"],after["baseline"]["actionDamage"]
        near(old[0],new[0])
        assert new[1]>old[1]
        for report in (before,after):
            near(sum(report["baseline"]["actionDamage"]),report["baseline"]["score"]*report["weights"]["sequence"]["total"]/100)
        result["specialCases"]["mixedElement"]={"before":old,"electricBonus":new}
        for change in ({"moveShares":{"basic":1}},{"model":"anomaly"},{"actionSequence":[{**uses[0],"element":""}]},
                       {"actionSequence":[{**uses[0],"stage":"不存在"}]},{"actionSequence":[{**uses[0],"count":0}]}):
            try:
                mcp(base,"evaluate",{**inputs,**change})
            except ValueError:
                totals["invalidInputsRejected"] += 1
            else:
                raise AssertionError(change)
        for scene in ("默认","支援突击接地动与山摇·怒"):
            w=op(base,"set_preview",{"agent":"般岳","scenario":scene})["weights"]
            assert (w["source"]=="preset")==(scene!="默认"), (scene,w)
            result["specialCases"][scene]=w["source"]
    result["totals"]=dict(totals)
    save(receipt,result)
    print(dict(totals))


if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    for key in ("directory","app","receipt"):
        p.add_argument("--"+key,type=Path,required=True)
    a=p.parse_args()
    check(a.directory,a.app,a.receipt)
