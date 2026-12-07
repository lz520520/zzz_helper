"""Run the frozen inventory audit and produce per-object local receipts."""

import argparse
from collections import Counter
import hashlib
import json
from pathlib import Path
import re
import shutil
import subprocess
import sys
import uuid

from seed import HTTP, SEED, isolated_server, mcp, op, save
from skills import ROOT
from training_catalog import read


HERE = Path(__file__).resolve().parent
STAGES = ("release", "seed", "growth", "skills", "engines", "discs", "combat", "supports",
          "role_mechanics", "mindscapes", "reactions", "rotations", "equipment_links", "inventory", "inventory-reference")


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream,"sha256").hexdigest()


def release(app, web, scope, receipt):
    bundle = receipt.parent/("release-"+uuid.uuid4().hex[:12])
    bundle.mkdir()
    built = bundle/app.name
    shutil.copy2(app,built)
    shutil.copytree(web,bundle/"frontend"/"dist")
    with isolated_server(built, receipt, bundle/"frontend"/"dist") as url:
        ws = op(url,"workspace",{})
        assert not ws["agents"] and not ws["discs"]
        models = op(url,"model_catalog",{})
        assert models == mcp(url,"model_catalog",{})
        for category, key in (("agent","agents"),("set","sets"),("engine","engines")):
            present = {r["name"] for r in models if r["kind"] == category and r["status"] in ("modeled", "partial")}
            assert set(scope[key]) <= present
        assert set(scope["sets"]) <= set(ws["sets"])
        assert set(scope["engines"]) <= {e["name"] for e in ws["engineRules"]}
        with HTTP.open(url+"/",timeout=10) as response:
            html=response.read().decode()
        assets = re.findall(r'(?:src|href)="(/assets/[^"]+)"',html)
        assert any(a.endswith(".js") for a in assets) and any(a.endswith(".css") for a in assets)
        for asset in assets:
            with HTTP.open(url+asset,timeout=10) as response:
                assert response.status == 200 and len(response.read())>100
        names = []
        for name in scope["agents"]:
            result=mcp(url,"training_preview",{"agent":name,"training":{"level":1,"core":0,"skills":{"basic_attack":1}}})
            assert result["character"]["hp"]>0 and any(s.get("rows") for s in result["techniques"]), name
            names.append(name)
    save(receipt,{"appSHA256":digest(app),"bundle":bundle.name,"assets":assets,"agents":names,"sets":sorted(scope["sets"]),
                  "engines":sorted(scope["engines"]),"startingAgents":0,"startingDiscs":0})


def fingerprint(app,web,directory):
    inputs={"application":digest(app),"inventory":digest(directory/"inventory.json")}
    for folder,prefix in ((web,"web"),(directory/"public","public"),(directory/"wiki","wiki"),(ROOT/"res","catalog"),(HERE,"checks")):
        for path in sorted(folder.rglob("*")):
            if path.is_file() and "__pycache__" not in path.parts and (prefix!="checks" or path.suffix==".py"):
                inputs[prefix+"/"+path.relative_to(folder).as_posix()]=digest(path)
    return hashlib.sha256(json.dumps(inputs,sort_keys=True).encode()).hexdigest()


def document(output,scope,inventory,previous_seed):
    def batch(s):
        return read(output/(s+".json"))
    growth,skills,engines,discs = (batch(s) for s in ("growth","skills","engines","discs"))
    rotations,links,observed,reference = (batch(s) for s in ("rotations","equipment_links","inventory","inventory-reference"))
    release_data = batch("release")
    mindscapes = batch("mindscapes")
    counts = observed["counts"]
    roster={a["name"]:a for a in inventory["agents"]}
    assert set(scope["agents"]) == {a["name"] for a in roster.values() if a.get("level")==60}
    assert Counter(scope["equippedEngineCounts"]) == Counter(a["engine"] for a in roster.values() if a.get("engineLevel")==60 and a.get("engine"))
    assert set(scope["agents"]) == set(skills["agents"]) == set(growth["characters"]) == set(rotations) == set(links["characters"]) == set(reference["comparisons"]) == set(release_data["agents"]) == set(mindscapes["agents"])
    assert set(scope["sets"]) == set(discs) == set(scope["discInstances"].values())
    assert set(scope["engines"]) == set(engines["engines"]) == set(growth["engines"])
    assert counts["verifiedPhysicalInstances"] == len(scope["discInstances"]) == sum(d.get("level")==15 for d in inventory["discs"])
    for item in reference["comparisons"].values():
        if item["winner"]:
            assert sum(item["winner"].values()) == 6 and item["evaluated"] > 0
            assert item["score"] == max(p["bestScore"] for p in item["pairResults"] if "bestScore" in p)
        elif not item.get("missingSlots"):
            assert item["pairResults"] and all("bestScore" not in p for p in item["pairResults"])
    copies=Counter(scope["discInstances"].values())
    unknown={n:roster[n]["engine"] for n in scope["unknownEngineLevel"]}
    assert set(unknown)=={n for n,a in roster.items() if a.get("engine") and not a.get("engineLevel") and not a.get("engineLevelKnown")}
    totals={"agentModels":len(scope["agents"]),"discModels":len(scope["sets"]),"physicalDiscs":sum(copies.values()),
            "engineModels":len(scope["engines"]),"equippedEngines":sum(scope["equippedEngineCounts"].values()),
            "agentEquipmentEstimates":sum(map(len,links["characters"].values())),
            "legalSixDiscBuilds":sum(bool(r["winner"]) for r in reference["comparisons"].values())}
    unresolved=mindscapes["unrevealed"]
    totals["agentModelsWithUnrevealedRanks"]=len(unresolved)
    totals["verifiedAgentsInPublishedScenarios"]=len(scope["agents"])-len(unresolved)
    totals["partialAgents"]=len(unresolved)
    totals["unmodeledSelectedObjects"]=0
    ledger={"scope":totals,"application":release_data["appSHA256"],"unknownEquippedEngineLevels":unknown,
            "agents":{},"discModels":{},"engineModels":{},"receipts":list(STAGES)}
    comparisons=["# 六盘词条固定与可用库存的套装对照","",
                 "每位代理人使用自己的参考动作、音擎、配队与同一批库存。固定词条列只替换套装名称。库存列保留其他代理人的占用，只使用 15 级实物。每个分数为该代理人在所列手法下的期望值。",""]
    lines=["# 本地模型审查结果","",
           f'覆盖本地快照的 {totals["agentModels"]} 位 60 级代理人、{totals["physicalDiscs"]} 张 15 级实物盘的 {totals["discModels"]} 种套装，以及 {totals["equippedEngines"]} 件已确认 60 级音擎的 {totals["engineModels"]} 种款式。每份数值对照均已通过。',"",
           "参考手法只计所列动作和条件。失衡、层数、覆盖率及怪物状态取本次假设。库存搜索使用 15 级盘，保留其他角色占用。手法覆盖率及整场伤害尚待游戏战斗记录。","",
           f'按下表的公开机制和参考工况验收，代理人 {totals["verifiedAgentsInPublishedScenarios"]} 位已验证，{len(unresolved)} 位部分建模。已通过两件、四件对照的套装 {len(discs)} 种。已通过等级、精炼和佩戴条件对照的音擎 {len(engines["engines"])} 种。入选范围内没有完全缺失的对象。另有 {len(unknown)} 件佩戴记录的音擎等级待核实。',"",
           "## 代理人","","|代理人|主动招式|练度场景|装备关联|参考手法|本库存最优组合|","|---|---:|---:|---:|---|---|"]
    for name in sorted(scope["agents"]):
        r=reference["comparisons"][name]
        winner="、".join(f"{s} ×{n}" for s,n in sorted((r["winner"] or {}).items(),key=lambda x:-x[1]))
        winner=winner or ("缺少 "+"/".join(map(str,r["missingSlots"]))+" 号位" if r.get("missingSlots") else "当前套装约束无合法组合")
        ledger["agents"][name]={"entry":scope["agents"][name],"status":"partial" if name in unresolved else "verified_for_listed_scenarios","skills":skills["agents"][name],"growth":growth["characters"][name],"mindscapes":mindscapes["agents"][name],
                                "rotation":rotations[name],"equipmentAssociations":links["characters"][name],
                                "fixedSixStats":r["fixed"],"inventory":{k:v for k,v in r.items() if k!="fixed"}}
        lines.append(f'|{name}|{skills["agents"][name]["actions"]}|{len(growth["characters"][name]["training"])}|{len(links["characters"][name])}|{rotations[name]["reference"]}|{winner}|')
        comparisons.extend([f"## {name}","",rotations[name]["reference"]+"。"+winner+"。",""])
        if "original" in r:
            comparisons.extend([f'原配期望 {r["original"]:,.2f}。已计算 {r["evaluated"]:,} 组。',""])
        if r.get("pairResults"):
            comparisons.extend(["| 四件套 | 两件套 | 固定词条期望 | 库存最优期望 | 已计算组合 |","|---|---|---:|---:|---:|"])
            for row in r["pairResults"]:
                value=lambda key: f'{row[key]:,.2f}' if row.get(key) is not None else '—'
                comparisons.append(f'|{row["fourPiece"]}|{row["twoPiece"]}|{value("sameStatsScore")}|{value("bestScore")}|{row["evaluated"]:,}|')
            comparisons.append("")
        else:
            comparisons.extend(["| 套装 | 固定词条两件收益 | 固定词条四件合计 |","|---|---:|---:|"])
            for row in r["fixed"]:
                pct=lambda key: (f'{row[key]:+.2f}%' if row.get(key) is not None else
                                 '仅选两件' if key=="fourGain" and row["pieces"]==2 else row.get("note") or '待估算')
                comparisons.append(f'|{row["name"]}|{pct("twoGain")}|{pct("fourGain")}|')
            comparisons.append("")
    lines+=["","逐角色的固定六盘及库存对照见 [套装比较](comparisons.md)，默认场景的原始结果在同目录 `inventory.json`。","",
            "## 驱动盘","","|套装|15 级实例|两件和四件实算|","|---|---:|---|"]
    for name in sorted(scope["sets"]):
        d=discs[name]
        assert "2" in d and "4" in d
        ledger["discModels"][name]={"entry":scope["sets"][name],"instances":copies[name],"tests":d}
        lines.append(f'|{name}|{copies[name]}|通过{"，含关闭触发对照" if "zero" in d else ""}|')
    lines+=["","## 音擎","","|音擎|60 级件数|精炼档位|佩戴与条件对照|","|---|---:|---:|---:|"]
    for name in sorted(scope["engines"]):
        e=engines["engines"][name]
        ledger["engineModels"][name]={"entry":scope["engines"][name],"copies":scope["equippedEngineCounts"][name],
            "growth":growth["engines"][name],"refinementsAndCases":e,"stationDiscrepancies":[p for p in growth["sourceConflicts"] if p["engine"]==name]}
        lines.append(f'|{name}|{scope["equippedEngineCounts"][name]}|5|{len(e["cases"])}|')
    lines+=["","## 证据范围","",
            f'- 真实缓存核对了 {growth["totals"]["recordedWhiteFields"]} 项角色白值、{growth["totals"]["recordedEnginePrimaries"]} 件音擎主属性和每张实物盘的槽位、词条、强化及占用。',
            "- 席德跨账号对照使用同一真实缓存建立两份隔离账号。练度、手法、队友、影画和显式零值分别切换。",
            f'- 角色与装备规则来自情报站、战绩的游戏说明及公开的逐级游戏数据。{len(growth["sourceConflicts"])} 个情报站武器成长单元格与数表不一致，已独立按原始值和成长公式复核。详见同目录 `growth.json` 的 sourceConflicts。',
            "- 覆盖率、平均层数、动作次数均为可手动替换的情景估算。异常若由队友施加，按原异常强度显示可核验倍率。",
            "- 手法按输入的命中和资源条件验收。亲卫队小猪列出单次攻击基数，月城柳分列历史紊乱比例与精通附伤；预测整场贡献还需要对应的召唤物命中记录和异常来源。挽昼四画额外积攒与二画的合并方式按同项加算，尚待同一目标的实战对照。",
            "- 缓存未给出音擎等级的佩戴记录为 "+"、".join(f"{n}（{e}）" for n,e in unknown.items())+"。未装备音擎的完整清单在此快照中不可见。"]
    for n,ranks in unresolved.items():
        lines.append(f'- {n}的影画 {",".join(map(str,ranks))} 在两份资料中均未揭示。需正式服公开效果说明和数值才能启用。')
    seed=batch("seed")
    def basic(case):
        if not case:
            return "未采样"
        if case["source"]=="default":
            return "未估算"
        return f'{100*sum(v for k,v in case["weights"].items() if k.split(".")[0]=="basic"):.2f}%'
    lines.extend(["","## 席德的跨账号与跨练度对照","",
                  "两份隔离测试账号使用同一份真实库存。表中是双强攻速切这一段的普攻基础倍率占比，局内增伤另算。","",
                  "| 对照 | 修正前 | 修正后 |","|---|---:|---:|"])
    for key,label in (("A","账号 A 原始练度"),("B","账号 B 相同练度"),("A_override","只给 A 手动设置普攻为零"),
                      ("B_after_override","此时重新读取 B"),("basic_1","只把普攻从 12 级降至 1 级"),
                      ("no_attack_ally","移除另一位强攻"),("rank_0","改为零影且钢能仍充足"),("hand_disabled","关闭参考手法")):
        lines.append(f'|{label}|{basic(previous_seed.get(key))}|{basic(seed[key])}|')
    lines.extend(["","|同一手法|重戮|崩坠|啄木鸟有效层数|拂晓普攻覆盖率|机巧心种有效层数|",
                  "|---|---:|---:|---:|---:|---:|"])
    for key,label in (("A","普攻 12 级"),("basic_1","普攻 1 级"),("zero_triggers","三个装备条件显式归零")):
        row=seed[key]
        lines.append(f'|{label}|{row["weights"]["basic.slaughter"]*100:.2f}%|{row["weights"]["basic.downfall"]*100:.2f}%|'
                     f'{row["sets"]["啄木鸟电音"][0]}|{row["sets"]["拂晓生花"][0]*100:.0f}%|{row["engine"][0]}|')
    lines.extend(["","这段手法假定钢能与喧响值充足、两次铁萼雨幕后的普攻都在增益窗口内。啄木鸟两层来自普攻与强化特殊技暴击，机巧心种两层来自对应触发。"
                  "移除另一位强攻或停用这套手法后，装备回退至各自通用估算。零影在本段仍能执行同一动作序列，但每次崩坠需要更多钢能，失去一影增益。"])
    save(output/"coverage.json",ledger)
    (output/"coverage.md").write_text("\n".join(lines)+"\n",encoding="utf-8")
    (output/"comparisons.md").write_text("\n".join(comparisons)+"\n",encoding="utf-8")
    print(json.dumps(totals,ensure_ascii=False), flush=True)


def main():
    p=argparse.ArgumentParser(description=__doc__)
    for key in ("directory","app","output"):
        p.add_argument("--"+key,type=Path,required=True)
    p.add_argument("--web",type=Path,default=ROOT/"frontend"/"dist")
    p.add_argument("--resume",action="store_true",help="Reuse successful receipts only for exactly these inputs and scripts")
    a=p.parse_args()
    directory,app,web,out=(getattr(a,k).resolve() for k in ("directory","app","web","output"))
    out.mkdir(parents=True,exist_ok=True)
    scope=directory/"wiki"/"scope.json"
    snapshot=directory/"inventory.json"
    key=fingerprint(app,web,directory)
    checkpoint=out/"stages.json"
    status=read(checkpoint) if a.resume and checkpoint.exists() else {}
    if status.get("fingerprint")!=key:
        status={"fingerprint":key,"passed":{}}
    for name in STAGES:
        receipt=out/(name+".json")
        if name in status["passed"] and receipt.is_file() and digest(receipt)==status["passed"][name]:
            continue
        print(f"[{name}]",flush=True)
        if name=="release":
            release(app,web,read(scope),receipt)
        else:
            script="inventory" if name=="inventory-reference" else name
            args=[sys.executable,"-X","utf8",str(HERE/(script+".py")),"--app",str(app),"--receipt",str(receipt)]
            if name=="seed":
                args+=["--snapshot",str(snapshot),"--verify"]
            elif script=="inventory":
                args+=["--snapshot",str(snapshot),"--scope",str(scope)]
                if name=="inventory-reference":
                    args.append("--reference")
            elif name=="discs":
                args+=["--scope",str(scope)]
            else:
                args+=["--directory",str(directory)]
            subprocess.run(args,check=True)
        status["passed"][name]=digest(receipt)
        save(checkpoint,status)
    old=directory/"seed-before.json"
    document(out,read(scope),read(snapshot),read(old) if old.exists() else {})


if __name__=="__main__":
    main()
