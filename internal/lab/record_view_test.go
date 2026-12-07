package lab

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"zzz_helper/modules/zzz/models"
)

func TestDiscFreeRoundTripAndReplacement(t *testing.T) {
	ctx := context.Background()
	s := testLab(t)
	rev := seedTestLogin(t, s)
	m := Member{
		Agent: Agent{Name: "面板测试", GameID: 1},
		Base:  Stats{"attack": 1000},
		Final: Stats{"attack": 1839, "impact": 90, "energy_regen": 1.2, "critical_rate": .05, "critical_damage": .5},
		Discs: []Disc{{Set: "战绩套装", Slot: 2, Main: Stats{"attack": 316}}, {Set: "战绩套装", Slot: 4, Main: Stats{"attack_bonus": .3}}},
		Sets:  map[string]SetDescription{"战绩套装": {Two: "攻击力+10%。"}},
	}
	naked := Member{Agent: Agent{Name: "零盘角色", GameID: 2}, Final: Stats{"attack": 128, "hp": 617, "defense": 49, "impact": 93, "energy_regen": 1.2}}
	armorer := Member{Agent: Agent{Name: "防御角色", GameID: 3, Specialty: "armorer", Skills: []Skill{{Items: []SkillItem{{Text: "每拥有1%的初始暴击伤害，初始暴击率提升0.35%；"}}}}},
		Final: Stats{"defense": 800, "critical_rate": .8, "critical_damage": 1.2}, Discs: []Disc{{Set: "单件", Slot: 4, Main: Stats{"critical_damage": .48}}}}
	if _, err := s.importRoster(ctx, Roster{"123", []Member{m, naked, armorer}}, rev); err != nil {
		t.Fatal(err)
	}
	b, err := s.DiscFree(ctx, m.Agent.Name)
	if err != nil || b.Source != "record" || b.Removed != 2 || len(b.Warnings) != 0 {
		t.Fatal(b, err)
	}
	closeTo(t, b.Panel.Attack, 1123)
	got, err := s.DiscFree(ctx, naked.Agent.Name)
	if err != nil || got.Source != "record" || got.Removed != 0 {
		t.Fatal(got, err)
	}
	closeTo(t, got.Panel.Attack, 128)
	got, err = s.DiscFree(ctx, armorer.Agent.Name)
	if err != nil || got.Source != "record" {
		t.Fatal(got, err)
	}
	closeTo(t, got.Panel.CriticalRate, .8-.48*.35)
	d, err := s.Store.SaveDisc(ctx, DiscInput{Disc: Disc{Set: "新套装", Slot: 4, Main: Stats{"critical_rate": .24}}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Analyze(ctx, AnalysisInput{Agent: m.Agent.Name, Candidate: d.ID}, false)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, r.Baseline.Panel.Attack, 1839)
	closeTo(t, r.DiscFree.Panel.Attack, 1123)
	closeTo(t, r.Alternative.Panel.Attack, 1439)
	for _, slot := range []int{1, 3, 5, 6} {
		disc := makeDisc(slot, "")
		disc.Set = "旁套"
		if slot == 6 {
			disc.Main = Stats{"impact": .18}
		}
		if _, err = s.Store.SaveDisc(ctx, DiscInput{Disc: disc}); err != nil {
			t.Fatal(err)
		}
	}
	opt, err := s.Analyze(ctx, AnalysisInput{Agent: m.Agent.Name}, true)
	if err != nil || opt.Evaluated != 2 {
		t.Fatal(opt.Evaluated, err)
	}
	closeTo(t, opt.DiscFree.Panel.Attack, 1123)
	closeTo(t, opt.Alternative.Panel.Impact, 106.2)
	if _, err = s.Store.Equip(ctx, EquipInput{ID: d.ID, Owner: m.Agent.Name}); err != nil {
		t.Fatal(err)
	}
	again, err := s.DiscFree(ctx, m.Agent.Name)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, again.Panel.Attack, b.Panel.Attack)
}

func TestSkillTextAndChunkedProgress(t *testing.T) {
	old := []Skill{{Details: []string{"普通攻击：热身 点按 <IconMap:Icon_Normal> 发动：\\n<color=#FF5521>火属性伤害</color>{LAYOUT_CONSOLECONTROLLER#操作杆}{LAYOUT_FALLBACK#摇杆}<span style=\"color: #fff\">[状态]</span></Term>"}}}
	formatSkills(old, true)
	if len(old[0].Items) != 1 || old[0].Items[0].Title != "普通攻击：热身" || old[0].Items[0].Text != "点按 〔普攻〕 发动：\n火属性伤害摇杆[状态]" || strings.Contains(old[0].Details[0], "IconMap") {
		t.Fatal(old)
	}
	var events []RosterProgress
	w := progressWriter{publish: func(p RosterProgress) { events = append(events, p) }}
	for _, part := range []string{"noise\n{\"stage\":\"details\",\"completed\":", "1,\"total\":2,\"current\":\"代理人\"}\n{\"stage\":\"details\",\"completed\":2,\"total\":2}\n"} {
		_, _ = w.Write([]byte(part))
	}
	if len(events) != 2 || events[0].Current != "代理人" || events[1].Completed != 2 {
		t.Fatal(events)
	}
}

func TestPotentialDetailFollowsBattleRecord(t *testing.T) {
	ctx := context.Background()
	s := testLab(t)
	rev := seedTestLogin(t, s)
	level, max := 4, 6
	member := Member{Agent: Agent{Name: "测试潜能", GameID: 1211, Potential: &level, PotentialMax: &max,
		PotentialStages: []PotentialStage{{Level: 4, Name: "第四阶", Skills: []PotentialSkill{
			{Kind: "core_skill", Summary: "<b>核心强化</b>", Items: []SkillItem{{Title: "效果", Text: `首行\n<color=#FFFFFF>次行</color>`}}},
		}}}}}
	if _, err := s.importRoster(ctx, Roster{"123", []Member{member}}, rev); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.SaveAgent(ctx, Agent{Name: member.Agent.Name, Rank: 1}); err != nil {
		t.Fatal(err)
	}
	detail, err := s.Store.Agent(ctx, member.Agent.Name)
	if err != nil || detail.Potential == nil || *detail.Potential != 4 || detail.PotentialMax == nil || *detail.PotentialMax != 6 || len(detail.PotentialStages) != 1 {
		t.Fatalf("incomplete detail after editing: %v", err)
	}
	skill := detail.PotentialStages[0].Skills[0]
	if skill.Summary != "核心强化" || skill.Items[0].Text != "首行\n次行" {
		t.Fatal(skill)
	}
	w, err := s.Workspace(ctx)
	if err != nil || len(w.Agents) != 1 || w.Agents[0].PotentialMax == nil || *w.Agents[0].PotentialMax != max || len(w.Agents[0].PotentialStages) != 0 {
		t.Fatalf("unexpected compact roster: %v", err)
	}
	locked := 0
	member.Agent.Potential = &locked
	if _, err := s.importRoster(ctx, Roster{"123", []Member{member}}, rev); err != nil {
		t.Fatal(err)
	}
	detail, err = s.Store.Agent(ctx, member.Agent.Name)
	if err != nil || detail.Potential == nil || *detail.Potential != 0 || len(detail.PotentialStages) != 1 {
		t.Fatalf("locked record lost its stage preview: %v", err)
	}
}

func TestRegisteredArtworkCacheAndOfficialRules(t *testing.T) {
	ctx := context.Background()
	s := testLab(t)
	art := "https://act-webstatic.mihoyo.com/game_record/sample.png"
	invalid := "http://127.0.0.1/private"
	err := s.Store.transaction(ctx, func(tx *sql.Tx) error {
		if err := registerArt(ctx, tx, &art); err != nil {
			return err
		}
		if err := registerArt(ctx, tx, &invalid); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE lab_art SET data=? WHERE id=?", []byte("cached"), strings.TrimPrefix(art, "/api/art/"))
		return err
	})
	if err != nil || invalid != "" || !strings.HasPrefix(art, "/api/art/") {
		t.Fatal(art, invalid, err)
	}
	buf, err := s.Store.Art(ctx, strings.TrimPrefix(art, "/api/art/"))
	if err != nil || string(buf) != "cached" {
		t.Fatal(err)
	}
	for text, want := range map[string]models.AgentAttribute{"攻击力+10%。": {AttackBonus: .1}, "能量自动回复+20%。": {EnergyRegenBonus: .2}, "以太伤害+10%。": {EtherDamageBonus: .1}, "异常精通+30点。": {AnomalyProficiency: 30}} {
		got, ok := twoPieceStat(text)
		if !ok || got != want {
			t.Fatal(text, got)
		}
	}
	if _, ok := twoPieceStat("施加的护盾值提升15%。"); ok {
		t.Fatal("combat effect used as permanent stat")
	}
}
