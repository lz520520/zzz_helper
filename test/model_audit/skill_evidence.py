"""Cache a pinned public skill-data export for a second check of the encyclopedia tables."""

import argparse
import ast
from concurrent.futures import ThreadPoolExecutor
from decimal import Decimal
import json
from pathlib import Path
import re
import urllib.request

from seed import save
from training_catalog import read


REPO="genshin-optimizer/zzz-hakushin-data"
REFERENCE=re.compile(r"\{Skill:(\d+),\s*Prop:(\d+)\}")
SKILLS={"Basic":"basic_attack","Dodge":"dodge","Assist":"assist","Chain":"chain_attack","Special":"special_attack"}

# Manually identified bilingual rows whose encyclopedia transcription disagrees
# with ranks of the named game-data field. Never relax matching for other rows.
NAMED_ROWS = {
    (1371,"普通攻击：霄云劲","一段","damage"): ("Basic Attack: Cirrus Strike","1st-Hit DMG Multiplier"),
    (1371,"普通攻击：霄云劲","二段","daze"): ("Basic Attack: Cirrus Strike","2nd-Hit Daze Multiplier"),
    (1371,"普通攻击：霄云劲","四段","damage"): ("Basic Attack: Cirrus Strike","4th-Hit DMG Multiplier"),
    (1371,"快速支援：流云影身","合计","damage"): ("Quick Assist: Cloudstream Shadow","DMG Multiplier"),
    (1551,"普通攻击：余晖","三段","damage"): ("Basic Attack: Emberglow","3rd-Hit DMG Multiplier"),
    (1551,"支援突击：重睹天日","合计","damage"): ("Assist Follow-Up: Return to Daylight","DMG Multiplier"),
    (1551,"终结技：万军诛绝","合计","daze"): ("Ultimate: Total Annihilation","Daze Multiplier"),
    (1501,"连携技：梦幻联动","合计","damage"): ("Chain Attack: Dream Collab","DMG Multiplier"),
    (1381,"支援突击：直击先导","合计","daze"): ("Assist Follow-Up: Conducting Blow","Daze Multiplier"),
}


def numeric(node):
    if isinstance(node,ast.Constant) and type(node.value) is int:
        return Decimal(node.value)
    if isinstance(node,ast.BinOp):
        left,right=numeric(node.left),numeric(node.right)
        if isinstance(node.op,ast.Add): return left+right
        if isinstance(node.op,ast.Mult): return left*right
        if isinstance(node.op,ast.Div): return left/right
    raise ValueError("unsupported skill table expression")


def published_curves(record, potential=None):
    curves={}
    for family,tree in record["Skill"].items():
        for entry in tree["Description"]:
            if entry.get("Potential") and potential not in entry["Potential"]:
                continue
            for p in entry.get("Param",[]):
                if p.get("Potential") and potential not in p["Potential"]:
                    continue
                field=next((k for word,k in (("Daze Multiplier","daze"),("Abloom Multiplier","abloom"),("DMG Multiplier","damage")) if word in p["Name"]),None)
                if not field or not REFERENCE.search(p["Desc"]):
                    continue
                values=[]
                for level in range(16):
                    def number(m):
                        r=p["Param"].get(m[1])
                        if not r or r.get("Format")!="%" or not isinstance(r.get("Main"),int) or not isinstance(r.get("Growth"),int):
                            return "?"
                        return "("+str(r["Main"]+r["Growth"]*level)+"/100)"
                    formula=REFERENCE.sub(number,p["Desc"]).replace("{","(").replace("}",")").strip()
                    if not re.fullmatch(r"[0-9()\s+*/]+",formula):
                        break
                    try:
                        values.append(float(numeric(ast.parse(formula,mode="eval").body)))
                    except (SyntaxError,ValueError,ArithmeticError):
                        break
                if len(values)==16:
                    curves.setdefault((SKILLS[family],field),[]).append((tuple(values),entry["Name"],p["Name"]))
    return curves


# The potential unlock is separate from mindscape and skill level. These seven
# named actions and the changed third hit have distinct game-data IDs.
AWAKENED_ACTIONS = {
    1191: {
        "Basic Attack: Glacial Blade Wave": ("普通攻击：冰刃浪", "basic", "ice"),
        "Basic Attack: Icy Blade": ("普通攻击：霜锋", "basic", "ice"),
    },
    1201: {
        "Chasing Thunder": ("逐雷", "dash", "electric"),
        "EX Special Attack: Nowhere to Run - Patrol": ("强化特殊技：地网·巡弋", "special.ex", "electric"),
        "Zanshin - Scattered Blossoms": ("残心·散华", "ultimate", "electric"),
    },
    1141: {"Assist Follow-Up: Vengeful Counterattack - Glacial Waltz": ("支援突击：复仇反扑·冰舞", "assist.followup", "ice")},
    1381: {"Special Attack: Azure Flash - Boundary": ("特殊技：苍光·临界", "special", "electric")},
}
STAGES = {"": "合计", "Additional": "附加", "1st-Hit": "一段", "2nd-Hit": "二段",
          "to Small Enemies": "小体型", "to Medium Enemies": "中体型", "to Large Enemies": "大体型"}


def awakened_techniques(entries, record, source):
    ident = int(record["Id"])
    names = AWAKENED_ACTIONS.get(ident, {})
    if not names:
        return
    curves = published_curves(record, record["Potential"][0])
    for en, (name, move, element) in names.items():
        rows = {}
        for (family, field), group in curves.items():
            for series, action, label in group:
                if action != en:
                    continue
                stage = STAGES[re.sub(r"(DMG|Daze) Multiplier", "", label).strip()]
                row = rows.setdefault(stage, {"name":stage})
                if field in row and row[field] != list(series):
                    raise ValueError((en, stage, field))
                row[field] = list(series)
                skill = family
        if not rows or any(a["name"] == name for a in entries):
            raise ValueError((ident, name))
        entries.append({"name":name, "move":move, "element":element, "skill":skill, "rows":list(rows.values()),
                        "minPotential":1, "condition":"潜能Ⅰ解锁", "additionalSource":source})
    if ident == 1381:
        basic = next(a for a in entries if a["name"] == "普通攻击：电击穿")
        row = next(r for r in basic["rows"] if r["name"] == "三段")
        for field, label in (("damage", "DMG"), ("daze", "Daze")):
            for potential, key in ((0, field), (record["Potential"][0], "awakened" + field.title())):
                sets = published_curves(record, potential)[("basic_attack", field)]
                value, = {series for series, action, title in sets if action == "Basic Attack: Penetrating Shock" and title == f"3rd-Hit {label} Multiplier"}
                row[key] = list(value)
        basic["additionalSource"] = source


def complete_missing(entries, record):
    """Use a unique curve matching at least eight published ranks within display precision."""
    curves=published_curves(record)
    fills=[]
    for action in entries:
        for row in action["rows"]:
            for field,values in row.items():
                if field=="name" or None not in values or sum(v is not None for v in values)<8:
                    continue
                named=NAMED_ROWS.get((int(record["Id"]),action["name"],row["name"],field))
                matching={}
                for series,action_name,field_name in curves.get((action["skill"],field),[]):
                    differences=[i for i,v in enumerate(values) if v is not None and abs(v-series[i])>.051]
                    if named:
                        rounding_pair = differences==[0,11] and all(abs(values[i]-series[i])<.101 for i in differences)
                        if (action_name,field_name)!=named or (len(differences)>1 and not rounding_pair):
                            continue
                    elif differences:
                        continue
                    if sum(v is not None for v in values)-len(differences)>=8:
                        matching[series]=(action_name,field_name,differences)
                if len(matching)!=1:
                    continue
                series,(action_name,field_name,differences)=next(iter(matching.items()))
                missing=[i for i,v in enumerate(values) if v is None]
                corrections=[{"level":i+1,"station":values[i],"gameData":series[i]} for i in differences]
                for i in missing+differences:
                    values[i]=series[i]
                fills.append({"action":action["name"],"stage":row["name"],"field":field,"levels":[i+1 for i in missing],
                              "exportAction":action_name,"exportField":field_name,"correctedStationLevels":corrections})
    return fills


def fetch(directory):
    scope=read(directory/"wiki"/"scope.json")["agents"]
    names={a["gameId"]:a["name"] for a in read(directory/"inventory.json")["agents"] if a["name"] in scope}
    dest=directory/"public"/"skills"
    manifest=dest/"manifest.json"
    if manifest.exists():
        stamp=read(manifest)
    else:
        api=f"https://api.github.com/repos/{REPO}"
        def get(url):
            with urllib.request.urlopen(url,timeout=25) as f:
                return json.load(f)
        revision=get(api+"/commits/master")["sha"]
        paths={p["path"] for p in get(api+f"/git/trees/{revision}?recursive=1")["tree"]}
        stamp={"repository":REPO,"revision":revision,
               "available":[i for i in names if f"character/{i}.json" in paths]}
        save(manifest,stamp)
    def get_actor(ident):
        filename=dest/f"{ident}.json"
        if not filename.exists():
            url=f"https://raw.githubusercontent.com/{REPO}/{stamp['revision']}/character/{ident}.json"
            with urllib.request.urlopen(url,timeout=25) as f:
                data=json.load(f)
            if int(data["Id"])!=ident:
                raise ValueError(ident)
            save(filename,data)
    with ThreadPoolExecutor(4) as pool:
        list(pool.map(get_actor,stamp["available"]))
    print(len(stamp["available"]), "available public records at", stamp["revision"])


if __name__=="__main__":
    cli=argparse.ArgumentParser(description=__doc__)
    cli.add_argument("directory",type=Path)
    fetch(cli.parse_args().directory)
