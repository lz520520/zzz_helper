"""Reconcile embedded training through Web/MCP with public level tables and recorded white stats."""

import argparse
from collections import Counter
import html
import json
import math
from pathlib import Path
import re

from seed import SEED, isolated_server, mcp, op, save
from training_catalog import read


def components(document, kind):
    return [json.loads(c["data"]) for m in document["modules"] for c in m["components"]
            if c["component_id"] == kind]


def plain(value):
    return " ".join(html.unescape(re.sub("<[^>]+>", "", value)).split())


def verify_station_conflicts(directory, conflicts):
    # This separate optimizer publishes both its raw weapon stats and growth implementation.
    # Use its table and coefficients for each disputed cell, independently of the Go model.
    public = directory/"public"
    records = read(public/"optimizer-allStat_gen.json")["wengine"]
    ts = (public/"optimizer-wengine.ts").read_text("utf-8")
    atk = json.loads(re.search(r"const atk_multiplier = (\[[\s\S]+?\]) as const", ts)[1].replace(",\n]", "\n]"))
    assert "0.8922 * ascension" in ts and "1 + 0.3 * ascension" in ts
    loc = read(public/"locs.json")
    names = {loc["zh-cn"][w["ItemName"]]: loc["en"][w["ItemName"]]
             for w in read(public/"weapons.json").values() if w["ItemName"] in loc["en"] and w["ItemName"] in loc["zh-cn"]}
    key = lambda value: re.sub("[^a-z0-9]", "", value.lower())
    by_name = {key(k):v for k,v in records.items()}
    for point in conflicts:
        w = by_name[key(names[point["engine"]])]
        stage = point["promotion"]
        if point["field"] == "attack":
            expected = int(w["base_statvalue"]*(1+atk[point["level"]]/10000+.8922*stage))
        else:
            expected = w["second_statvalue"]*(1+.3*stage)
            if point["field"] in ("critical_rate","energy_regen_bonus"):
                expected *= 100
        assert math.isclose(point["calculated"],expected,abs_tol=.00001), (point,w)
        point["numericCrossCheck"] = round(expected,6)


def check(directory, app, receipt):
    inventory = read(directory / "inventory.json")
    scope = read(directory / "wiki" / "scope.json")
    avatars = read(directory / "public" / "avatars.json")
    agents = {a["name"]: a for a in inventory["agents"]}
    results = {"characters": {}, "engines": {}, "sourceConflicts": [], "scenarios": {}}
    totals = Counter()
    with isolated_server(app, receipt) as base:
        # No account, local edits, or YAML next to the executable can provide these rules.
        for name in scope["agents"]:
            a = agents[name]
            raw = avatars[str(a["gameId"])]
            observed = []
            for level, stage, core in [(1,0,0),(20,1,2),(20,2,2),(60,5,6)]:
                response = mcp(base, "training_preview", {"agent": name, "training": {
                    "level":level,"promotion":stage,"core":core}})
                for prop, key in [("11101","hp"),("12101","attack"),("13101","defense")]:
                    expected = (raw["BaseProps"][prop] + (level-1)*raw["GrowthProps"][prop]//10000
                                + raw["PromotionProps"][stage].get(prop,0) + raw["CoreEnhancementProps"][core].get(prop,0))
                    assert response["character"][key] == expected, (name,level,stage,key,response["character"][key],expected)
                observed.append([level,stage,core,response["character"]["hp"]])
                totals["characterTrainingCases"] += 1
            results["characters"][name] = {"training": observed, "white": {}}
        # For each weapon, compare the independently transcribed pre/post promotion anchors with actual Web output.
        for name, ident in scope["engines"].items():
            doc=read(directory / "wiki" / f"{ident}.json")
            rows=components(doc,"role_ascension")[0]["list"]
            checked=0
            for row in rows:
                match=re.search(r"(10|20|30|40|50)",row["tab_name"])
                if not match:
                    continue
                level=int(match[1])
                for post,label in [(0,"突破前"),(1,"突破后")]:
                    stage=level//10-1+post
                    values={v["key"]:plain(v["value"]) for v in row.get("attr",[])}
                    r=op(base,"training_preview",{"agent":SEED,"training":{"engine":{
                        "name":name,"level":level,"promotion":stage,"rank":1}}})["engine"]["attributes"]
                    for which in ("基础","高级"):
                        text=values.get(label+which,"").replace("％","%")
                        point=re.search(r"(\d+(?:\.\d+)?)\s*(%)?",text)
                        if not point: continue
                        value=float(point[1])
                        pct=bool(point[2])
                        primary="defense" if "基础防御" in values.get(label+"基础","") else "attack"
                        field=primary if which=="基础" else next((k for k in r if k!=primary),None)
                        if field is None:raise ValueError((name,text,r))
                        actual=r[field]*(100 if pct else 1)
                        # The station displays rounded percent stats (one decimal) and integer flat stats.
                        tolerance=.050001 if pct else (.500001 if which=="高级" else .000001)
                        if abs(value-actual)>tolerance:
                            results["sourceConflicts"].append({"engine":name,"level":level,"promotion":stage,
                                "field":field,"station":value,"calculated":round(actual,5)})
                        checked+=1
            assert checked>=10,(name,checked)
            totals["engineStationFields"]+=checked
            results["engines"][name]={"stationFields":checked,"equippedChecks":[]}
        for a in agents.values():
            op(base,"agent_save",a)
        for name in scope["agents"]:
            a=agents[name]
            r=mcp(base,"training_preview",{"agent":name})
            main=next(iter((a.get("engineDetail") or {}).get("main",[])),{})
            for key in ("hp","attack","defense"):
                white=a.get("recorded",{}).get("base",{}).get(key)
                if white is None:continue
                measured=r["character"][key]
                if ("攻击" if key=="attack" else "防御" if key=="defense" else "生命") in main.get("name",""):
                    measured+=int(main["value"].replace(",",""))
                assert white==measured,(name,key,white,measured)
                results["characters"][name]["white"][key]=white
                totals["recordedWhiteFields"]+=1
        for a in agents.values():
            name=a.get("engine")
            if name not in scope["engines"] or a.get("engineLevel")!=60:continue
            row=op(base,"training_preview",{"agent":SEED,"training":{"engine":{
                "name":name,"level":60,"rank":a["engineRank"]}}})["engine"]["attributes"]
            main=next(iter((a.get("engineDetail") or {}).get("main",[])),{})
            if main:
                key="defense" if "防御" in main["name"] else "attack"
                assert row[key]==int(main["value"]),(name,row,main)
                totals["recordedEnginePrimaries"]+=1
            results["engines"][name]["equippedChecks"].append(a["name"])
        for name in ("般岳","仪玄"):
            r=mcp(base,"evaluate",{"agent":name})
            actual=float(agents[name]["panel"]["贯穿力"])
            # Equipped discs have to be present when checking the full converted panel.
            for disc in agents[name]["recorded"]["discs"]:
                op(base,"disc_save",{"disc":{**disc,"owner":name},"distinct":True})
            r=mcp(base,"evaluate",{"agent":name})
            assert abs(r["baseline"]["panel"]["sheer_force"]-actual)<=1,(name,actual,r["baseline"]["panel"])
            results["scenarios"][name]={"recordedSheer":actual,"calculatedSheer":r["baseline"]["panel"]["sheer_force"]}
        base_moves=mcp(base,"agent_read",{"name":SEED})["skills"]
        for level in (1,12):
            r=mcp(base,"set_preview",{"agent":SEED,"team":[{"name":"零号·安比","mode":"imported"}],
                "fourPieceSets":["拂晓生花"],"training":{"skills":{"basic_attack":level}}})
            pct=sum(v for k,v in r["weights"]["shares"].items() if k.startswith("basic"))
            results["scenarios"][f"seedBasic{level}"]=pct
        assert math.isclose(results["scenarios"]["seedBasic1"],.356617,abs_tol=1e-6)
        assert math.isclose(results["scenarios"]["seedBasic12"],.525883,abs_tol=1e-6)
        assert mcp(base,"agent_read",{"name":SEED})["skills"]==base_moves
    verify_station_conflicts(directory,results["sourceConflicts"])
    results["totals"]=dict(totals)
    save(receipt,results)
    print(dict(totals),"encyclopedia discrepancies",len(results["sourceConflicts"]))


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    for flag in ("directory","app","receipt"):
        parser.add_argument("--"+flag,type=Path,required=True)
    args=parser.parse_args()
    check(args.directory,args.app,args.receipt)
