"""Freeze the eligible inventory and cache the matching public encyclopedia entries."""

import argparse
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import time
import unicodedata
import urllib.parse
import urllib.request


CDN = "https://act-api-takumi-static.mihoyo.com"
# The record and encyclopedia use different names for Robin's Defense engine.
# Entry 2333 matches the passive 华章夜曲 and its five refinement tiers.
ENGINE_WIKI_NAMES = {"星韵流彩": "星韵流转"}


def public_data(path, params):
    url = CDN + path + "?" + urllib.parse.urlencode({"lang": "zh-cn", "app_sn": "zzz_wiki", **params})
    req = urllib.request.Request(url, headers={"x-rpc-wiki_app": "zzz"})
    for attempt in range(3):
        try:
            with urllib.request.urlopen(req, timeout=20) as f:
                result = json.load(f)
        except OSError:
            if attempt == 2:
                raise
            time.sleep(attempt + 1)
            continue
        if result["retcode"] != 0:
            raise ValueError(f"Official entry returned {result['retcode']} for {params}")
        return result["data"]


def write(path, data):
    tmp = path.with_suffix(".part")
    tmp.write_text(json.dumps(data, ensure_ascii=False, indent=2), encoding="utf-8")
    tmp.replace(path)


def normalized(name):
    return "".join(c for c in unicodedata.normalize("NFKC", name) if c.isalnum())


def cache_entries(snapshot, directory):
    directory.mkdir(parents=True, exist_ok=True)
    roster = snapshot["agents"]
    agents = {a["name"]: a.get("shortName", "") for a in roster if a.get("level") == 60}
    discs = [d for d in snapshot["discs"] if d.get("level") == 15]
    engines = Counter(a["engine"] for a in roster if a.get("engine") and a.get("engineLevel") == 60)
    items = {}
    for group, channel, names in (("agents", 43, agents), ("engines", 45, engines),
                                  ("sets", 46, Counter(d["set"] for d in discs))):
        directory_file = directory / f"channel-{channel}.json"
        if not directory_file.exists():
            data = public_data("/common/blackboard/zzz_wiki/v1/home/content/list", {"channel_id": channel})
            write(directory_file, data["list"][0]["list"])
        entries = json.loads(directory_file.read_text(encoding="utf-8"))
        by_name = {normalized(e["title"]): e for e in entries}
        matches = {}
        for name in sorted(names):
            lookup = ENGINE_WIKI_NAMES.get(name, name) if group == "engines" else name
            entry = by_name.get(normalized(lookup))
            if entry is None and group == "agents":
                entry = by_name.get(normalized(agents[name]))
            matches[name] = entry["content_id"] if entry else None
        items[group] = matches
    scope = {**items, "discInstances": {d["id"]: d["set"] for d in discs}, "equippedEngineCounts": engines,
             "unknownEngineLevel": [a["name"] for a in roster if a.get("engine") and not a.get("engineLevel") and not a.get("engineLevelKnown")]}
    write(directory / "scope.json", scope)

    def fetch(entry_id):
        path = directory / f"{entry_id}.json"
        if not path.exists():
            page = public_data("/hoyowiki/zzz/wapi/entry_page", {"entry_page_id": entry_id})["page"]
            if str(page["id"]) != str(entry_id):
                raise ValueError(f"Entry ID mismatch for {entry_id}")
            write(path, page)

    entry_ids = sorted({v for group in items.values() for v in group.values() if v})
    with ThreadPoolExecutor(max_workers=3) as pool:
        list(pool.map(fetch, entry_ids))
    print("Eligible discs", len(discs), "equipped max-level engine records", sum(engines.values()))
    for group, rows in items.items():
        print(group, len(rows), "unmatched", [k for k, v in rows.items() if not v])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path)
    parser.add_argument("directory", type=Path)
    args = parser.parse_args()
    cache_entries(json.loads(args.snapshot.read_text(encoding="utf-8")), args.directory)
