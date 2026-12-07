"""Rebuild transferable training tables from public game data, preserving authored effects."""

import argparse
import json
from pathlib import Path
import re


# Property units in the game tables. Flat HP/ATK/DEF growth is in 1/10000 point.
PROPERTIES = {
    "11101": ("hp", 1), "12101": ("attack", 1), "13101": ("defense", 1),
    "11102": ("hp_bonus",10000), "12102": ("attack_bonus",10000), "13102": ("defense_bonus",10000),
    "12201": ("impact",1), "12202": ("impact_bonus",10000),
    "20101": ("critical_rate",10000), "20103": ("critical_rate",10000),
    "21101": ("critical_damage",10000), "21103": ("critical_damage",10000),
    "21301": ("sharp_crit_damage",10000), "23101": ("penetration_radio",10000), "23103": ("penetration_radio",10000),
    "30501": ("energy_regen",100), "30502": ("energy_regen_bonus",10000),
    "31201": ("anomaly_proficiency",1), "31203": ("anomaly_proficiency",1),
    "31401": ("anomaly_mastery",1), "31402": ("anomaly_mastery_bonus",10000),
    "32001": ("adrenaline_regen",100), "32401": ("sharp_energy_regen",100),
}


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def properties(raw, scale=1):
    mapped = {}
    for ident, value in raw.items():
        if value:
            name, unit = PROPERTIES[str(ident)]
            n = value / (unit*scale)
            mapped[name] = int(n) if n.is_integer() else n
    return mapped


def inline(value):
    return json.dumps(value, ensure_ascii=False, separators=(", ",": "))


# Camp is the game's team-passive faction. The encyclopedia's addition_text
# can instead be a title (e.g. 虚狩·心念无我). Sub-units on battle records
# also share the same Camp number.
CAMPS = {1:"狡兔屋", 2:"维多利亚家政", 3:"白祇重工", 4:"卡吕冬之子", 5:"防卫军",
         6:"对空洞特别行动部第六课", 7:"治安局", 8:"天琴座", 9:"反舌鸟", 10:"云岿山",
         11:"怪啖屋", 12:"坎卜斯黑枝", 13:"妄想天使", 15:"法厄同", 16:"罗斯凯利法", 17:"达识结社"}


def faction_name(actor, directory):
    source = directory / "public" / "skills" / f"{actor['gameId']}.json"
    if source.exists():
        camp, = read(source)["Camp"]
        return CAMPS[int(camp)]
    # For entries newer than the public numeric export use the battle record's
    # published affiliation. It is common character metadata across accounts.
    return actor["faction"].split("·", 1)[0]


def render(path, public):
    old = path.read_text(encoding="utf-8")
    # Keep authors' comments, triggers and rotations outside the generated section.
    parts = re.split(r"(?m)^(?=- name: )", old)
    head, records = parts[0], {}
    for part in parts[1:]:
        name = part.splitlines()[0].removeprefix("- name: ")
        records[name] = re.sub(r"(?ms)^  # public training\n.*?^  # end public training\n", "", part)
    for name, aliases, lines in public:
        candidates=[n for n in dict.fromkeys((name,*aliases)) if n in records]
        if len(candidates)>1:
            raise ValueError(f"ambiguous model for {name}: {candidates}")
        old_name=candidates[0] if candidates else name
        record=records.pop(old_name, f"- name: {name}\n")
        lines = ([f"  aliases: {inline(sorted(set(aliases) - {name}))}"] if set(aliases)-{name} else []) + lines
        _,_,body=record.partition("\n")
        for tag in ("self_attribute","specialty"):
            if any(v.startswith(f"  {tag}:") for v in lines):
                body=re.sub(rf"(?m)^  {tag}:.*\n","",body)
        records[name] = (f"- name: {name}\n  # public training\n" + "\n".join(lines)
                         + "\n  # end public training\n" + body)
    path.write_text(head + "".join(v.rstrip()+"\n" for v in records.values()), encoding="utf-8")


def build(snapshot, directory, res):
    scope=read(directory/"wiki"/"scope.json")
    avatar_table=read(directory/"public"/"avatars.json")
    weapon_table=read(directory/"public"/"weapons.json")
    names=read(directory/"public"/"locs.json")["zh-cn"]
    evidence = read(directory/"public"/"skills"/"manifest.json")
    weapons={names[w["ItemName"]]:(int(k),w) for k,w in weapon_table.items() if w["ItemName"] in names}
    agents=[]
    for a in snapshot["agents"]:
        name=a["name"]
        if name not in scope["agents"]:continue
        ident=a["gameId"]; raw=avatar_table[str(ident)]
        short=names[raw["Name"]]; wiki=read(directory/"wiki"/f'{scope["agents"][name]}.json')
        faction=faction_name(a,directory)
        potential=max((int(g["name"]) for m in wiki["modules"] for c in m["components"]
                       if c["component_id"]=="role_talent" for t in json.loads(c["data"])["list"]
                       for item in t["children"] if "潜能觉醒" in item["title"]
                       for g in item["growth"] if g["name"].isdigit()),default=0)
        aliases=list(dict.fromkeys(filter(None,[short,wiki["name"],a.get("shortName"),name.replace(" ","")])))
        if name=="星见 雅":aliases.append("星见雅")
        if name=="浮波 柚叶":aliases.append("浮波柚叶")
        base_element=raw["ElementTypes"][-1]
        element={"Elec":"electric","Physics":"physical","Lumen":"lumiflux"}.get(base_element,base_element.lower())
        assert element==a["element"], (name,element,a["element"])
        lines=[f"  game_id: {ident}", f"  source: 绳网情报站 3.4 https://baike.mihoyo.com/zzz/wiki/content/{wiki['id']}/detail",
               f"  specialty: {raw['ProfessionType'].lower()}", f"  self_attribute: {element}", f"  faction: {inline(faction)}", "  growth:",
               "    base: "+inline(properties(raw["BaseProps"])),
               "    per_level: "+inline(properties(raw["GrowthProps"],10000)),
               "    promotion: "+inline([properties(v) for v in raw["PromotionProps"]]),
               "    core: "+inline([properties(v) for v in raw["CoreEnhancementProps"]])]
        assert len(raw["PromotionProps"])==6 and len(raw["CoreEnhancementProps"])==7
        if ident in evidence["available"]:
            prefs = read(directory/"public"/"skills"/f"{ident}.json")["FairyRecommend"]
            pairs = [[prefs["Slot4"], prefs["Slot2"]]] + [x["SuitList"] for x in prefs["AltBuild"] if len(x["SuitList"]) == 2]
            four, two = [[names[f"EquipmentSuit_{i}_name"].strip() for i in dict.fromkeys(pair[pos] for pair in pairs)]
                         for pos in (0, 1)]
            choices = {"four":four, "two":two, "basis":"游戏推荐配装",
                       "source":f'https://github.com/{evidence["repository"]}/blob/{evidence["revision"]}/character/{ident}.json'}
            lines.insert(2, "  set_candidates: "+inline(choices))
        if potential: lines.insert(2, f"  max_potential: {potential}")
        agents.append((name,aliases,lines))
    render(res/"agents.yml",agents)
    engines=[]
    for name,id in scope["engines"].items():
        ident,raw=weapons[name]; wiki=read(directory/"wiki"/f"{id}.json")
        base,sub=raw["MainStat"],raw["SecondaryStat"]
        lines=[f"  game_id: {ident}", f"  source: 绳网情报站 3.4 https://baike.mihoyo.com/zzz/wiki/content/{id}/detail",
               f"  specialty: {raw['ProfessionType'].lower()}","  growth:",
               "    base: "+inline(properties({base["PropertyId"]:base["PropertyValue"]})),
               "    secondary: "+inline(properties({sub["PropertyId"]:sub["PropertyValue"]}))]
        engines.append((name,[wiki["name"]],lines))
    render(res/"engines.yml",engines)


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory",type=Path,help="Frozen inventory.json, wiki/ and public/ directories")
    parser.add_argument("--res",type=Path,default=Path("res"))
    args=parser.parse_args()
    build(read(args.directory/"inventory.json"),args.directory,args.res)
