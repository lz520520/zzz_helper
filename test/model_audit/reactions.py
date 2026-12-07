"""Replay elemental anomaly sources, single-event scores and historical-strength conversions."""

import argparse
from pathlib import Path
import re

from growth import plain
from rotations import near
from seed import isolated_server, mcp, op, save
from training_catalog import read


def run(directory, app, receipt):
    actors = read(directory/"inventory.json")["agents"]
    results = {}
    with isolated_server(app, receipt) as url:
        for a in actors:
            op(url, "agent_save", a)

        def actor(short):
            return next(a for a in actors if short in a["name"])

        def config(short, core, rank=0, **extra):
            return {"agent":actor(short)["name"], "referenceRotation":"none", "model":"anomaly",
                    "training":{"core":core, "rank":rank}, **extra}

        def check(key, actual, expected):
            near(actual, expected)
            results[key] = actual

        def report(cfg):
            return mcp(url, "evaluate", cfg)["baseline"]

        def events(build):
            return {e["name"]:e for e in build["reactionEvents"]}

        def score(cfg, event, element):
            source = events(report(cfg))[event]
            reaction = source["reaction"]
            cfg = {**cfg, "anomalyReaction":reaction}
            assert op(url, "set_preview", cfg)["reactionChoices"][event] == reaction
            base = report(cfg)
            actual = report({**cfg, "reactionEvent":event})["score"] / base["score"]
            check(f'{cfg["agent"]}-{event}-本人来源-{cfg["training"]}', actual,
                  events(base)[event]["percent"][element] * source["count"] / 100)

        for core in range(7):
            cfg = config("薇薇安", core)
            b = report(cfg)
            d = read(directory/"public/skills/1331.json")
            public = next(z for z in d["Passive"]["Level"].values() if z["Level"]==core+1)
            line = plain(public["Desc"][0]).split("per 10")[0]
            coefficients = re.findall(r"(\d+(?:\.\d+)?)%", line)
            assert len(coefficients)==6
            for element, coefficient in zip(("ether","electric","fire","physical","ice","wind"),coefficients):
                check(f"薇薇安-{core}-{element}", events(b)["落羽生花"]["percent"][element],
                      float(coefficient)*b["combat"]["anomaly_proficiency"]/10)
            score(cfg, "落羽生花", "ether")
            cfg = config("爱芮", core)
            b = report(cfg)
            rate = [13.8,16,18.3,20.6,22.9,25.2,27.5][core]
            for tag, extra, factor in (("平时",{},1), ("失衡",{"stun":True},1.5),
                                       ("局内加掌控",{"buff":{"anomaly_mastery":20}},1),
                                       ("局外加掌控",{"outGameBuff":{"anomaly_mastery":20}},1)):
                b = report({**cfg,**extra})
                check(f"爱芮-{core}-{tag}", events(b)["绝对音准・三段"]["percent"]["ether"],
                      factor*rate*b["panel"]["anomaly_mastery"]/10)
            score(cfg, "绝对音准・三段", "ether")
            for rank in (0,2,6):
                cfg = config("普罗米娅",core,rank)
                by = events(report(cfg))
                check(f"普罗米娅-{core}-影画{rank}",by["霜刑・绝裁"]["percent"]["original"],
                      [330,385,435,485,535,585,635][core] + (120 if rank>=2 else 0))
                assert ("霜刑・六画额外异放" in by) == (rank==6)
                if rank==6:
                    check(f"普罗米娅-{core}-六画独立事件",by["霜刑・六画额外异放"]["percent"]["original"],200)
            score(cfg,"霜刑・绝裁","original")
            cfg = config("维琳娜",core)
            by = events(report(cfg))
            check(f"维琳娜-{core}-微域",by["微域气旋爆炸"]["percent"]["wind"],85+10*core)
            check(f"维琳娜-{core}-广域",by["广域气旋爆炸"]["percent"]["wind"],135+20*core)
            assert "聆听呼啸・额外能力" not in by
            with_ally = {**cfg,"team":[{"name":actor("薇薇安")["name"],"mode":"imported"}]}
            check(f"维琳娜-{core}-额外能力",events(report(with_ally))["聆听呼啸・额外能力"]["percent"]["wind"],680)

        for rank in (0,2,4,6):
            cfg = config("爱丽丝",6,rank)
            check(f"爱丽丝-{rank}-极性强击",events(report(cfg))["极性强击"]["percent"]["physical"],100)
            check(f"爱丽丝-{rank}-剑心单跳",events(report(cfg))["剑心双虹・单跳"]["percent"]["physical"],2.5)
            score(cfg,"极性强击","physical")
            cfg = config("蕾米埃尔",6,rank)
            cfg["training"]["skills"] = {"basic_attack":12,"chain_attack":12}
            for teammates in ([],["爱芮","薇薇安"]):
                b = report({**cfg,"team":[{"name":actor(n)["name"],"mode":"imported"} for n in teammates]})
                by, ap = events(b), b["combat"]["anomaly_proficiency"]
                check(f"蕾米埃尔-M{rank}-队友{len(teammates)}",by["异化系数"]["percent"]["original"],
                      .02*ap+(20 if rank>=2 else 0)+(10 if teammates else 0))
                for key, rate in (("垂虹・耀变",160),("缭乱终幕・耀变",336)):
                    check(f"蕾米埃尔-M{rank}-{key}-{len(teammates)}",by[key]["percent"]["stored"],
                          rate*(1+.002*ap)*(1.12 if rank>=4 else 1))
                    assert by[key]["count"] == (2 if rank==6 and key.startswith("垂虹") else 1)
            assert not op(url,"set_preview",cfg).get("reactionChoices")
        for rank in (0,1,2,6):
            for level in (1,12,16):
                cfg=config("月城",6,rank)
                cfg["training"]["skills"]={"special_attack":level,"chain_attack":level}
                data=op(url,"training_preview",{"agent":cfg["agent"],"training":cfg["training"]})
                rates={a["name"]:next(r["polarity"] for r in a["rows"] if r["name"]=="额外附加") for a in data["techniques"]
                       if a["name"] in ("强化特殊技：月华流转","终结技：雷影天华")}
                b=report(cfg)
                by=events(b)
                for label,tech,rate in (("月华流转・极性紊乱","强化特殊技：月华流转",20 if rank>=2 else 15),
                                       ("雷影天华・极性紊乱","终结技：雷影天华",15)):
                    check(f"{label}-影画{rank}-技能{level}",by[label]["baseAdditional"],rates[tech]*b["combat"]["anomaly_proficiency"]/100)
                    near(by[label]["percent"]["original"],rate)
                assert ("月华流转・追加一次突刺" in by)==(rank>=2)
                if rank>=2:
                    near(by["月华流转・追加一次突刺"]["percent"]["original"],35)
                    near(by["月华流转・追加两次突刺"]["percent"]["original"],50)
                try:
                    mcp(url,"evaluate",{**cfg,"model":"direct","actionSequence":[{"technique":"强化特殊技：月华流转","stage":"额外附加","count":1}]})
                except ValueError as exc:
                    assert "直接伤害倍率" in str(exc)
                else:
                    raise AssertionError("极性紊乱附伤被当成普通直伤")
        for rank in (0,1,4,6):
            for reaction in ("elemental","turbulence","weathering"):
                cfg=config("维琳娜",6,rank,anomalyReaction=reaction)
                b=report(cfg)
                no=report({**cfg,"training":{**cfg["training"],"rank":0}})
                check(f"维琳娜-影画{rank}-{reaction}-抗性",b["combat"].get("damage_resistance",0)-no["combat"].get("damage_resistance",0),
                      -.20 if rank>=1 and reaction in ("turbulence","weathering") else 0)
                if rank==6:
                    potential=report({**cfg,"combatStacks":{"前次风化剩余秒数":16}})
                    check(f"维琳娜-剩余十六秒-{reaction}",potential["combat"].get("wind_reaction_bonus",0)-b["combat"].get("wind_reaction_bonus",0),.4 if reaction=="weathering" else 0)
        for core in range(7):
            cfg=config("维琳娜",core,anomalyReaction="turbulence",reactionCoefficient=5)
            off=report(cfg)
            on=report({**cfg,"combatWindows":{"消耗两点风蚀":True}})
            check(f"维琳娜-乱流风蚀-核心{core}",on["score"]/off["score"],(5+.9+.1*core)/5)
        cfg=config("菲欧妮",6,4)
        check("菲欧妮-四画独立异放",events(report(cfg))["四画烬火异放"]["percent"]["original"],600)
        score(cfg,"四画烬火异放","original")
        cfg = config("薇薇安",6,2,anomalyReaction="abloom")
        base = report(cfg)
        enhanced = report({**cfg,"buff":{"anomaly_proficiency":90}})
        check("薇薇安-二画与局内精通",events(enhanced)["落羽生花"]["percent"]["ether"] -
              events(base)["落羽生花"]["percent"]["ether"],6.15*9*1.3)
        disc = op(url,"disc_save",{"disc":{"set":"自由蓝调","slot":1,"rarity":"S","level":15,
                  "main":{"hp":2200},"sub":{"anomaly_proficiency":27}},"distinct":True})
        cfg = {**cfg,"candidate":disc["id"]}
        normal = mcp(url,"evaluate",cfg)
        scaled = mcp(url,"evaluate",{**cfg,"reactionEvent":"落羽生花"})
        for side in ("baseline","alternative"):
            b = normal[side]
            check("薇薇安换盘-"+side,scaled[side]["score"]/b["score"],events(b)["落羽生花"]["percent"]["ether"]/100)
        assert events(scaled["alternative"])["落羽生花"]["percent"]["ether"] > events(scaled["baseline"])["落羽生花"]["percent"]["ether"]
        try:
            mcp(url,"evaluate",{**cfg,"reactionEvent":"落羽生花","anomalyReaction":"disorder"})
        except ValueError as exc:
            assert "异常事件" in str(exc)
        else:
            raise AssertionError("异放系数被用于紊乱")
    save(receipt, results)
    print(len(results), "single-event, panel, gear, rank and source comparisons")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    for name in ("directory","app","receipt"):
        p.add_argument("--"+name, type=Path, required=True)
    a=p.parse_args()
    run(a.directory,a.app,a.receipt)
