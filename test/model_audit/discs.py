"""Check set effects against independent numerical controls from the public set descriptions."""

import argparse
import math
from pathlib import Path

from seed import isolated_server, mcp, op, save
from training_catalog import read


# Each row compares 0, 2 and 4 pieces on the same six rolls. The trigger-on
# case uses the stated maximum, with a single specified move in its window.
# Tuples contain two-piece panel stats, two-piece combat stats, then the
# incremental four-piece effects for the move and wearer selected below.
RULES = {
    "云岿如我": ({"hp_bonus":.1}, {}, {"critical_rate":.12,"common_sheer_damage_bonus":.10}),
    "原始朋克": ({}, {"shield_bonus":.15}, {"common_damage_bonus":.15}),
    "呼啸沙龙": ({"wind_damage_bonus":.10}, {}, {"anomaly_proficiency":50,"common_damage_bonus":.18}),
    "啄木鸟电音": ({"critical_rate":.08}, {}, {"attack_bonus":.27}),
    "囚徒手记": ({"ice_damage_bonus":.10}, {}, {"anomaly_proficiency":48,"anomaly_damage_bonus":.16}),
    "如影相随": ({}, {"common_damage_bonus":.15}, {"attack_bonus":.12,"critical_rate":.12}),
    "山大王": ({}, {"daze_bonus":.06}, {"critical_damage":.30}),
    "折枝剑歌": ({"critical_damage":.16}, {}, {"critical_damage":.30,"critical_rate":.12}),
    "拂晓生花": ({}, {"common_damage_bonus":.15}, {"common_damage_bonus":.40}),
    "拂晓行纪": ({"ether_damage_bonus":.10}, {}, {"attack_bonus":.10,"critical_damage":.30}),
    "摇摆爵士": ({"energy_regen_bonus":.20}, {}, {"common_damage_bonus":.15}),
    "星之碑": ({"defense_bonus":.16}, {}, {"critical_rate":.12,"fire_sharp_ignore":.20}),
    "月光骑士颂": ({"energy_regen_bonus":.20}, {}, {"common_damage_bonus":.18}),
    "沧浪行歌": ({"physical_damage_bonus":.10}, {}, {"critical_rate":.20,"attack_bonus":.10}),
    "河豚电音": ({"penetration_radio":.08}, {}, {"common_damage_bonus":.20,"attack_bonus":.15}),
    "法厄同之歌": ({"anomaly_mastery_bonus":.08}, {}, {"anomaly_proficiency":45,"ether_damage_bonus":.25}),
    "流光咏叹": ({"ether_damage_bonus":.10}, {}, {"anomaly_proficiency":36,"common_damage_bonus":.25}),
    "混沌爵士": ({"anomaly_proficiency":30}, {}, {"fire_damage_bonus":.15,"electric_damage_bonus":.15,"common_damage_bonus":.20}),
    "激素朋克": ({"attack_bonus":.10}, {}, {"attack_bonus":.25}),
    "炎狱重金属": ({"fire_damage_bonus":.10}, {}, {"critical_rate":.28}),
    "獠牙重金属": ({"physical_damage_bonus":.10}, {}, {"common_damage_bonus":.35}),
    "自由蓝调": ({"anomaly_proficiency":30}, {}, {"buildup_resistance_reduction":.20}),
    "荆棘玫瑰": ({"defense_bonus":.16}, {}, {"common_damage_bonus":.15,"critical_rate":.16}),
    "谶羽之誓": ({"anomaly_proficiency":30}, {}, {"anomaly_proficiency":50,"anomaly_damage_bonus":.15}),
    "雪兔梦游仙境": ({"hp_bonus":.10}, {}, {"common_damage_bonus":.18}),
    "雷暴重金属": ({"electric_damage_bonus":.10}, {}, {"attack_bonus":.28}),
    "震星迪斯科": ({"impact_bonus":.06}, {}, {}),
    "静听嘉音": ({"attack_bonus":.10}, {}, {"common_damage_bonus":.24}),
}

WEARERS = {"山大王":("stun","fire"),"雪兔梦游仙境":("defense","ether"),
           "月光骑士颂":("support","ether"),"星之碑":("armorer","fire"),
           "谶羽之誓":("anomaly","lumiflux"),"呼啸沙龙":("anomaly","wind"),
           "囚徒手记":("anomaly","ice"),"流光咏叹":("anomaly","ether")}
MOVES = {"如影相随":"follow_up","河豚电音":"ultimate","混沌爵士":"special.ex"}
PANEL = {"hp":9000,"attack":1200,"defense":1850,"impact":100,"critical_rate":.51,
         "critical_damage":.5,"sharp_crit_damage":1.5,"anomaly_mastery":120,
         "anomaly_proficiency":200,"energy_regen":1.2}


def same(actual, expected, context):
    assert math.isclose(actual,expected,abs_tol=1e-7,rel_tol=1e-8),(context,actual,expected)


def check(scope, app, receipt):
    assert set(RULES) == set(scope["sets"])
    results = {}
    with isolated_server(app,receipt) as url:
        for name,(outside,two,four) in RULES.items():
            op(url,"profile_add",{"label":"套装机制"})
            role,element = WEARERS.get(name,("attack","ether"))
            owner = "独立套装验证"
            op(url,"agent_save",{"name":owner,"base":PANEL,"level":60,"specialty":role,"element":element})
            ids = []
            neutral = [s for s in RULES if s != name][:6]
            mains = [{"hp":2200},{"attack":316},{"defense":184},{"hp_bonus":.30},{"hp_bonus":.30},{"hp_bonus":.30}]
            def equip(slot, which):
                disc = {"set":which,"level":15,"slot":slot,"owner":owner,"main":mains[slot-1]}
                if len(ids) >= slot:
                    disc["id"] = ids[slot-1]
                saved = op(url,"disc_save",{"disc":disc,"distinct":True})
                if len(ids) < slot:
                    ids.append(saved["id"])
            for slot in range(1,7):
                equip(slot,neutral[slot-1])
            cfg = {"agent":owner,"moveShares":{MOVES.get(name,"basic"):1},"fourPieceSets":[name]}
            base = mcp(url,"evaluate",cfg)["baseline"]["score"]
            preview = op(url,"set_preview",cfg)["sets"][0]
            controls = ([preview["trigger"]] if preview.get("trigger") else []) + preview.get("additionalTriggers",[])
            high = {item["name"]:item["max"] for item in controls}
            cfg["setTriggers"] = high
            preview = op(url,"set_preview",cfg)["sets"][0]
            four_stats = dict(two)
            for stat,value in four.items():
                four_stats[stat] = four_stats.get(stat,0) + value
            expected = {pieces:mcp(url,"evaluate",{**cfg,"outGameBuff":outside,"buff":buff})["baseline"]
                        for pieces,buff in ((2,two),(4,four_stats))}
            row = {}
            for pieces in (2,4):
                for slot in (pieces-1,pieces):
                    equip(slot,name)
                actual = mcp(url,"evaluate",cfg)["baseline"]
                same(actual["score"],expected[pieces]["score"],(name,pieces,"score"))
                for phase in ("panel","combat"):
                    for stat in set(actual[phase]) | set(expected[pieces][phase]):
                        same(actual[phase].get(stat,0),expected[pieces][phase].get(stat,0),(name,pieces,phase,stat))
                gain = (actual["score"]/base-1)*100
                same(gain,preview["twoGain" if pieces == 2 else "fourGain"],(name,pieces,"set preview"))
                row[str(pieces)] = gain
                if name == "震星迪斯科" and pieces == 4:
                    assert actual["dazeBonuses"] == {"basic":.2,"dash":.2,"dodge":.2}
            if controls:
                zero = {key:0 for key in high}
                off = mcp(url,"evaluate",{**cfg,"setTriggers":zero})["baseline"]["score"]
                same(preview["triggerGain"],(actual["score"]/off-1)*100,(name,"disabled window"))
                row["zero"] = off
            results[name] = row
    save(receipt,results)
    print("Checked both tiers for",len(results),"sets and",sum("zero" in s for s in results.values()),"trigger controls")


if __name__ == "__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    for flag in ("scope","app","receipt"):
        parser.add_argument("--"+flag,type=Path,required=True)
    args=parser.parse_args()
    check(read(args.scope),args.app,args.receipt)
