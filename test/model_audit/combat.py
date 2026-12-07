"""Contrast character effects across team, rank, training, equipment and combat state."""

import argparse
import math
from pathlib import Path

from seed import isolated_server, mcp, op, save
from training_catalog import read


def close(actual, expected):
    assert math.isclose(actual,expected,abs_tol=1e-7,rel_tol=1e-9),(actual,expected)


def run(directory,app,receipt):
    roster={a["gameId"]:a for a in read(directory/"inventory.json")["agents"]}
    cases={}
    with isolated_server(app,receipt) as url:
        def actor(ident,rank=0,core=7,special=12,**override):
            source=roster[ident]
            a={k:source[k] for k in ("name","element","specialty","faction")}
            a.update(level=60,rank=rank,base={"attack":1500,"hp":9000,"defense":1100,"impact":130,
                "penetration_radio":.2,"anomaly_proficiency":200,"critical_rate":.2,"critical_damage":.5},
                skills=[{"kind":"core_skill","level":core},{"kind":"special_attack","level":special}])
            a.update(override)
            return a

        def setup(a,element="ice",specialty="attack"):
            op(url,"profile_add",{"label":"机制对照"})
            target=actor(1371) if specialty=="rupture" else {"name":"受益代理人","level":60,"faction":"对照阵营",
                "specialty":specialty,"element":element,"base":{"attack":1300,"anomaly_proficiency":150,"critical_rate":.3,"critical_damage":.8}}
            for member in (a,target):
                op(url,"agent_save",member)
            return {"agent":target["name"],"team":[{"name":a["name"],"mode":"imported"}]}

        def assess(label,config,expected):
            preview=op(url,"team_preview",config)
            report=mcp(url,"evaluate",config)
            assert preview.get("effects",[])==report.get("teamEffects",[])
            totals={}
            for effect in preview.get("effects",[]):
                for key,value in effect["buff"].items():
                    totals[key]=totals.get(key,0)+value
            for key,value in expected.items():
                close(totals.get(key,0),value)
            cases[label]={"checked":expected,"score":report["baseline"]["score"]}
            return report["baseline"]["score"]

        def setting(config,**overrides):
            return {**config,"team":[{**config["team"][0],**overrides}]}

        def initial(a,key):
            return mcp(url,"evaluate",{"agent":a["name"]})["baseline"]["panel"].get(key,0)

        for core,shred in [(1,.20),(7,.40)]:
            a=actor(1031,6,core)
            config=setup(a,"ether")
            on=assess(f"妮可-核心{core}",setting(config,combatStacks={"能量场命中":10}),
                {"defense_reduction":shred,"ether_damage_bonus":.25,"critical_rate":.15})
            off=assess(f"妮可-未触发{core}",setting(config,combatWindows={"机关箱":False},combatStacks={"能量场命中":0}),
                {"defense_reduction":0,"ether_damage_bonus":0,"critical_rate":0})
            assert on>off
        cfg=setup(actor(1031),"fire")
        assess("妮可-无属性阵营队友",cfg,{"ether_damage_bonus":0,"defense_reduction":.40})

        a=actor(1211,1)
        cfg=setup(a,"electric")
        pen=initial(a,"penetration_radio")
        amount=min(.30,pen*.25+.12)
        assess("丽娜-十米内",cfg,{"penetration_radio":amount*1.3})
        assess("丽娜-十米外与感电",setting(cfg,combatWindows={"人偶十米内":False,"场上有感电敌人":True}),
               {"penetration_radio":amount,"electric_damage_bonus":.10})
        assess("丽娜-两只人偶返回",setting(cfg,combatWindows={"人偶离场攻击":False}),{"penetration_radio":0})
        w={"name":"啜泣摇篮","level":60,"rank":1}
        assess("丽娜-换穿透音擎",setting(cfg,engineOverride=w),{"penetration_radio":min(.3,.25*(pen+.24)+.12)*1.3})

        a=actor(1131)
        cfg=setup(a,"ice")
        atk=initial(a,"attack")
        assess("苍角-消耗涡流",cfg,{"attack":2*min(500,.20*atk),"ice_damage_bonus":.20})
        assess("苍角-普通展旗",setting(cfg,combatWindows={"消耗涡流展旗":False}),{"attack":min(500,.20*atk),"ice_damage_bonus":0})
        a=actor(1151,4,7,1)
        cfg=setup(a)
        atk=initial(a,"attack")
        assess("露西-特殊技一",cfg,{"attack":min(600,atk*.138+44),"critical_damage":.1})
        assess("露西-加油结束",setting(cfg,combatWindows={"加油":False}),{"attack":0,"critical_damage":0})
        a=actor(1311,2,7)
        cfg=setup(a)
        atk=initial(a,"attack")
        assess("耀嘉音-两画未到攻击上限",setting(cfg,combatStacks={"一画攻击命中":2}),
               {"attack":min(1600,.54*atk),"damage_resistance":-.12,"critical_damage":.25,"common_damage_bonus":.2})
        assess("耀嘉音-未响应接战",setting(cfg,combatWindows={"如歌的行板":False}),{"attack":0,"critical_damage":.25})
        a=actor(1421,6)
        cfg=setup(a,specialty="rupture")
        assess("潘引壶-六画命破",cfg,{"sheer_force":min(720,initial(a,"attack")*.24),"damage_taken_bonus":.30})
        a=actor(1271,0,1)
        cfg=setup(a,"electric")
        assess("赛斯-初始核心",cfg,{"anomaly_proficiency":50,"buildup_resistance_reduction":.2})
        assess("赛斯-未传盾",setting(cfg,combatWindows={"匪石之盾":False}),{"anomaly_proficiency":0})
        a=actor(1251,2)
        cfg=setup(a)
        high=setting(cfg,combatStacks={"羁服":20})
        zero=setting(cfg,combatStacks={"羁服":0})
        unstunned=assess("青衣-二画二十层",high,{"stun_damage_multiplier":1.08})
        close(unstunned,assess("青衣-非失衡零层",zero,{"stun_damage_multiplier":0}))
        stunned=assess("青衣-目标失衡",{**high,"stun":True},{"stun_damage_multiplier":1.08})
        close(stunned/unstunned,2.58)
        # One candidate changes the wearer's impact. Resolve her conditional ATK anew.
        own={"agent":a["name"],"team":[{"name":cfg["agent"],"mode":"imported"}]}
        r=mcp(url,"evaluate",own)["baseline"]
        s=mcp(url,"evaluate",{**own,"outGameBuff":{"impact":10}})["baseline"]
        close(s["combat"]["attack"]-r["combat"]["attack"],60)
        cases["青衣-自身面板跨档"]={"extraAttack":60}
        a=actor(1361,2)
        cfg=setup(a)
        on=assess("扳机-非失衡",cfg,{"unstunned_stun_bonus":.55,"stun_damage_multiplier":.55,"critical_damage":.06})
        off=assess("扳机-追加窗口结束",setting(cfg,combatWindows={"破隙幽瞳":False}),{"unstunned_stun_bonus":0})
        close(on/off,1.55)
        stunned=assess("扳机-已失衡",{**cfg,"stun":True},{"stun_damage_multiplier":.55})
        close(stunned/off,2.05)
        a=actor(1141)
        cfg=setup(a,"ice")
        assess("莱卡恩-原技能同冰",cfg,{"damage_resistance":-.25,"stun_damage_multiplier":.35})
        cfg=setup(a,"fire","anomaly")
        assess("莱卡恩-未觉醒异属性",setting(cfg,potential=0),{"damage_taken_bonus":0,"stun_damage_multiplier":0})
        assess("莱卡恩-觉醒异属性异常队友",setting(cfg,potential=1),{"damage_taken_bonus":.3,"stun_damage_multiplier":.35})
        for core,ceiling in [(1,525),(7,1050)]:
            a=actor(1491,2,core)
            cfg=setup(a)
            assess(f"千夏-核心{core}与三层",setting(cfg,combatStacks={"猫的凝视命中":3}),
                   {"attack":min(.30*initial(a,"attack"),ceiling),"defense_reduction":.21,"attack_bonus":.1,"stun_damage_multiplier":.3})
            assess(f"千夏-协律中断{core}",setting(cfg,combatWindows={"天使协律":False,"任意以太帷幕":False}),
                   {"attack":0,"attack_bonus":0})
        cfg=setup(actor(1491),specialty="support")
        assess("千夏-无第二强攻",cfg,{"stun_damage_multiplier":0})
        a=actor(1511,2,1)
        cfg=setup(a,"fire","anomaly")
        assess("南宫羽-目标未失衡",cfg,{"common_damage_bonus":.13,"buildup_bonus":0,"stun_damage_multiplier":.6})
        # The preview includes both a global buildup effect and a separate chain-only increment.
        assess("南宫羽-目标已失衡",{**cfg,"stun":True},{"buildup_bonus":.60})
        cfg=setup(actor(1511,0,7))
        assess("南宫羽-满核心无异常队友",cfg,{"common_damage_bonus":.25,"stun_damage_multiplier":0})
        a=actor(1451,2,1,5)
        cfg=setup(a,specialty="rupture")
        assess("卢西娅-五级特殊技与破暗",cfg,{"sheer_force":12+6*min(120,math.floor(initial(a,"hp")/200)),
            "critical_damage":.3,"hp_bonus":.05,"common_sheer_damage_bonus":.15,"common_damage_bonus":.1})
        assess("卢西娅-破暗结束",setting(cfg,combatWindows={"破暗":False}),
               {"sheer_force":0,"critical_damage":0,"common_sheer_damage_bonus":0,"hp_bonus":.05})
        a["base"]["hp"]=28000
        cfg=setup(a,specialty="rupture")
        assess("卢西娅-五级特殊技满生命",cfg,{"sheer_force":732,"hp_bonus":.05})
        a=actor(1411,2,1)
        cfg=setup(a,"electric","anomaly")
        atk=initial(a,"attack")
        mastery=min(100,max(0,math.floor(initial(a,"anomaly_mastery")-100)))
        assess("柚叶-异常队友初始面板",cfg,{"attack":min(600,.40*atk),"common_damage_bonus":.30,
            "anomaly_damage_bonus":.0026*mastery,"buildup_bonus":.15+.002*mastery,"damage_resistance":-.1})
        assess("柚叶-满练度且面板达标",setting(cfg,mode="max",outGameBuff={"attack":3000,"anomaly_mastery":200}),{"attack":1200,"anomaly_damage_bonus":.26,"buildup_bonus":.35})
        cfg=setup(actor(1341,2))
        assess("照-满练度且生命达标",setting(cfg,mode="max",outGameBuff={"hp":27000}),{"attack":1000,"common_damage_bonus":.4,"hp_bonus":.05,"attack_bonus":.15})
        assess("照-涌泉结束五十秒攻击仍在",setting(cfg,combatWindows={"涌泉":False,"任意以太帷幕":False}),{"attack":1000,"hp_bonus":0,"common_damage_bonus":0})
        lucia=actor(1451)
        op(url,"agent_save",lucia)
        two={**cfg,"team":[*cfg["team"],{"name":lucia["name"],"mode":"imported"}]}
        assess("照与卢西娅-双涌泉",two,{"hp_bonus":.05})
        cfg=setup(actor(1481,2,7))
        assess("琉音-二画强攻队友",cfg,{"common_damage_bonus":.40,"stun_damage_multiplier":.50,
            "damage_taken_bonus":.15,"damage_resistance":-.15})
        cfg=setup(actor(1481,0,1),specialty="support")
        assess("琉音-初始核心支援队友",cfg,{"common_damage_bonus":0,"stun_damage_multiplier":.15})
        for rank,per in [(0,.03),(2,.06)]:
            cfg=setup(actor(1571,rank))
            assess(f"诺姆-影画{rank}满层",setting(cfg,combatStacks={"技术鸿沟":10}),
                   {"stun_damage_multiplier":10*per,"common_damage_bonus":.20})
            assess(f"诺姆-影画{rank}失衡结束",setting(cfg,combatStacks={"技术鸿沟":0}),{"stun_damage_multiplier":0})
        own={"agent":roster[1571]["name"]}
        original=mcp(url,"evaluate",own)["baseline"]
        more=mcp(url,"evaluate",{**own,"buff":{"sheer_force":200}})["baseline"]
        close(more["combat"]["attack"]-original["combat"]["attack"],250)
        close(more["combat"]["sheer_force"]-original["combat"].get("sheer_force",0),200)
        cases["诺姆-局内增加贯穿力"]={"sheer":200,"attack":250}
        for core,crit,chain,ultimate in [(1,.10,.10,.20),(7,.20,.20,.40)]:
            a=actor(1391,2,core)
            cfg=setup(a)
            assess(f"橘福福-核心{core}",cfg,{"critical_damage":crit+.22,"common_damage_bonus":chain+ultimate})
            assess(f"橘福福-虎啸结束{core}",setting(cfg,combatWindows={"虎啸":False}),
                   {"critical_damage":0,"common_damage_bonus":0})
        graduated=setting(cfg,mode="max",potential=6,outGameBuff={"attack":3400})
        assess("橘福福-毕业与潜能六",graduated,{"critical_damage":.72,"stun_damage_multiplier":.20,"final_damage_bonus":.35})
        for move,mult in [("chain",1.10),("ultimate",1.25),("basic",1)]:
            base={**setting(cfg,potential=0),"moveShares":{move:1}}
            before=mcp(url,"evaluate",base)["baseline"]["score"]
            after=mcp(url,"evaluate",{**base,**setting(cfg,potential=6)})["baseline"]["score"]
            close(after/before,mult)
            cases["橘福福-最终伤害-"+move]={"factor":mult}
        a=actor(1161,2,7)
        a["base"]["impact"]=178
        cfg=setup(a)
        impact=initial(a,"impact")
        def elation(value,layers):
            return min(.9,(.015+.003*max(0,math.floor((value-170)/10+1e-9)))*layers)
        for layers in (0,1,20):
            config=setting(cfg,combatStacks={"士气消耗":10,"昂扬":layers},combatWindows={"溃败":True})
            assess(f"莱特-二画{layers}层",config,{"ice_damage_bonus":elation(impact*1.20,layers),
                  "damage_resistance":-.25,"stun_damage_multiplier":.25})
        config=setting(cfg,combatStacks={"士气消耗":10,"昂扬":8},
                       engineOverride={"name":"焰心桂冠","level":60,"rank":1})
        before=op(url,"team_preview",config)
        def icy(report):
            return sum(e["buff"].get("ice_damage_bonus",0) for e in report.get("effects",[]))
        enhanced=setting(config,engineConditions={"焰心桂冠/支援登场":1})
        after=op(url,"team_preview",enhanced)
        weapon_impact=before["members"][0]["engine"]["attributes"]["impact_bonus"]
        # Both percent bonuses use the appropriate initial panel.
        armed=(impact*(1+weapon_impact))
        close(icy(before),elation(armed*1.20,8))
        close(icy(after),elation(armed*(1.20+.25),8))
        assert icy(after)>icy(before)
        cases["莱特-换音擎后按触发时冲击取值"]={"before":icy(before),"after":icy(after)}
        cfg=setup(actor(1161),"electric","anomaly")
        assess("莱特-无强攻与同阵营",cfg,{"ice_damage_bonus":0,"damage_resistance":0})
    save(receipt,cases)
    print(f"Verified {len(cases)} role comparisons")


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    for flag in ("directory","app","receipt"):
        parser.add_argument("--"+flag,type=Path,required=True)
    args=parser.parse_args()
    run(args.directory,args.app,args.receipt)
