"""Compare the six public mindscapes to training, conditional attacks and party scoring."""

import argparse
import math
from pathlib import Path
import re

from growth import components, plain
from rotations import near
from seed import isolated_server, mcp, op, save
from skills import SKILLS
from training_catalog import read


def station_ranks(document):
    ranks = {}
    for component in components(document, "double_col_table"):
        for table in component["tables"]:
            for left, right, *_ in table["row"]:
                match = re.match(r"(?:LEVEL|等级)\s*([1-6])", plain(left), re.I)
                if match:
                    text = plain(right)
                    assert text
                    ranks[int(match[1])] = {"name": plain(left)[match.end():].strip(),
                                            "published": "影画效果未揭示" not in text}
    assert set(ranks) == set(range(1, 7)), ranks
    return ranks


def run(directory, app, receipt):
    scope = read(directory/"wiki"/"scope.json")["agents"]
    actors = {a["name"]: a for a in read(directory/"inventory.json")["agents"]}
    result = {"agents": {}, "cases": {}, "unrevealed": {}}
    with isolated_server(app, receipt) as url:
        directory_rows = {r["name"]: r for r in op(url,"model_catalog",{}) if r["kind"] == "agent"}
        for actor in actors.values():
            op(url, "agent_save", actor)
        for name, ident in scope.items():
            actor = actors[name]
            ranks = station_ranks(read(directory/"wiki"/f"{ident}.json"))
            missing = [k for k,v in ranks.items() if not v["published"]]
            entry = directory_rows[name]
            shown = [int(match[1]) for gap in entry.get("gaps", []) if (match := re.match(r"影画 (\d+) ·", gap))]
            assert sorted(shown) == sorted(missing), (name, shown, missing)
            assert entry["status"] == ("partial" if missing else "modeled"), (name, entry)
            if missing:
                export = read(directory/"public"/"skills"/f"{actor['gameId']}.json")
                assert all("hidden" in export["Talent"][str(k)]["Desc"].lower() for k in missing)
                result["unrevealed"][name] = missing
            source_skills = {s["kind"]: s["level"] for s in actor["skills"]}
            levels = {}
            for rank in range(7):
                cfg = {"agent": name, "training": {"rank": rank}}
                preview = op(url, "training_preview", cfg)
                assert preview["rank"] == rank
                bonus = lambda m: 2*(int(m>=3)+int(m>=5))
                for key in SKILLS:
                    if source_skills.get(key):
                        expected = min(16, max(1, source_skills[key]+bonus(rank)-bonus(actor.get("rank",0))))
                        assert preview["skills"][key] == expected, (name,rank,key)
                assert preview["skills"].get("core_skill") == source_skills.get("core_skill")
                # Hold the action and underlying training fixed across mindscapes. A reference
                # with its own upper rank limit must not silently change this comparison.
                technique = next(t for t in preview["techniques"] if t["skill"]=="basic_attack" and
                                 any(r.get("damage",0)>0 for r in t["rows"]))
                row = next(r for r in technique["rows"] if r.get("damage",0)>0)
                step = {"technique":technique["name"],"stage":row["name"],"count":1,
                        "element":technique.get("element") or actor["element"]}
                build = mcp(url, "evaluate", {**cfg, "referenceRotation":"none","actionSequence":[step]})
                near(build["weights"]["sequence"]["total"], row["damage"])
                value = build["baseline"]["actionDamage"][0]
                assert math.isfinite(value) and value>0
                levels[rank] = {"effectiveBasicLevel":preview["skills"]["basic_attack"], "exampleDamage":value}
            result["agents"][name] = {"stationRanks":ranks, "training":levels,"rankNotes":preview.get("rankNotes",{})}

        def cfg(short,rank,**extra):
            name=next(n for n in scope if short in n)
            return {"agent":name,"training":{"rank":rank,"core":6,"skills":dict.fromkeys(SKILLS,12)},**extra}

        def one(config,name,stage,count=1,element=None):
            step={"technique":name,"stage":stage,"count":count}
            if element:
                step["element"]=element
            return mcp(url,"evaluate",{**config,"actionSequence":[step]})

        for role,name,stage,rank,coef,count in (
                ("席德","影画：重戮激光","单束",6,165,3), ("扳机","影画：破甲凶弹","单发",6,1200,1),
                ("伊芙琳","影画：月辉丝·弦","单次",6,375,1), ("叶瞬光","影画：明灯愿追击","单次",6,1500,1),
                ("奥菲丝","影画：激光追击","单次",6,250,1), ("琉音","影画：余音","单次",6,480,1),
                ("扳机","影画：断离","单次",4,200,1), ("可琳","影画：电锯充能引爆","每层",6,3,40),
                ("柚叶","影画：强力炮弹","单发",6,300,2), ("爱丽丝","影画：决胜追击","单次",6,3300,6),
                ("零号","影画：电磁涡流","单次",6,1000,1), ("莱特","影画：火焰冲击","单次",6,250,1),
                ("耀嘉音","影画：强攻支援附伤","单次",4,300,1),
                ("诺姆","影画：失衡导弹","单发",6,200,1), ("赛斯","影画：感电终结一击","附加",6,500,1),
                ("希格莉德","影画：枪势溢出","单次",1,100,1), ("希格莉德","影画：敛枪余击","第一段",6,80,1),
                ("希格莉德","影画：敛枪余击","第二段",6,90,1), ("希格莉德","影画：敛枪余击","第三段",6,100,1)):
            config=cfg(role,rank,model="direct") if role=="爱丽丝" else cfg(role,rank)
            report=one(config,name,stage,count)
            observed=report["weights"]["sequence"]["total"]
            near(observed,coef*count)
            try:
                one(cfg(role,rank-1),name,stage,count)
            except ValueError as e:
                assert "影画" in str(e)
            else:
                raise AssertionError((role,name,"rank gate"))
            result["cases"][name+stage]=observed

        def check(key,a,b):
            near(a,b)
            result["cases"][key]=a

        # Compare independently scored direct hits with deposits, including a repeated
        # discharge and one mark after the last release. No attack bonus is applied twice.
        def step(t,s="合计",n=1):
            return {"technique":t,"stage":s,"count":n,"element":"fire"}
        steps=[step("普通攻击：斩棘","一段"),step("普通攻击：执旌·聚锋"),step("普通攻击：斩棘","毁伤"),
               step("终结技：「此愿，重塑万象」",n=2),step("强化特殊技：焚夜·长暗终焉")]
        for rank in (0,2,4,6):
            for first in ([False,True] if rank>=4 else [False]):
                windows={"首次聚锋加成":first} if rank>=4 else {}
                inp=cfg("挽昼",rank,actionSequence=steps)
                direct=mcp(url,"evaluate",{**inp,"combatWindows":{**windows,"烬灭结算":False}})["baseline"]["actionDamage"]
                report=mcp(url,"evaluate",{**inp,"combatWindows":{**windows,"烬灭结算":True}})
                build=report["baseline"]
                factor=1.35 if rank>=2 else 1
                stored=factor*((.30 if rank>=2 else 0)*direct[0]+.60*direct[1]+.40*direct[2])
                stored+=.60*direct[3]*(factor+(.65/2 if first else 0))*(1.8 if rank==6 else 1)
                check(f"烬痕释放-影画{rank}-首次{first}",build["storedDamage"][3],stored)
                for i,d in enumerate(direct):
                    near(build["actionDamage"][i],d+(stored if i==3 else 0))
                check(f"烬灭段伤与排名-影画{rank}-首次{first}",
                      build["score"]*report["weights"]["sequence"]["total"]/100,sum(direct)+stored)
        for rank in (0,6):
            for level in (1,12,16):
                config=cfg("照",rank)
                config["training"]["skills"]["basic_attack"]=level
                r=one(config,"普通攻击：最终裁决","每秒蓄力附伤",5)
                check(f"照蓄力五秒-{rank}-{level}",r["weights"]["sequence"]["total"],5*(12+level)*(1.4 if rank==6 else 1))
                with_hp=one({**config,"buff":{"hp":1500}},"普通攻击：最终裁决","每秒蓄力附伤",5)["baseline"]
                hp=r["baseline"]["combat"]["hp"]
                check(f"照局内生命附伤-{rank}-{level}",with_hp["score"]/r["baseline"]["score"],(hp+1500)/hp)
                base=r["baseline"]
                delta=one({**config,"outGameBuff":{"hp":1000}},"普通攻击：最终裁决","合计")["baseline"]
                expected=(math.floor(delta["panel"]["hp"]/1000)-math.floor(base["panel"]["hp"]/1000))*.014*(1.25 if rank==6 else 1)
                check(f"照初始生命暴击-{rank}-{level}",delta["combat"]["critical_rate"]-base["combat"]["critical_rate"],expected)
        named=cfg("爱丽丝",6,model="direct")
        alice=one(named,"影画：决胜追击","单次")["baseline"]
        new=one({**named,"buff":{"anomaly_proficiency":90}},"影画：决胜追击","单次")["baseline"]
        check("决胜追击按局内精通",new["score"]/alice["score"],new["combat"]["anomaly_proficiency"]/alice["combat"]["anomaly_proficiency"])
        check("决胜追击必暴",alice["actionBonuses"][0]["critical_rate"],1)
        for rank,core in ((0,0),(4,3),(6,6)):
            for allies in ([],[{"name":cfg("般岳",0)["agent"],"mode":"imported"}]):
                inp=cfg("露西亚娜",rank,team=allies)
                inp["training"]["core"]=core
                on=mcp(url,"evaluate",{**inp,"combatWindows":{"加油":True}})["baseline"]
                off=mcp(url,"evaluate",{**inp,"combatWindows":{"加油":False}})["baseline"]
                summon=on["summon"]
                check(f"亲卫加油倍率-{rank}-{len(allies)}",(summon["attack"]-off["summon"]["attack"])/(on["combat"]["attack"]-off["combat"]["attack"]),1.4+.1*core)
                assert ("inheritedCritRate" in summon)==bool(allies)
                assert any(v["technique"]=="影画：亲卫队落地爆炸" for v in summon["hits"])==(rank==6)
                for h in summon["hits"]:
                    near(h["baseDamage"],summon["attack"]*h["multiplier"]/100)
        for rank in (5,6):
            inp=cfg("卢西娅",rank)
            a=one(inp,"强化特殊技：死神协奏曲·破晓","[合唱]额外")["baseline"]
            b=one({**inp,"buff":{"hp":1500}},"强化特殊技：死神协奏曲·破晓","[合唱]额外")["baseline"]
            check(f"合唱最后一击生命附伤-{rank}",b["score"]/a["score"],b["combat"]["hp"]/a["combat"]["hp"])
        for role,name,stage,stat,rank,gain,window in (
                ("柚叶","支援突击：夹心硬糖射击","合计","common_damage_bonus",4,.30,{}),
                ("耀嘉音","和弦","追加音簇","critical_rate",6,.80,{"咏叹华彩":True}),
                ("爱芮","普通攻击：绝对音准","强化蓄力攻击","ether_damage_bonus",6,.40,{"妄想时刻":True}),
                ("卢西娅","强化特殊技：死神协奏曲·破晓","合计","critical_damage",6,.30,{"涌泉":True}),
                ("南宫羽","普通攻击：可爱地雷飞天撞","一段","buildup_bonus",4,.35,{})):
            def action(rank):
                config=cfg(role,rank,model="direct",combatWindows=window)
                report=one(config,name,stage,element=actors[config["agent"]]["element"])
                b=report["baseline"]
                move=report["weights"]["sequence"]["steps"][0]["move"]
                return (b.get("actionBonuses") or [b.get("moveBonuses",{}).get(move,{})])[0].get(stat,0)
            check("影画限定招式-"+role,action(rank)-action(rank-1),gain)

        t="强化特殊技：震律齐鸣"
        for rank,coef in ((0,140),(5,140),(6,280)):
            config=cfg("知更鸟",rank)
            hp=one(config,t,"额外")
            atk=one(config,t,"合计")
            near(hp["weights"]["sequence"]["total"],coef)
            health=hp["baseline"]["combat"]["hp"]
            boosted=one({**config,"buff":{"hp":1000}},t,"额外")
            check(f"震律额外随生命-{rank}",boosted["baseline"]["score"]/hp["baseline"]["score"],(health+1000)/health)
            check(f"震律本体随攻击-{rank}",one({**config,"buff":{"hp":1000}},t,"合计")["baseline"]["score"],atk["baseline"]["score"])
            bonus=hp["baseline"]["actionBonuses"][0].get("critical_rate",0)
            check(f"震律强制暴击-{rank}",bonus,1 if rank==6 else 0)
            steps=[{"technique":t,"stage":s,"count":1} for s in ("合计","额外")]
            mixed=mcp(url,"evaluate",{**config,"actionSequence":steps})["baseline"]
            check(f"震律完整重击-{rank}",sum(mixed["actionDamage"]),hp["baseline"]["actionDamage"][0]+atk["baseline"]["actionDamage"][0])
        for rank,damage in enumerate((227,245,263,281,299,317,335)):
            config=cfg("希希芙",2)
            config["training"]["core"]=rank
            report=one(config,"核心技：蚀骨附伤","单次")
            check(f"蚀骨附伤-{rank}",report["weights"]["sequence"]["total"],damage)
        for rank in (0,5,6):
            report=one(cfg("苍角",rank),"冲刺攻击：对半分（霜染刃旗）","合计")
            check(f"苍角霜染-{rank}",report["baseline"].get("actionBonuses",[{}])[0].get("common_damage_bonus",0),.45 if rank==6 else 0)
        for rank,layers in ((1,0),(2,0),(2,12),(2,24)):
            config=cfg("席德",rank,combatStacks={"铁萼雨幕耗能":layers} if rank>=2 else {})
            report=one(config,"普通攻击：落华·重戮","合计")
            bonus=report["baseline"].get("moveBonuses",{}).get("basic.slaughter",{}).get("common_damage_bonus",0)
            check(f"席德耗能衔接-{rank}-{layers}",bonus,.05*layers)

        def placed(name,spec,attack):
            op(url,"agent_save",{"name":name,"element":"physical","specialty":spec,"level":60,
                                  "base":{"attack":attack,"critical_rate":.2,"critical_damage":.5}})
        op(url,"profile_add",{"label":"正兵攻击对照"})
        seed=next(a for a in actors.values() if "席德" in a["name"])
        op(url,"agent_save",{**seed,"rank":2})
        placed("强攻主位","attack",1490)
        placed("竞争正兵","attack",1500)
        allies=[{"name":n,"mode":"imported"} for n in (seed["name"],"竞争正兵")]
        for added,applies in ((0,False),(10,False),(11,True)):
            config={"agent":"强攻主位","team":allies,"outGameBuff":{"attack":added}}
            on=mcp(url,"evaluate",config)["baseline"]["combat"]
            allies_off=[{**allies[0],"combatWindows":{"花链协议":False}},allies[1]]
            off=mcp(url,"evaluate",{**config,"team":allies_off})["baseline"]["combat"]
            check(f"正兵无视防御-{added}",on.get("defense_reduction",0)-off.get("defense_reduction",0),.2 if applies else 0)
    save(receipt,result)
    print(len(result["agents"])*7,"mindscape configurations;",len(result["cases"]),"targeted contrasts;",result["unrevealed"])


if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    for flag in ("directory","app","receipt"):
        p.add_argument("--"+flag,type=Path,required=True)
    a=p.parse_args()
    run(a.directory,a.app,a.receipt)
