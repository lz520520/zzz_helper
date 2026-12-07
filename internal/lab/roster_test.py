"""Exercise the installed SDK's data model and the account reader without a live account."""
import asyncio
import unittest
from types import SimpleNamespace
from unittest.mock import AsyncMock, patch

import genshin
from yarl import URL
from genshin.models.zzz.character import ZZZDisc, ZZZProperty, DiscSetEffect, WEngine
import roster


class RosterTest(unittest.TestCase):
    def setUp(self):
        self.enterContext(patch.object(roster, "report"))

    def test_grant_only_reaches_same_game_record(self):
        manager = roster.RecordCookies({})
        manager.approved = "synthetic"
        for url, expected in [
            ("https://api-takumi-record.mihoyo.com/event/game_record_zzz/api/zzz/avatar/info", True),
            ("https://api-takumi-record.mihoyo.com/event/game_record_zzz/api/zzz/avatar/basic", True),
            ("https://api-takumi-record.mihoyo.com/game_record/app/card/wapi", False),
            ("https://api-takumi.mihoyo.com/event/toolcomsrv/risk/verifyGeetest", False),
            ("https://example.org/event/game_record_zzz/api/zzz/avatar/info", False),
        ]:
            params = SimpleNamespace(url=URL(url), headers={})
            asyncio.run(manager.authorize_record(None, None, params))
            self.assertEqual("x-rpc-challenge" in params.headers, expected)
        self.assertEqual(manager.granted_reads, 2)
    def test_only_explicit_login_expiry_invalidates_cache(self):
        client = AsyncMock()
        with patch.object(genshin, "Client", return_value=client):
            for code, expired in [(-100, True), (10001, True), (10103, False), (10101, False)]:
                with self.subTest(code=code):
                    client.get_game_accounts.side_effect = genshin.errors.GenshinException({"retcode": code})
                    result = asyncio.run(roster.fetch({"cookies": {}}))
                    self.assertEqual(result.get("loginExpired", False), expired)

    def test_human_check_resumes_the_blocked_member(self):
        client = AsyncMock()
        client.custom_headers = {}
        client.get_game_accounts.return_value = [SimpleNamespace(game=genshin.Game.ZZZ, uid=123)]
        client.get_zzz_agents.return_value = [SimpleNamespace(id=1), SimpleNamespace(id=2)]
        client.request_hoyolab.return_value = {"v4": {"captcha_id": "widget", "risk_type": "slide"}}

        async def detail(client, agent_id, uid):
            if agent_id == 2 and not client.cookie_manager.approved:
                client.cookie_manager.path = "https://api-takumi-record.mihoyo.com/event/game_record_zzz/api/zzz/avatar/info"
                client.cookie_manager.trace_id = "upstream-trace"
                raise genshin.errors.GeetestError({"retcode": 10035})
            return SimpleNamespace(id=agent_id)

        with patch.object(genshin, "Client", return_value=client), patch.object(roster, "member", side_effect=lambda a: a.id), \
                patch.object(roster, "read_agent", side_effect=detail) as reader:
            paused = asyncio.run(roster.fetch({"cookies": {}, "device": "paired-device"}))
            self.assertEqual(paused["action"]["kind"], "captcha")
            self.assertIn("2/2", paused["action"]["stage"])
            self.assertFalse("members" in paused, "partial response exposed at verification")
            self.assertEqual(paused["progress"]["members"], [1])
            request = client.request_hoyolab.await_args
            self.assertTrue(request.args[0].endswith("createGeetest"))
            self.assertEqual(request.kwargs["headers"]["x-rpc-challenge_path"], paused["path"])
            self.assertTrue(request.kwargs["headers"].get("x-rpc-challenge_trace") == "upstream-trace", "verification context")
            client.request_hoyolab.return_value = {"challenge": "approved-by-provider"}
            proof = {"lot_number": "signed-lot", "captcha_output": "signed-output", "pass_token": "signed-pass", "gen_time": "1"}
            receipt = asyncio.run(roster.fetch({"cookies": {}, "proof": proof, "path": paused["path"], "trace": paused["trace"]}))
            self.assertTrue(client.request_hoyolab.await_args.kwargs["data"] == {"gt_version": "v4", "app_key": "game_record_zzz", "v4": proof}, "proof submission")
            done = asyncio.run(roster.fetch({"cookies": {}, **receipt, "approvedUID":"123", "progress": paused["progress"]}))
            self.assertEqual(done["members"], [1, 2])
            self.assertEqual([v.args[1] for v in reader.await_args_list], [1, 2, 2])
            client.get_game_accounts.assert_awaited_once()
            client.get_zzz_agents.assert_awaited_once()

    def test_access_limit_and_rejected_proof(self):
        client = AsyncMock()
        client.get_game_accounts.side_effect = genshin.errors.GeetestError({"retcode": 10041})
        with patch.object(genshin, "Client", return_value=client):
            result = asyncio.run(roster.fetch({"cookies": {}}))
            self.assertEqual((result["action"]["kind"], result["action"]["stage"], result["action"]["code"]),
                             ("restricted", "读取绑定账号", 10041))
            client.request_hoyolab.assert_not_awaited()
            client.request_hoyolab.side_effect = genshin.errors.GenshinException({"retcode": -1})
            result = asyncio.run(roster.fetch({"cookies": {}, "proof": {}, "trace": "", "path": ""}))
            self.assertIn("-1", result["error"])
            self.assertFalse("approved" in result, "verification rejection")

    def test_all_owned_agents_and_instances(self):
        main = ZZZProperty(property_name="攻击力", property_id=12103, base="316")
        sub = ZZZProperty(property_name="暴击率", property_id=20103, base="4.8%")
        defense = ZZZProperty(property_name="防御力", property_id=13103, base="15")
        effect = DiscSetEffect(suit_id=1, name="极地重金属", own=2, desc1="冰伤", desc2="普攻")
        engine = WEngine(id=901, level=45, name="测试音擎", icon="weapon", star=2, rarity="S", profession=5,
                         main_properties=[main], properties=[sub], talent_title="测试技能", talent_content="护盾生效时提升伤害")
        disc = ZZZDisc(id=44, level=15, name="极地重金属[2]", icon="", rarity="S",
                       main_properties=[main], properties=[sub, defense], equip_suit=effect, equipment_type=2)
        def raw_detail(endpoint, uid, *, payload):
            self.assertEqual((endpoint, uid, payload["need_wiki"]), ("avatar/info", 123, "true"))
            i = payload["id_list[]"]
            gear = disc.model_dump(by_alias=True)
            gear["properties"][0].update(add=1, valid=True)
            agent = dict(id=i, full_name_mi18n="代理人"+str(i), name_mi18n="", rank=0, level=60,
                         role_square_url="square", role_vertical_painting_url="banner", camp_name_mi18n="阵营",
                         group_icon_path="", hollow_icon_path="", rarity="S", element_type=202, avatar_profession=1,
                         properties=[], skills=[], ranks=[], equip=[gear], skill_awaken=dict(has_awaken_system=False,
                         awaken_level=0, awaken_max_level=0, level_show_name="", skill_awaken_items=[]))
            if i == 1:
                agent.update(weapon=engine.model_dump(by_alias=True), equip_plan_info=dict(valid_property_cnt=2,
                    plan_effective_property_list=[dict(id=20103, full_name="暴击率"), dict(id=12102, full_name="攻击力百分比")]))
            else:
                agent["skill_awaken"].update(has_awaken_system=True, awaken_level=4, awaken_max_level=6,
                    skill_awaken_items=[
                        dict(awaken_level=5, level_show_name="第五阶", awaken_skill_items=[]),
                        dict(awaken_level=4, level_show_name="第四阶", awaken_skill_items=[
                            dict(skill_type=0, awaken_simple_info="普攻获得强化",
                                 skill_items=[dict(title="强化普攻", text="连续攻击敌人。")])])])
            return {"avatar_list": [agent]}
        client = AsyncMock()
        client.get_game_accounts.return_value=[SimpleNamespace(game=genshin.Game.ZZZ, uid=123)]
        client.get_zzz_agents.return_value=[SimpleNamespace(id=1),SimpleNamespace(id=2)]
        client._request_zzz_record.side_effect=raw_detail
        with patch.object(genshin,"Client",return_value=client):
            result=asyncio.run(roster.fetch({"cookies":{}}))
        self.assertEqual(result["uid"],"123")
        self.assertEqual([m["agent"]["gameId"] for m in result["members"]],[1,2])
        self.assertNotIn("potential", result["members"][0]["agent"])
        self.assertEqual(result["members"][0]["agent"]["potentialMax"], 0)
        self.assertEqual(result["members"][1]["agent"]["potential"], 4)
        self.assertEqual(result["members"][1]["agent"]["potentialMax"], 6)
        self.assertEqual(result["members"][1]["agent"]["potentialStages"], [
            {"level": 4, "name": "第四阶", "skills": [{"kind": "basic_attack", "summary": "普攻获得强化",
                "items": [{"title": "强化普攻", "text": "连续攻击敌人。"}]}]},
            {"level": 5, "name": "第五阶", "skills": []}])
        self.assertEqual(result["members"][0]["agent"]["engineDetail"],{
            "specialty":"defense","main":[{"name":"攻击力","value":"316"}],
            "advanced":[{"name":"暴击率","value":"4.8%"}],"title":"测试技能","description":"护盾生效时提升伤害"})
        self.assertNotIn("engineDetail", result["members"][1]["agent"])
        plan = result["members"][0]["agent"]["effectivePlan"]
        self.assertEqual(plan["reportedHits"], 2)
        self.assertTrue(plan["substats"]["attack_bonus"])
        self.assertFalse(plan["substats"]["attack"])
        self.assertNotIn("effectivePlan", result["members"][1]["agent"])
        for m in result["members"]:
            self.assertEqual(m["discs"],[{"set":"极地重金属","slot":2,"level":15,
                                          "icon":"","rarity":"S",
                                          "main":{"attack":316},"sub":{"critical_rate":.048,"defense":15},
                                          "subOrder":{"roster":["critical_rate","defense"]},
                                          "subUpgrades":{"critical_rate":{"count":1}}}])
        self.assertEqual(client._request_zzz_record.await_count,2)

if __name__=="__main__":
    unittest.main()
