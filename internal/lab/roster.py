"""Read the signed-in user's ZZZ battle records through genshin.py."""
import asyncio
import json
import sys

import aiohttp
import genshin
from genshin.client.manager import CookieManager
from genshin.models.model import Aliased
from genshin.models.zzz.character import ZZZDisc, ZZZFullAgent, ZZZProperty

RISK_API = "https://api-takumi.mihoyo.com/event/toolcomsrv/risk/"
APP_KEY = "game_record_zzz"


class RecordCookies(CookieManager):
    """Keep the request context MiYouShe asks for when issuing a human check."""

    def __init__(self, cookies):
        super().__init__(cookies)
        self.path = ""
        self.trace_id = ""
        self.approved = ""
        self.granted_reads = 0
        self.trace = aiohttp.TraceConfig()
        self.trace.on_request_start.append(self.authorize_record)
        self.trace.on_request_redirect.append(self.drop_grant_on_redirect)
        self.trace.on_request_end.append(self.record_response)

    async def authorize_record(self, session, context, params):
        url = params.url
        if (self.approved and url.scheme == "https" and url.host == "api-takumi-record.mihoyo.com" and url.port == 443
                and url.path.startswith("/event/game_record_zzz/api/zzz/")):
            params.headers["x-rpc-challenge"] = self.approved
            self.granted_reads += 1

    async def drop_grant_on_redirect(self, session, context, params):
        params.headers.pop("x-rpc-challenge", None)

    async def record_response(self, session, context, params):
        self.path = str(params.url.with_query(None))
        self.trace_id = params.response.headers.get("x-trace-id", "")

    def create_session(self, **kwargs):
        return super().create_session(trace_configs=[self.trace], **kwargs)


def risk_headers(path, trace):
    headers = {"x-rpc-challenge_game": "8", "x-rpc-challenge_path": path, "x-rpc-gt_version": "v4"}
    if trace:
        headers["x-rpc-challenge_trace"] = trace
    return headers


def upstream_error(exc):
    code = getattr(exc, "retcode", None)
    if code:
        return "米游社返回码 " + str(code)
    if isinstance(exc, (aiohttp.ClientError, TimeoutError)):
        return "无法连接米游社，请稍后重试"
    return type(exc).__name__

# Other SDK "cookie" errors also include rate limits and unbound accounts.
# Only the two explicit not-logged-in codes invalidate a saved login.
def login_expired(exc):
    return isinstance(exc, genshin.errors.GenshinException) and exc.retcode in (-100, 10001)


async def required_action(client, exc, stage, progress):
    code = exc.retcode
    action = {"kind": "official", "code": code, "stage": stage}
    if code == 10041:
        action.update(kind="restricted", message="米游社限制了本次战绩访问。请到官方战绩查看账号提示，限制解除后再刷新战绩。")
    elif code == 10035:
        path, trace = client.cookie_manager.path, client.cookie_manager.trace_id
        try:
            challenge = await client.request_hoyolab(
                RISK_API + "createGeetest", params={"app_key": APP_KEY, "is_high": "true"},
                headers=risk_headers(path, trace),
            )
            config = challenge["v4"]
            if not config.get("captcha_id"):
                raise ValueError("empty captcha ID")
        except (genshin.errors.GenshinException, aiohttp.ClientError, TimeoutError, KeyError, TypeError, ValueError) as err:
            if login_expired(err):
                return {"loginExpired": True}
            action["message"] = "米游社要求本人验证，但暂时未能取得验证组件（" + upstream_error(err) + "）。可重试或打开官方战绩。"
        else:
            action.update(kind="captcha", captchaId=config["captcha_id"], riskType=config.get("risk_type", ""),
                          message="米游社要求本人完成安全验证。通过后将继续本次同步。")
            return {"action": action, "path": path, "trace": trace, "progress": progress}
    else:
        action["message"] = "米游社要求进一步确认账号状态，请在官方战绩按提示操作，再返回刷新战绩。"
    return {"action": action, "progress": progress}


async def verify(client, args):
    try:
        response = await client.request_hoyolab(
            RISK_API + "verifyGeetest", method="POST",
            data={"gt_version": "v4", "app_key": APP_KEY, "v4": args["proof"]},
            headers=risk_headers(args["path"], args["trace"]),
        )
    except (genshin.errors.GenshinException, aiohttp.ClientError, TimeoutError) as exc:
        if login_expired(exc):
            return {"loginExpired": True}
        return {"error": "米游社未确认本次验证（" + upstream_error(exc) + "）。请刷新战绩以重新获取验证。"}
    if not isinstance(response, dict) or not response.get("challenge"):
        return {"error": "米游社未返回验证通行凭据，请刷新战绩重新验证。"}
    return {"approved": response["challenge"]}

PROPS = {20103:"critical_rate",21103:"critical_damage",31203:"anomaly_proficiency",
         31402:"anomaly_mastery_bonus",30502:"energy_regen",12202:"impact",
         11101:"hp",12101:"attack",13101:"defense",23101:"penetration",
         11103:"hp",12103:"attack",13103:"defense",23203:"penetration",
         11102:"hp_bonus",12102:"attack_bonus",13102:"defense_bonus",23103:"penetration_radio",
         31503:"physical_damage_bonus",31603:"fire_damage_bonus",31703:"ice_damage_bonus",
         31803:"electric_damage_bonus",31903:"ether_damage_bonus",32303:"wind_damage_bonus"}
PANEL = {1:"hp",2:"attack",3:"defense",4:"impact",5:"critical_rate",6:"critical_damage",
         7:"anomaly_mastery",8:"anomaly_proficiency",9:"penetration_radio",11:"energy_regen",
         232:"penetration",315:"physical_damage_bonus",316:"fire_damage_bonus",317:"ice_damage_bonus",
         318:"electric_damage_bonus",319:"ether_damage_bonus",323:"wind_damage_bonus"}

def number(text):
    import unicodedata
    value=unicodedata.normalize("NFKC",str(text)).replace(",","").strip()
    try:
        return round(float(value.rstrip("%")) / (100 if value.endswith("%") else 1), 8)
    except ValueError:
        return None

class RecordProperty(ZZZProperty):
    add: int | str | None = None
    valid: bool | None = None


class RecordDisc(ZZZDisc):
    properties: list[RecordProperty]


class RecordAgent(ZZZFullAgent):
    discs: list[RecordDisc] = Aliased("equip")
    equip_plan_info: dict | None = None


async def read_agent(client, agent_id, uid):
    # The SDK's public typed method drops the plan and per-affix fields.
    data = await client._request_zzz_record("avatar/info", uid, payload={"id_list[]": agent_id, "need_wiki": "true"})
    return RecordAgent.model_validate(data["avatar_list"][0])


SUBSTAT_NAMES = {
    "生命值": "hp", "攻击力": "attack", "防御力": "defense",
    "生命值百分比": "hp_bonus", "攻击力百分比": "attack_bonus", "防御力百分比": "defense_bonus",
    "暴击率": "critical_rate", "暴击伤害": "critical_damage", "穿透值": "penetration",
    "异常精通": "anomaly_proficiency",
}


def effective_plan(agent):
    raw = agent.equip_plan_info
    if not raw:
        return None
    selected = raw.get("plan_effective_property_list")
    plan = {"properties": [], "substats": {}, "specialOnly": bool(raw.get("plan_only_special_property"))}
    if raw.get("valid_property_cnt") is not None:
        plan["reportedHits"] = int(raw["valid_property_cnt"])
    keys = set()
    complete = isinstance(selected, list)
    for prop in selected or []:
        name = prop.get("full_name", "")
        plan["properties"].append(name)
        prop_id = str(prop.get("id", ""))
        key = PROPS.get(int(prop_id)) if prop_id.isdecimal() else None
        key = key or SUBSTAT_NAMES.get(name.removesuffix("数值"))
        if key:
            keys.add(key)
        else:
            complete = False
    # Keep the observed flags on the agent. A physical disc may change hands.
    flags = plan["substats"]
    if complete:
        flags.update((key, False) for key in SUBSTAT_NAMES.values())
    for disc in agent.discs:
        for prop in disc.properties:
            key = PROPS.get(int(prop.type))
            if key and prop.valid is not None:
                flags[key] = prop.valid
    flags.update((key, True) for key in keys)
    return plan


def disc_record(d):
    result={"set":d.set_effect.name,"slot":d.position,"level":d.level,"main":{},"sub":{},
            "icon":d.icon,"rarity":d.rarity}
    for section,properties in (("main",d.main_properties),("sub",d.properties)):
        for p in properties:
            key=PROPS.get(int(p.type))
            value=number(p.value)
            if key and value is not None:
                result[section][key]=value
                if section == "sub" and p.add is not None and str(p.add).isdecimal():
                    result.setdefault("subUpgrades", {})[key] = {"count": int(p.add)}
            else:
                result.setdefault("unknown",[]).append(f"{section} {p.name} ({p.type}): {p.value}")
    if result["sub"] and len(result["sub"]) == len(d.properties):
        result["subOrder"] = {"roster": list(result["sub"])}
    return result

def member(a):
    name=a.full_name or a.name
    agent={"name":name,"shortName":a.name,"gameId":a.id,"rank":a.rank,"level":a.level,
           "portrait":a.square_icon,"banner":a.banner_icon,"faction":a.faction_name,"rarity":a.rarity,
           "element":a.element.name.lower(),"specialty":a.specialty.name.lower(),
           "panel":{p.name:p.final for p in a.properties},
           "panelStats":[{"name":p.name,"base":p.value,"add":p.add,"final":p.final} for p in a.properties],
           "skills":[{"kind":s.type.name.lower(),"level":s.level,
                      "items":[{"title":i.title,"text":i.text} for i in s.items]} for s in a.skills]}
    awakening = a.potential
    agent["potentialMax"] = awakening.max if awakening.has_potential else 0
    if awakening.has_potential:
        agent["potential"] = awakening.current
        agent["potentialStages"] = [
            {"level": stage.level, "name": stage.name, "skills": [
                {"kind": skill.type.name.lower(), "summary": skill.title, "items": [
                    {"title": item.name, "text": item.description} for item in skill.skill_details
                ]} for skill in stage.buffed_skills
            ]} for stage in sorted(awakening.items, key=lambda item: item.level)
        ]
    plan = effective_plan(a)
    if plan is not None:
        agent["effectivePlan"] = plan
    if a.w_engine:
        w = a.w_engine
        def engine_stats(properties):
            return [{"name": p.name, "value": p.value} for p in properties]
        agent.update(engine=w.name, engineRank=w.refinement, engineLevel=w.level, engineLevelKnown=w.level is not None, engineIcon=w.icon,
                     engineRarity=w.rarity, engineDetail={
                         "specialty": w.profession.name.lower(), "main": engine_stats(w.main_properties),
                         "advanced": engine_stats(w.properties), "title": w.effect_title,
                         "description": w.effect_description})
    base,final={},{}
    for p in a.properties:
        key="sharp_crit_damage" if p.name=="锐暴伤害" else PANEL.get(int(p.type))
        if key:
            white,shown=number(p.value),number(p.final)
            if white is not None: base[key]=white
            if shown is not None: final[key]=shown
    discs=[disc_record(d) for d in a.discs]
    sets={d.set_effect.name:{"two":d.set_effect.two_piece_description,
                             "four":d.set_effect.four_piece_description} for d in a.discs}
    return {"agent":agent,"discs":discs,"base":base,"final":final,"sets":sets}

def report(stage, completed=0, total=0, name=""):
    print(json.dumps({"stage":stage,"completed":completed,"total":total,"current":name},
                     ensure_ascii=False), file=sys.stderr, flush=True)

async def fetch(args):
    client = genshin.Client(args["cookies"], region=genshin.Region.CHINESE, game=genshin.Game.ZZZ,
                            lang="zh-cn", device_id=args.get("device"))
    client.cookie_manager = RecordCookies(args["cookies"])
    if "proof" in args:
        return await verify(client, args)
    if args.get("profile"):
        try:
            roles = [a for a in await client.get_game_accounts() if a.game == genshin.Game.ZZZ]
            # The community profile also contains unrelated badges and forum
            # enums. Read just the public identity fields of this account.
            params = {"uid": args["id"]} if args.get("id") else None
            response = await client.request_bbs("/user/wapi/getUserFullInfo", params=params)
            profile = response.get("user_info") or {}
            if not profile.get("uid") or not profile.get("nickname"):
                return {"error": "米游社账号资料缺少用户 ID 或昵称"}
            return {"id": str(profile["uid"]), "nickname": profile["nickname"], "roles": [
                {"uid": str(a.uid), "nickname": a.nickname, "server": a.server_name, "level": a.level} for a in roles]}
        except genshin.errors.GenshinException as exc:
            return {"loginExpired": True} if login_expired(exc) else {"error": "读取账号资料失败（" + upstream_error(exc) + "）"}
    progress = args.get("progress") or {"members": []}
    audit = {"detailReads": 0}
    stage = "读取绑定账号"
    try:
        if not progress.get("uid"):
            report("account")
            accounts = [a for a in await client.get_game_accounts() if a.game == genshin.Game.ZZZ]
            uid = args.get("uid", "")
            if not accounts:
                return {"error": "该米游社账号没有绑定国服绝区零角色。"}
            if not uid and len(accounts) != 1:
                return {"error": "请选择该账号的绝区零 UID：" + "、".join(str(a.uid) for a in accounts)}
            uid = uid or str(accounts[0].uid)
            if uid not in {str(a.uid) for a in accounts}:
                return {"error": "此 UID 不属于当前扫码登录账号"}
            progress["uid"] = uid
        uid = int(progress["uid"])
        if str(uid) == args.get("approvedUID"):
            client.cookie_manager.approved = args.get("approved", "")
        stage = "读取代理人列表"
        if "ids" not in progress:
            report("list")
            brief = await client.get_zzz_agents(uid=uid)
            audit["listRead"] = True
            if not brief:
                return {"error": "战绩未返回代理人，请核对战绩访问设置"}
            progress["ids"] = [a.id for a in brief]
            progress["names"] = {str(a.id): getattr(a,"name","") for a in brief}
        members = progress["members"]
        total = len(progress["ids"])
        for agent_id in progress["ids"][len(members):]:
            name = progress.get("names", {}).get(str(agent_id), "")
            report("details", len(members), total, name)
            stage = f"读取代理人详情（第 {len(members)+1}/{len(progress['ids'])} 位）"
            detail = await read_agent(client, agent_id, uid)
            if detail.id != agent_id:
                return {"error": stage + "失败，详情与角色 ID 不匹配"}
            members.append(member(detail))
            audit["detailReads"] += 1
            report("details", len(members), total, name)
    except genshin.errors.GeetestError as exc:
        reply = await required_action(client, exc, stage, progress)
        return {**reply, "audit": {**audit, "grantReads": client.cookie_manager.granted_reads}}
    except genshin.errors.GenshinException as exc:
        if login_expired(exc):
            return {"loginExpired": True}
        return {"retryError": stage + "失败（" + upstream_error(exc) + "）", "progress": progress,
                "audit": {**audit, "grantReads": client.cookie_manager.granted_reads}}
    except (aiohttp.ClientError, TimeoutError) as exc:
        return {"retryError": stage + "失败（" + upstream_error(exc) + "）", "progress": progress,
                "audit": {**audit, "grantReads": client.cookie_manager.granted_reads}}
    return {"uid": str(uid), "members": members, "audit": {**audit, "grantReads": client.cookie_manager.granted_reads}}

if __name__=="__main__":
    try:
        args=json.load(sys.stdin)
        args["profile"]=len(sys.argv)>1 and sys.argv[1]=="account_profile"
        result=asyncio.run(fetch(args))
    except Exception as exc:
        result={"error":"米游社同步失败："+type(exc).__name__}
    print(json.dumps(result,ensure_ascii=False))
