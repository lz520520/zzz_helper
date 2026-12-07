"""Independent hit, reaction, threshold and party-size comparisons for character rules."""

import argparse
from pathlib import Path

from rotations import near
from seed import isolated_server, mcp, op, save
from training_catalog import read


def run(directory, app, receipt):
    roster = read(directory / "inventory.json")["agents"]
    results = {}
    with isolated_server(app, receipt) as url:
        def member(short, rank=0, **panel):
            src = next(a for a in roster if short in a["name"])
            base = {"attack": 1500, "defense": 1000, "hp": 9000, "critical_rate": .2,
                    "critical_damage": .50, "anomaly_proficiency": 150, **panel}
            if src["specialty"] == "armorer":
                base["sharp_crit_damage"] = 1.5
            return {**{k: src[k] for k in ("name", "faction", "specialty", "element")}, "base": base,
                    "level": 60, "rank": rank, "skills": [{"kind": k, "level": 7 if k == "core_skill" else 12}
                    for k in ("core_skill", "basic_attack", "special_attack", "chain_attack", "dodge", "assist")]}

        def target(element="physical", specialty="anomaly", faction="独立对照", name="对照角色"):
            return {"name": name, "faction": faction, "specialty": specialty, "element": element, "level": 60,
                    "base": {"attack": 1200, "critical_rate": .2, "critical_damage": .5, "anomaly_proficiency": 150}}

        def party(active, *support):
            op(url, "profile_add", {"label": "机制对照"})
            for a in (active, *support):
                op(url, "agent_save", a)
            return {"agent": active["name"], "team": [{"name": a["name"], "mode": "imported"} for a in support]}

        def support_window(cfg, key, active):
            return {**cfg, "team": [{**cfg["team"][0], "combatWindows": {key: active}}, *cfg["team"][1:]]}

        def build(cfg):
            return mcp(url, "evaluate", cfg)["baseline"]

        def check(label, actual, expected):
            near(actual, expected)
            results[label] = actual

        def effects(cfg, attribute):
            report = op(url, "team_preview", cfg)
            effects = report.get("effects", [])
            return sum(e["buff"].get(attribute, 0) for e in effects)

        def one(cfg, technique, stage="合计", element=None):
            action = {"technique": technique, "stage": stage, "count": 1}
            if element:
                action["element"] = element
            return build({**cfg, "actionSequence": [action]})

        for mastery in (155, 205, 255, 300):
            phoenix = member("菲欧妮", anomaly_mastery=mastery)
            cfg = party(target(), phoenix)
            initial = build({"agent": phoenix["name"]})["panel"]["anomaly_mastery"]
            rate = min(1, .30 + .007 * max(0, initial - 155))
            on = support_window(cfg, "灼蚀", True)
            off = support_window(cfg, "灼蚀", False)
            for reaction in ("elemental", "abloom", "wind", "disorder"):
                reaction_cfg = {"model": "anomaly", "anomalyReaction": reaction}
                expected = 1 if reaction == "disorder" else 1 + rate * .40
                check(f"菲欧妮-{mastery}-{reaction}", build({**on, **reaction_cfg})["score"] /
                      build({**off, **reaction_cfg})["score"], expected)

        for element in ("physical", "fire"):
            jane = member("简·", anomaly_proficiency=225)
            cfg = party(target(element), jane)
            ap = build({"agent": jane["name"]})["combat"]["anomaly_proficiency"]
            on, off = (support_window(cfg, "啮咬", v) for v in (True, False))
            check("简-啮咬-"+element, build(on)["score"] / build(off)["score"],
                  1 + min(1, .4+.0016*ap)*.5 if element == "physical" else 1)

        for count in (1, 2, 3):
            remielle = member("蕾米埃尔")
            a = target(specialty="attack" if count == 1 else "anomaly", faction=remielle["faction"])
            others = [target(name="第二异常")] if count == 3 else []
            cfg = party(a, remielle, *others)
            panel = build({"agent": remielle["name"]})["panel"]["attack"]
            check(f"蕾米埃尔-{count}异常", effects(cfg, "attack"), min(1600, panel * {1:.06,2:.12,3:.4}[count]))
        cfg = party(target(specialty="attack"), remielle)
        check("蕾米埃尔-无额外能力", effects(cfg, "attack"), 0)

        for energy in (1.6, 1.69, 1.7, 2.6, 4.5):
            orphie = member("奥菲丝", energy_regen=energy)
            cfg = party(target(), orphie)
            current = build({"agent": orphie["name"]})["panel"]["energy_regen"]
            layers = int(max(0, current - 1.6)*10 + 1e-8)
            check(f"奥菲丝-{energy}", effects(support_window(cfg, "准星聚焦", True), "attack"),
                  min(700, 280+20*layers))
        cfg = party(orphie)
        attack = one(cfg, "普通攻击：高压火枪", "一段", "physical")
        ex = one(cfg, "强化特殊技：小心脚下")
        check("奥菲丝-普通命中", attack["actionBonuses"][0].get("common_damage_bonus", 0), 0)
        check("奥菲丝-兼属强化与追加", ex["actionBonuses"][0]["common_damage_bonus"], .85)

        clara = member("克拉蕾", 2)
        cfg = party(clara)
        active = {**cfg, "combatWindows": {"猩红铭刻": True}}
        initial = build(cfg)["panel"]
        altered = build({**cfg, "outGameBuff": {"critical_damage": .2}})["panel"]
        check("克拉蕾-初始暴伤转换", altered["critical_rate"]-initial["critical_rate"], .07)
        chain = "连携技：血华誓·血契共鸣"
        check("克拉蕾-铭刻与连携重叠", one(active, chain)["score"] / one(cfg, chain)["score"], 1)
        basic = "普通攻击：血锻四式"
        assert one(active, basic, "一段")["score"] > one(cfg, basic, "一段")["score"]
        results["克拉蕾-普通招式受铭刻"] = True

        evelyn = member("伊芙琳")
        cfg = party(evelyn, target(specialty="support"))
        starting = build(cfg)["combat"]["critical_rate"]
        for rate in (.799, .8, .85):
            b = one({**cfg, "buff": {"critical_rate": rate-starting}}, "连携技：月辉丝·绊")
            check(f"伊芙琳-连携暴击门槛{rate}", b["actionBonuses"][0].get("final_damage_bonus", 0),
                  .25 if rate >= .8 else 0)

        for rank, cap in ((0, 2.1), (4, 3)):
            cfg = party(member("叶瞬光", rank))
            for stun_bonus, factor in ((0, 1.5), (1.6, cap)):
                quiet = {**cfg, "buff": {"stun_damage_multiplier": stun_bonus}}
                active = {**quiet, "combatWindows": {"以太帷幕·决裁": True}}
                check(f"叶瞬光-M{rank}-帷幕{stun_bonus}", build(active)["score"]/build(quiet)["score"], factor)
                check(f"叶瞬光-M{rank}-已失衡与帷幕{stun_bonus}",
                      build({**active, "stun": True})["score"]/build(quiet)["score"], factor)

        cfg = party(target(), member("月城"))
        on, off = (support_window(cfg, "强化特殊技命中", state) for state in (True, False))
        for reaction, coefficient, expected in (("disorder", 8, 1.3125), ("disorder", None, 1),
                                                 ("elemental", 8, 1), ("abloom", 8, 1)):
            context = {"model": "anomaly", "anomalyReaction": reaction}
            if coefficient is not None:
                context["reactionCoefficient"] = coefficient
            check(f"月城柳-{reaction}-{coefficient}", build({**on, **context})["score"] /
                  build({**off, **context})["score"], expected)

        for who, name, rates in (("柏妮思","核心技：余烬",[175,205,235,262,290,320,350]),
                                 ("雅","核心技：霜灼·破",[750,875,1000,1125,1250,1375,1500]),
                                 ("菲欧妮","核心技：灼蚀",[25,29,33,38,42,46,50]),
                                 ("薇薇安","核心技：薇薇安的预言",[55]*7)):
            cfg = party(member(who))
            use = {"technique": name, "stage": "单次", "count": 2}
            for core, coefficient in enumerate(rates):
                data = {**cfg,"actionSequence":[use],"training":{"core":core}}
                training = op(url, "training_preview", {k: v for k, v in data.items() if k != "team"})
                report = mcp(url, "evaluate", data)
                check(f"{who}-核心{core}", report["weights"]["sequence"]["total"], coefficient*2)
                assert training["sequence"] == report["weights"]["sequence"]
        cfg = party(member("柏妮思", 1, anomaly_proficiency=340))
        use = {"technique":"核心技：余烬","stage":"单次","count":1}
        check("柏妮思-一画倍率",mcp(url,"evaluate",{**cfg,"actionSequence":[use]})["weights"]["sequence"]["total"],450)
        check("柏妮思-余烬精通上限",one(cfg,use["technique"],"单次")["actionBonuses"][0]["common_damage_bonus"],.30)
        try:
            one(cfg,"核心技：特殊余烬","单次")
        except ValueError as exc:
            assert "影画 6" in str(exc)
        else:
            raise AssertionError("M1 accepted the M6 proc")
        cfg = party(member("柏妮思", 6))
        check("柏妮思-六画特殊余烬独立倍率",
              mcp(url,"evaluate",{**cfg,"actionSequence":[{**use,"technique":"核心技：特殊余烬"}]})["weights"]["sequence"]["total"],60)
        # The encyclopedia banner for Miyabi is a title, while these two roles share Camp 6.
        miyabi, soukaku = member("星见"), member("苍角")
        miyabi.pop("faction")
        soukaku["element"] = "wind"
        cfg = party(miyabi, soukaku)
        check("星见雅与苍角-同阵营且元素不同", effects(cfg, "ice_damage_bonus"), .2)

        cfg = party(member("仪玄"))
        check("仪玄-青溟震击", one(cfg,"普通攻击：青溟震击")["actionBonuses"][0]["common_damage_bonus"],.60)
        check("仪玄-霄云劲第一段",one(cfg,"普通攻击：霄云劲","一段")["actionBonuses"][0].get("common_damage_bonus",0),0)
        cfg = party(member("佩洛伊斯"))
        check("佩洛伊斯-耀斑",build({**cfg,"combatWindows":{"耀斑":True}})["score"]/build(cfg)["score"],1.4)
        for stunned in (True, False):
            b=one({**cfg,"stun":stunned,"combatWindows":{"阳炎":True}},"终结技：万军诛绝")
            check(f"佩洛伊斯-阳炎失衡{stunned}",b.get("moveBonuses",{}).get("ultimate",{}).get("critical_damage",0),.4 if stunned else 0)
        for core, rates in ((0,[450,1125]),(3,[675,1686]),(6,[900,2250])):
            uses=[{"technique":n,"stage":"单次","count":1} for n in ("核心技：无拘剑势追加","核心技：决算")]
            seq=mcp(url,"evaluate",{**cfg,"training":{"core":core},"actionSequence":uses})["weights"]["sequence"]
            for step, rate in zip(seq["steps"],rates):
                check(f'佩洛伊斯-{step["technique"]}-核心{core}',step["damage"],rate)
        cfg=party(member("可琳"))
        cfg["combatWindows"]={"长按电锯持续斩":True}
        for stage, rate in (("持续斩击最大",.375),("爆炸",0)):
            check("可琳-"+stage,one(cfg,"强化特殊技：小心裙角",stage)["actionBonuses"][0].get("common_damage_bonus",0),rate)
        for rank in (0,1):
            for energy,steps in ((1.40,0),(1.519,0),(1.52,1),(4.0,19)):
                caster=member("希希芙",rank,energy_regen=energy-.36)
                cfg=party(target(element="electric"),caster)
                near(build({"agent":caster["name"]})["panel"]["energy_regen"],energy)
                actual=effects(cfg,"defense_reduction")
                check(f"希希芙-影画{rank}-回能{energy}",actual,(.06+.01*steps)*(1.4 if rank else 1))
        cfg=party(member("希格莉德",critical_rate=.05))
        for state in (True,False):
            on={**cfg,"combatWindows":{"巡空枪势暴击":state,"巡空枪势":False}}
            off={**cfg,"combatWindows":{"巡空枪势暴击":False,"巡空枪势":False}}
            check("希格莉德-枪势暴击"+str(state),build(on)["combat"]["critical_rate"]-build(off)["combat"]["critical_rate"],.66 if state else 0)
        support=member("零号·安比",critical_damage=1.2)
        cfg=party(target(specialty="attack"),support)
        on=support_window(cfg,"银星",True)
        cd=build({"agent":support["name"]})["combat"]["critical_damage"]
        check("零号安比-给队友的追加暴伤",effects(on,"critical_damage"),cd*.3)
        check("零号安比-标记结束",effects(support_window(cfg,"银星",False),"critical_damage"),0)

        cfg=party(member("浅羽"))
        for potential in (0,1,6):
            form={**cfg,"training":{"potential":potential,"core":6},"combatStacks":{"锋芒":6}}
            for technique,stage,mult in (("冲刺攻击：飞弦·斩","一段",1),("终结技：残心","合计",int(potential>0))):
                row=one(form,technique,stage)["actionBonuses"][0]
                check(f"悠真-潜能{potential}-{technique}-暴击",row.get("critical_rate",0),.25*mult)
                check(f"悠真-潜能{potential}-{technique}-暴伤",row.get("critical_damage",0),.72*mult)
        cfg=party(member("艾莲"),target(element="physical",specialty="stun"))
        for potential in (0,1,2,6):
            form={**cfg,"training":{"potential":potential,"core":6},"combatStacks":{"风暴潮":10}}
            check(f"艾莲-潜能{potential}-终结",one(form,"终结技：永冬狂宴")["actionBonuses"][0].get("critical_damage",0),1 if potential else 0)
            on,off=build(form),build({**form,"combatStacks":{"风暴潮":0}})
            check(f"艾莲-潜能{potential}-异阵营击破",on["combat"].get("ice_damage_bonus",0)-off["combat"].get("ice_damage_bonus",0),.30 if potential else 0)
            check(f"艾莲-潜能{potential}-极冰带暴伤",on["combat"]["critical_damage"]-off["combat"]["critical_damage"],{0:0,1:0,2:.16,6:.48}[potential])
            nine=build({**form,"combatStacks":{"风暴潮":9}})
            check(f"艾莲-潜能{potential}-第十层冰抗",on["combat"].get("damage_resistance",0)-nine["combat"].get("damage_resistance",0),{0:0,1:0,2:-.033,6:-.10}[potential])
        cfg=party(member("莱卡恩"))
        for potential in (0,1):
            form={**cfg,"training":{"potential":potential,"core":6}}
            for tech,stage,element,expected in (("普通攻击：狩月舞步","一段","physical",0),
                ("普通攻击：狩月舞步","一段蓄力","ice",.8),("闪避反击：礼仪教导","合计","ice",.8 if potential else 0)):
                check(f"莱卡恩-潜能{potential}-{tech}-{stage}",one(form,tech,stage,element)["actionBonuses"][0].get("daze_bonus",0),expected)
        cfg=party(member("零号·安比"),target(specialty="support"))
        for potential in (0,1):
            form={**cfg,"training":{"potential":potential,"core":6},"combatWindows":{"银星":True,"零号安比站场":True}}
            b=one(form,"终结技：斩空掠电")
            check(f"零号安比-潜能{potential}-终结享受追加",b["actionBonuses"][0].get("critical_damage",0),b["combat"]["critical_damage"]*.35 if potential else 0)
    save(receipt, results)
    print(len(results), "reaction, hit, equipment-threshold and team contrasts")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    for key in ("directory", "app", "receipt"):
        p.add_argument("--"+key, type=Path, required=True)
    args = p.parse_args()
    run(args.directory, args.app, args.receipt)
