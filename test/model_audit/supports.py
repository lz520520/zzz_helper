"""Verify conditional team models using the shipped HTTP and MCP operations."""

import argparse
import copy
import math
from pathlib import Path

from seed import isolated_server, mcp, op, save
from training_catalog import read


ROBIN, WAN = "知更鸟", "挽昼"


def close(actual, expected):
    assert math.isclose(actual, expected, rel_tol=1e-9, abs_tol=1e-7), (actual, expected)


def run(directory, app, receipt):
    snapshot = read(directory / "inventory.json")
    roster = {a["name"]: a for a in snapshot["agents"]}
    results = {}
    with isolated_server(app, receipt) as url:
        main_profile = op(url, "profile_add", {"label":"战绩对照"})["id"]
        for name in (WAN, ROBIN):
            op(url, "agent_save", roster[name])
        for disc in snapshot["discs"]:
            if disc.get("owner") in (WAN, ROBIN):
                op(url, "disc_save", {"disc": {k: v for k, v in disc.items() if k not in ("id", "image")}, "distinct": True})

        def check(name, mode, expected, actor=WAN, windows=None, search=False, **options):
            config = {"agent": actor, "team": [{"name": ROBIN, "mode": mode, "combatWindows": windows or {}, **options}]}
            preview = op(url, "team_preview", config)
            report = mcp(url, "evaluate", config)
            rows = {e["name"].removeprefix(ROBIN + " · "): e["buff"] for e in preview.get("effects", []) if e["name"].startswith(ROBIN + " · ")}
            assert preview.get("effects", []) == report.get("teamEffects", [])
            assert preview["members"][0].get("panelInputs") == report["teamLoadouts"][0].get("panelInputs")
            if search:
                best=mcp(url,"optimize",{**config,"slots":[4],"minLevel":15})
                assert preview.get("effects", []) == best.get("teamEffects", [])
                assert preview["members"][0]["panelInputs"] == best["teamLoadouts"][0]["panelInputs"]
            for rule, (stat, number) in expected.items():
                close(rows.get(rule, {}).get(stat, 0), number)
            results[name] = {"effects": rows, "inputs": preview["members"][0].get("panelInputs", []), "score": report["baseline"]["score"]}

        recorded = roster[ROBIN]
        level = {s["kind"]:s["level"] for s in recorded["skills"]}
        # These values come independently from this 3.4 record and the public skill table.
        hp = recorded["recorded"]["final"]["hp"]
        core_bonuses = (.10,.117,.133,.15,.167,.183,.20)
        def steps(hp):
            return min(10,max(0,math.floor((hp-16000)/1000+1e-9)))
        def defense(hp, special, beat=True):
            return steps(hp)*(47+3*(special-1))*(1.25 if beat else 1)
        check("recorded-equipment","imported", {"守护咏叹":("defense",defense(hp,level["special_attack"])),
              "激昂咏叹":("common_damage_bonus",core_bonuses[level["core_skill"]-1])})
        close(next(p for p in results["recorded-equipment"]["inputs"] if p["name"]=="守护咏叹")["value"],hp)
        for grade, bonus in enumerate(core_bonuses):
            op(url, "profile_add", {"label":"核心等级对照 "+str(grade)})
            op(url, "agent_save", roster[WAN])
            altered = copy.deepcopy(recorded)
            skill = next(s for s in altered["skills"] if s["kind"]=="core_skill")
            skill["level"], skill["items"] = grade + 1, []
            op(url,"agent_save",altered)
            check("isolated-core-"+str(grade),"imported",{"激昂咏叹":("common_damage_bonus",bonus)})
        op(url,"profile_switch",{"id":main_profile})
        graduate_hp=mcp(url,"evaluate",{"agent":ROBIN,"training":{"level":60,"core":6}})["baseline"]["panel"]["hp"]
        special=12+2*(recorded["rank"]>=3)+2*(recorded["rank"]>=5)
        check("graduate-equipped","max", {"守护咏叹":("defense",defense(graduate_hp,special)),"激昂咏叹":("common_damage_bonus",.20)})
        check("graduate-no-beat","max", {"守护咏叹":("defense",defense(graduate_hp,special,False)),"激昂咏叹":("common_damage_bonus",.20)}, windows={"重音节拍":False})
        check("graduate-no-shield","max", {"守护咏叹":("defense",defense(graduate_hp,special)),"激昂咏叹":("common_damage_bonus",0)}, windows={"激昂咏叹":False})
        check("graduate-no-concerto","max", {"守护咏叹":("defense",0),"激昂咏叹":("common_damage_bonus",.20)}, windows={"守护咏叹":False})

        # Independently measure the same inventory without slot 4 as a primary
        # agent, then compare the teammate swap in both training modes.
        op(url,"profile_add",{"label":"四号位空缺对照"})
        op(url,"agent_save",recorded)
        for d in snapshot["discs"]:
            if d.get("owner")==ROBIN and d["slot"]!=4:
                op(url,"disc_save",{"disc":{k:v for k,v in d.items() if k not in ("id","image")},"distinct":True})
        without_slot={}
        for mode,training in [("imported",{}),("max",{"level":60,"core":6})]:
            without_slot[mode]=mcp(url,"evaluate",{"agent":ROBIN,"training":training})["baseline"]["panel"]["hp"]
        op(url,"profile_switch",{"id":main_profile})
        for mode,trained_special in [("imported",level["special_attack"]),("max",special)]:
            name=mode+"-remove-slot-4"
            check(name,mode,{"守护咏叹":("defense",defense(without_slot[mode],trained_special))},
                  discOverrides=[{"slot":4,"id":""}],search=True)
            panel=next(p for p in results[name]["inputs"] if p["name"]=="守护咏叹")
            close(panel["value"],without_slot[mode])
            assert panel["units"]==steps(without_slot[mode])

        # New isolated account has no imported panels, discs or weapons.
        op(url, "profile_add", {"label":"支援机制对照"})
        op(url, "agent_save", {"name":WAN,"level":60,"specialty":"armorer","element":"fire","base":{"defense":1200,"sharp_crit_damage":1.5}})
        op(url, "agent_save", {"name":"击破测试","specialty":"stun","base":{"attack":1100},"element":"ice"})
        synthetic = {"name":ROBIN, "level":30,"rank":0,"specialty":"defense","element":"ether",
                     "skills":[{"kind":"special_attack","level":1}, {"kind":"core_skill","level":1,
                     "items":[{"title":"测试专用","text":"激昂咏叹状态，造成的伤害提升11%"}]}]}
        for hp, units in [(16999,0),(17000,1),(25999,9),(26000,10),(28000,10)]:
            op(url,"agent_save",{**synthetic,"base":{"hp":hp,"attack":800}})
            check("HP-"+str(hp),"imported",{"守护咏叹":("defense",units*47*1.25),"激昂咏叹":("common_damage_bonus",.10)})
        check("stun-recipient-L30","imported",{"重音共振":("attack",440)},"击破测试")
        check("stun-recipient-graduate","max",{"重音共振":("attack",800)},"击破测试")
        for rank, maximum in [(2,1000),(3,1075),(5,1150)]:
            op(url,"agent_save",{**copy.deepcopy(synthetic),"rank":rank,"base":{"hp":12000,"attack":800}})
            check("graduate-below-threshold-M"+str(rank),"max",{"守护咏叹":("defense",0)})
            check("graduate-M"+str(rank),"max",{"守护咏叹":("defense",maximum),"影画一":("defense_reduction",.2),"影画二":("damage_resistance",-.15)},outGameBuff={"hp":26000})
        check("mindscape-windows-disabled","max",{"影画一":("defense_reduction",0),"影画二":("damage_resistance",0)},
              windows={"影画一减防":False,"影画二穿抗":False})
    save(receipt,results)
    print(f"Verified {len(results)} support scenarios through Web and MCP")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for flag in ("directory","app","receipt"):
        parser.add_argument("--"+flag,type=Path,required=True)
    args=parser.parse_args()
    run(args.directory,args.app,args.receipt)
