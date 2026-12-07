"""Transcribe level-indexed action coefficients from the cached public encyclopedia."""

import argparse
from collections import Counter
from decimal import Decimal
import html
import json
from pathlib import Path
import re

from growth import components, plain
from seed import save
from skill_evidence import awakened_techniques, complete_missing
from training_catalog import read


SKILLS = {"普攻":"basic_attack", "闪避":"dodge", "支援技":"assist",
          "特殊技":"special_attack", "终结技":"chain_attack", "连携技":"chain_attack"}
MOVES = {"普通攻击":"basic", "冲刺攻击":"dash", "闪避反击":"dodge", "闪避":"dodge",
         "强化特殊技":"special.ex", "特殊技":"special", "连携技":"chain", "终结技":"ultimate",
         "支援突击":"assist.followup", "快速支援":"assist", "反制支援":"assist",
         "招架支援":"assist", "支援技":"assist", "追加攻击":"follow_up"}
VARIANTS = {("「席德」","普通攻击：落华·重戮"):"basic.slaughter",
            ("「席德」","普通攻击：落华·崩坠"):"basic.downfall"}
ELEMENTS = {"火":"fire", "冰":"ice", "电":"electric", "物理":"physical", "以太":"ether",
            "风":"wind", "流明":"lumiflux", "烈霜":"ice", "玄墨":"ether", "燎源":"fire"}
TERM = r"(\d+(?:\.\d+)?)%(?:\*(\d+))?"


def multiplier(formula):
    formula = re.sub(r"\s", "", formula).translate(str.maketrans("×x％＋", "**%+"))
    if not re.fullmatch(TERM + "(?:\\+" + TERM + ")*", formula):
        return None
    value = sum(Decimal(v)*int(hits or 1) for v, hits in re.findall(TERM, formula))
    return int(value) if value == int(value) else float(value)


def field_name(label, table):
    for fragment, field in (("失衡倍率","daze"),("伤害倍率","damage"),("异放倍率","abloom"),("耀变倍率","flare")):
        if fragment in label:
            stage = label.replace(fragment, "").strip() or "合计"
            variant = table.removesuffix(fragment) if table.endswith(fragment) else ""
            return field, (variant+" · "+stage if variant else stage)
    if label.endswith("倍率") and table in ("伤害倍率","失衡倍率"):
        return ("damage" if table == "伤害倍率" else "daze"), label[:-2].strip() or "合计"
    return None, None


def extract(name, doc):
    results, pending = [], set()
    talents = components(doc, "role_talent")[0]["list"]
    for tab in talents:
        skill = SKILLS.get("".join(tab["tab_name"].split()))
        if not skill:
            continue
        for item in tab.get("children", []):
            title = plain(item["title"])
            if not title:
                continue
            by_stage = {}
            conflicting = set()
            for rank in item.get("growth") or []:
                if not str(rank["name"]).isdecimal():
                    continue
                level = int(rank["name"])
                if not 1 <= level <= 16:
                    continue
                for table in rank.get("children", []):
                    for row in table.get("row", []):
                        for cell in row:
                            if not isinstance(cell, str):
                                continue
                            cell = re.sub(r"</p\s*>|<br\s*/?>|</div>", "\n", cell, flags=re.I)
                            for line in cell.splitlines():
                                text = html.unescape(plain(line)).strip()
                                parts = re.split(r"[:：]", text, maxsplit=1)
                                if len(parts)!=2:
                                    if text and ("倍率" in text or re.fullmatch(TERM,text)):
                                        pending.add((title, text))
                                    continue
                                label, expr = parts
                                heading = table.get("name", "").strip()
                                field, stage = field_name(label.strip(), heading)
                                if not field:
                                    continue
                                if field=="damage" and "失衡" in heading or field=="daze" and "伤害" in heading:
                                    pending.add((title, heading+"栏标为"+label))
                                    continue
                                value = multiplier(expr)
                                if value is None:
                                    pending.add((title, label))
                                    continue
                                data = by_stage.setdefault(stage, {"name":stage}).setdefault(field, [None]*16)
                                key = (stage, field, level)
                                if key in conflicting:
                                    continue
                                if data[level-1] is not None and data[level-1] != value:
                                    pending.add((title, f"{stage} {field} Lv.{level} 标为 {data[level-1]} 和 {value}"))
                                    conflicting.add(key)
                                    data[level-1] = None
                                    continue
                                data[level-1] = value
            if not by_stage:
                continue
            for s in by_stage.values():
                for field, values in s.items():
                    if field != "name" and any(v is None for v in values):
                        absent = ",".join(str(i+1) for i,v in enumerate(values) if v is None)
                        pending.add((title, s["name"]+" "+field+" 缺等级 "+absent))
            family = re.split(r"[:：]", title, maxsplit=1)[0]
            text = plain(item.get("desc", ""))
            elements = {elt for zh,elt in ELEMENTS.items() if re.search(zh+r"(?:属性)?(?:锐化|贯穿|异常)?伤害",text)}
            record = {"name":title, "skill":skill, "move":VARIANTS.get((name,title), MOVES.get(family, "other")),
                      "rows":list(by_stage.values())}
            if len(elements)==1:
                record["element"] = next(iter(elements))
            results.append(record)
    names = Counter(r["name"] for r in results)
    if names and max(names.values())>1:
        raise ValueError((name, [k for k,v in names.items() if v>1]))
    return results, sorted(pending)


def build(directory, output, receipt):
    scope = read(directory / "scope.json")
    supplemental=directory.parent/"public"/"skills"
    manifest=read(supplemental/"manifest.json")
    ids={a["name"]:a["gameId"] for a in read(directory.parent/"inventory.json")["agents"]}
    status = {}
    groups = []
    counts = Counter()
    for name, ident in scope["agents"].items():
        entries, unknown = extract(name, read(directory / f"{ident}.json"))
        if not entries:
            raise ValueError(name+" 没有公开技能倍率表")
        fills=[]
        if ids[name] in manifest["available"]:
            record = read(supplemental/f"{ids[name]}.json")
            fills=complete_missing(entries, record)
            supplemented={f["action"] for f in fills}
            for entry in entries:
                if entry["name"] in supplemented:
                    entry["additionalSource"]=f'https://github.com/{manifest["repository"]}/blob/{manifest["revision"]}/character/{ids[name]}.json'
            awakened_techniques(entries, record, f'https://github.com/{manifest["repository"]}/blob/{manifest["revision"]}/character/{ids[name]}.json')
        if ids[name] == 1601:
            source="https://zzz.gachabase.net/agents/1601/sunbringer/release/3.4.0/20966653?lang=chs"
            entry=next(a for a in entries if a["name"]=="支援突击：不灭热忱")
            row=next(r for r in entry["rows"] if r["name"]=="合计")
            values=row["damage"]
            if (values[0],values[2],values[11])!=(527.6,623.6,1055.6) or values[1] not in (None,575.6):
                raise ValueError("不灭热忱的倍率表已变更，请核对 1601113")
            if values[1] is None:
                values[1]=575.6
                entry["additionalSource"]=source
                fills.append({"action":entry["name"],"stage":row["name"],"field":"damage","levels":[2],
                              "source":source,"exportField":"伤害倍率 1601113"})
        if name == "知更鸟":
            entry = next(t for t in entries if t["name"] == "强化特殊技：震律齐鸣")
            row = next(r for r in entry["rows"] if r["name"] == "额外")
            row.update(scaleStat="hp", rankMultiplier={6: 2})
            entry["condition"] = "震律齐鸣的合计行取攻击力。重击另外按最大生命值结算额外行，六影时该行倍率翻倍。完整命中时各取一次。"
        if name == "照":
            entry = next(t for t in entries if t["name"] == "普通攻击：最终裁决")
            description = next(x["Desc"] for x in record["Skill"]["Basic"]["Description"] if x["Name"]=="Basic Attack: Final Verdict")
            assert "{CAL:0.12+AvatarSkillLevel(0)*0.01,100,2}%" in description
            entry["rows"].append({"name":"每秒蓄力附伤","scaleStat":"hp","rankMultiplier":{6:1.4},
                                  "damage":[12+i for i in range(1,17)]})
            entry["additionalSource"]=f'https://github.com/{manifest["repository"]}/blob/{manifest["revision"]}/character/{ids[name]}.json'
            entry["condition"]="蓄力附伤按普攻等级和最大生命结算。最终裁决、连携或支援突击终结一击消耗蓄力时，按实际整秒数添加这行，每次最多五秒。"
        if name == "月城 柳":
            for entry in entries:
                for row in entry["rows"]:
                    if row["name"] == "额外附加" and entry["name"] in ("强化特殊技：月华流转","终结技：雷影天华"):
                        row["polarity"] = row.pop("damage")
                        entry["condition"]="额外附加为极性紊乱的精通附伤。局内面板的异常事件列出原紊乱比例和附伤基数。"
        if name == "卢西娅·艾洛温":
            entry=next(t for t in entries if t["name"]=="强化特殊技：死神协奏曲·破晓")
            next(r for r in entry["rows"] if r["name"]=="[合唱]额外")["scaleStat"]="hp"
            entry["condition"]="合唱的最后一击另取一次［合唱］额外行，按最大生命值及强化特殊技等级计算。"
        if name == "露西亚娜·德·蒙特夫":
            for entry in entries:
                if entry["name"].startswith("亲卫队小猪："):
                    for row in entry["rows"]:
                        if "damage" in row:row["summon"]=row.pop("damage")
                    entry["condition"]="按亲卫队小猪攻击力计算，局内面板单列各招式命中的伤害基数。"
        counts["additionalLevelCoefficients"]+=sum(len(f["levels"]) for f in fills)
        status[name] = {"entry":ident, "actions":len(entries), "stationDiscrepancies":unknown,"verifiedAdditions":fills}
        lines = [json.dumps(a, ensure_ascii=False, separators=(",",":")) for a in entries]
        groups.append("  "+json.dumps(name, ensure_ascii=False)+": [\n    "+",\n    ".join(lines)+"\n  ]")
        counts["agents"] += 1
        counts["actions"] += len(entries)
        counts["levelCoefficients"] += sum(sum(v is not None for v in values) for a in entries
                                          for row in a["rows"] for key,values in row.items() if isinstance(values,list))
    output.write_text("{\n"+",\n".join(groups)+"\n}\n", encoding="utf-8")
    save(receipt, {"totals":dict(counts), "supplementalRevision":manifest["revision"], "agents":status})
    print(dict(counts))


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    for flag in ("directory","output","receipt"):
        parser.add_argument("--"+flag,type=Path,required=True)
    args=parser.parse_args()
    build(args.directory,args.output,args.receipt)
