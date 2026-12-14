package lab

import (
	"context"
	"slices"
	"testing"

	"zzz_helper/modules/zzz/models"
)

func TestTeamPreviewAndSolverUseSameEquipment(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	main := Agent{Name: "挽昼", Specialty: "armorer", Element: "fire", Base: &models.AgentAttribute{Defense: 1000, CriticalRate: .5, SharpCritDamage: 1.5}}
	robin := Agent{Name: "知更鸟", Level: 60, Specialty: "defense", Engine: "星韵流彩", EngineRank: 1, EngineLevel: 60,
		EngineDetail: &EngineDetail{Specialty: "defense", Advanced: []EngineStat{{"生命值", "30%"}}},
		Skills:       []Skill{{Kind: "core_skill", Level: 7}, {Kind: "special_attack", Level: 12}},
		Recorded:     &RecordedBase{Base: Stats{"hp": 10000}, Final: Stats{"hp": 19200}}}
	for slot := 1; slot <= 4; slot++ {
		d := makeDisc(slot, robin.Name)
		d.Set = "雪兔梦游仙境"
		robin.Recorded.Discs = append(robin.Recorded.Discs, d)
	}
	for _, a := range []Agent{main, robin, {Name: "队友乙", Specialty: "support"}} {
		if _, err := s.Store.SaveAgent(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	save := func(d Disc) Disc {
		t.Helper()
		v, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for i := 1; i <= 6; i++ {
		save(makeDisc(i, main.Name))
	}
	var worn Disc
	for _, d := range robin.Recorded.Discs {
		worn = save(d)
	}
	free := makeDisc(4, "")
	free.Set = "星之碑"
	free.Main = Stats{"defense_bonus": .30}
	free = save(free)
	solo, err := s.Analyze(ctx, AnalysisInput{Agent: main.Name}, false)
	if err != nil {
		t.Fatal(err)
	}
	input := AnalysisInput{Agent: main.Name, Team: []Support{{Name: robin.Name, Mode: "imported"}}}
	check := func(in AnalysisInput, def, damage float64) Result {
		t.Helper()
		p, err := s.PreviewTeam(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		r, err := s.Analyze(ctx, in, true)
		if err != nil {
			t.Fatal(err)
		}
		closeTo(t, r.Baseline.Combat.Defense-r.Baseline.Panel.Defense, def)
		closeTo(t, r.Baseline.Combat.CommonDamageBonus-solo.Baseline.Combat.CommonDamageBonus, damage)
		if len(r.TeamLoadouts) != len(p.Members) || len(p.Effects) != len(r.TeamEffects) || r.TeamLoadouts[0].Set != p.Members[0].Set {
			t.Fatal("preview and recorded report disagree")
		}
		return r
	}
	before := check(input, 300, .55)
	input.Team[0].Set = "雪兔梦游仙境"
	input.Team[0].DiscOverrides = []SupportSlot{{4, free.ID}}
	after := check(input, 0, .37)
	if after.TeamLoadouts[0].Set != "" || after.TeamLoadouts[0].Discs[3].ID != free.ID || before.TeamLoadouts[0].Discs[3].ID != worn.ID {
		t.Fatal("four-piece set or snapshot did not follow disc swap")
	}
	if slices.ContainsFunc(after.Pool.Discs, func(d PoolDisc) bool { return d.ID == free.ID && d.Decision != "team" }) || !slices.ContainsFunc(after.Pool.Discs, func(d PoolDisc) bool { return d.ID == worn.ID && (d.Decision == "candidate" || d.Decision == "pruned") }) {
		t.Fatal("candidate pool did not respect simulated release")
	}
	input.Team[0].Mode = "max"
	swapped := check(input, 0, .37)
	hp := swapped.TeamLoadouts[0].PanelInputs[0]
	if hp.Stat != "hp" || hp.Units != 0 || hp.MaxUnits != 10 || hp.Value >= 17000 {
		t.Fatalf("满练度换盘后的生命档数错误: %+v", hp)
	}
	input.Team[0].OutGameBuff = &models.AgentAttribute{HP: 26000 - hp.Value}
	atCap := check(input, 1000, .37)
	closeTo(t, atCap.TeamLoadouts[0].PanelInputs[0].Value, 26000)
	input.Team[0].CombatWindows = map[string]bool{"重音节拍": false}
	check(input, 800, .37)
	input.Team[0].CombatWindows = nil
	input.Team[0].OutGameBuff = nil
	input.Team[0].Mode = "imported"
	input.Team[0].DiscOverrides = nil
	input.Team[0].EngineOverride = &SupportEngine{}
	without := check(input, 0, .38)
	if without.TeamLoadouts[0].Engine.Name != "" {
		t.Fatal("unequipped engine returned")
	}
	input.Team = []Support{
		{Name: robin.Name, Mode: "imported", EngineOverride: &SupportEngine{Name: "半糖雪兔", Rank: 1, Level: 60}},
		{Name: "队友乙", Mode: "imported", EngineOverride: &SupportEngine{Name: "半糖雪兔", Rank: 1, Level: 60}},
	}
	// The support-specialty teammate cannot activate the defensive W-engine.
	sugar := check(input, 300, .38)
	closeTo(t, sugar.Baseline.Combat.AttackBonus, .1)
	closeTo(t, sugar.Baseline.Combat.CriticalDamage, sugar.Baseline.Panel.CriticalDamage)
	if _, err := s.Store.SaveAgent(ctx, Agent{Name: "队友乙", Specialty: "defense"}); err != nil {
		t.Fatal(err)
	}
	input.Team[1].TriggerEngine = true
	sugar = check(input, 300, .38)
	closeTo(t, sugar.Baseline.Combat.AttackBonus, .1)
	closeTo(t, sugar.Baseline.Combat.CriticalDamage-sugar.Baseline.Panel.CriticalDamage, .3)
	if len(sugar.TeamLoadouts[1].Effects) != 1 || sugar.TeamLoadouts[1].Effects[0].Buff.CriticalDamage != .3 {
		t.Fatal("optional trigger or unique team effect double-counted")
	}
	// Main cannot borrow the simulated teammate's disc even when other loans are enabled.
	input.IncludeOccupied, input.Candidate = true, worn.ID
	if _, err := s.Analyze(ctx, input, false); err == nil {
		t.Fatal("duplicate disc accepted")
	}
	// A disc may go to either teammate, but never both, regardless of input order.
	input.Team = []Support{{Name: robin.Name, Mode: "max", DiscOverrides: []SupportSlot{{4, free.ID}}}, {Name: "队友乙", Mode: "imported", DiscOverrides: []SupportSlot{{4, free.ID}}}}
	if _, err := s.PreviewTeam(ctx, input); err == nil {
		t.Fatal("two teammates equipped one disc")
	}
	input.Team[0].DiscOverrides = nil
	input.Team[1].DiscOverrides = []SupportSlot{{4, worn.ID}}
	input.IncludeOccupied = false
	for range 2 {
		if _, err := s.PreviewTeam(ctx, input); err == nil {
			t.Fatal("unauthorized simulated loan")
		}
		slices.Reverse(input.Team)
	}
	input.IncludeOccupied = true
	loan, err := s.PreviewTeam(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if loan.Members[0].Discs[3] != nil || loan.Members[0].Set != "" || loan.Members[1].Discs[3].ID != worn.ID {
		t.Fatal("loan kept a phantom set")
	}
	old, err := s.Store.Report(ctx, before.ReportID)
	if err != nil {
		t.Fatal(err)
	}
	if old.Result.TeamLoadouts[0].Engine.Name != "星韵流彩" || old.Result.TeamLoadouts[0].Discs[3].ID != worn.ID {
		t.Fatal("old report changed")
	}
	actual, err := s.Store.Agent(ctx, robin.Name)
	if err != nil || actual.Engine != "星韵流彩" {
		t.Fatal("simulation edited actual equipment", err)
	}
}

func TestSupportEngineFollowsAftershockWindow(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	const key = "索魂影眸/追击减防"
	main := Agent{Name: "挽昼", Specialty: "armorer", Element: "fire", Base: &models.AgentAttribute{Defense: 1000, CriticalRate: .5, SharpCritDamage: 1.5}}
	ally := Agent{Name: "「扳机」", Element: "electric", Specialty: "stun", Level: 60, Rank: 1,
		Engine: "索魂影眸", EngineRank: 1, EngineLevel: 60, Skills: []Skill{{Kind: "core_skill", Level: 7}}}
	for _, a := range []Agent{main, ally} {
		if _, err := s.Store.SaveAgent(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	for slot := 1; slot <= 6; slot++ {
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: makeDisc(slot, main.Name)}); err != nil {
			t.Fatal(err)
		}
	}
	in := AnalysisInput{Agent: main.Name, Team: []Support{{Name: ally.Name, Mode: "imported"}}}
	check := func(source string, coverage, reduction float64) {
		t.Helper()
		p, err := s.PreviewTeam(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		conditions := p.Members[0].EngineConditions
		if len(conditions) != 1 || conditions[0].Name != key || conditions[0].Source != source || conditions[0].Value != coverage {
			t.Fatalf("unexpected teammate engine conditions: %+v", conditions)
		}
		var buff models.AgentAttribute
		for _, effect := range p.Effects {
			if effect.Name == ally.Engine {
				buff.Add(effect.Buff)
			}
		}
		closeTo(t, buff.DefenseReduction, reduction)
		closeTo(t, buff.ImpactBonus, 0)
	}
	check("preset", 1, .25)
	active, err := s.Analyze(ctx, in, true)
	if err != nil {
		t.Fatal(err)
	}
	in.Team[0].EngineConditions = map[string]float64{key: 0}
	check("input", 0, 0)
	off, err := s.Analyze(ctx, in, true)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, active.Baseline.Combat.DefenseReduction-off.Baseline.Combat.DefenseReduction, .25)
	closeTo(t, active.Alternative.Combat.DefenseReduction-off.Alternative.Combat.DefenseReduction, .25)
	if active.Alternative.Score <= off.Alternative.Score || active.TeamLoadouts[0].EngineConditions[0].Value != 1 {
		t.Fatal("search did not apply the previewed defense reduction")
	}
	in.Team[0].EngineConditions = nil
	in.Team[0].CombatWindows = map[string]bool{"破隙幽瞳": false}
	check("preset", 0, 0)
	in.Team[0].CombatWindows = nil
	in.Team[0].Mode = "max"
	in.Team[0].EngineOverride = &SupportEngine{Name: ally.Engine, Rank: 5, Level: 60}
	check("preset", 1, .4)
	in.Scenario = "换目标"
	coverage := .5
	if _, err := s.SaveEquipmentTrigger(ctx, EquipmentTriggerSetting{
		EquipmentTriggerKey: EquipmentTriggerKey{Agent: ally.Name, Engine: key, Scenario: in.Scenario},
		TriggerEstimate:     models.TriggerEstimate{Value: &coverage, Reason: "一半伤害落在原目标上"},
		Source:              "user",
	}); err != nil {
		t.Fatal(err)
	}
	check("user", .5, .2)
	in.Team[0].EngineConditions = map[string]float64{key: .25}
	check("input", .25, .1)
	in.Team[0].EngineConditions = nil
	in.Team[0].EngineOverride = &SupportEngine{}
	p, err := s.PreviewTeam(ctx, in)
	if err != nil || len(p.Members[0].EngineConditions) != 0 || slices.ContainsFunc(p.Effects, func(e TeamEffect) bool { return e.Name == ally.Engine }) {
		t.Fatal("unequipping the W-engine left an active effect", err)
	}
}

func TestTeammateMindscapeFollowsOrOverridesRecordedTraining(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	main := Agent{Name: "挽昼", Specialty: "armorer", Element: "fire", Base: &models.AgentAttribute{Defense: 1000, CriticalRate: .5, SharpCritDamage: 1.5}}
	robin := Agent{Name: "知更鸟", Level: 60, Rank: 2, Skills: []Skill{{Kind: "core_skill", Level: 7}, {Kind: "special_attack", Level: 8}},
		Recorded: &RecordedBase{Base: Stats{"hp": 10000}, Final: Stats{"hp": 24000}}}
	for _, a := range []Agent{main, robin} {
		if _, err := s.Store.SaveAgent(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	for slot := 1; slot <= 6; slot++ {
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: makeDisc(slot, main.Name)}); err != nil {
			t.Fatal(err)
		}
	}
	zero, three, six := 0, 3, 6
	// Earlier reports stored the resolved rank in Rank, including in follow mode.
	in := AnalysisInput{Agent: main.Name, Team: []Support{{Name: robin.Name, Rank: 5, Mode: "imported"}}}
	in.Team[0].RankOverride = &zero
	base, err := s.Analyze(ctx, in, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mode          string
		override      *int
		rank, special int
	}{{"imported", nil, 2, 8}, {"imported", &zero, 0, 8}, {"imported", &three, 3, 10},
		{"max", &zero, 0, 12}, {"max", &six, 6, 16}, {"max", nil, 2, 12}} {
		in.Team[0].Mode, in.Team[0].RankOverride = tc.mode, tc.override
		p, err := s.PreviewTeam(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		m := p.Members[0]
		if m.Rank != tc.rank || activeSkillLevels(p.party[1])["special_attack"] != tc.special {
			t.Fatalf("%s: rank %d, skills %v", tc.mode, m.Rank, p.party[1].Skills)
		}
		var buffs models.AgentAttribute
		for _, effect := range m.Effects {
			buffs.Add(effect.Buff)
		}
		if (buffs.DefenseReduction == .20) != (tc.rank >= 1) || (buffs.DamageResistance == -.15) != (tc.rank >= 2) || (buffs.FireSharpBonus == .15) != (tc.rank >= 6) {
			t.Fatalf("影画 %d 的队伍效果错误：%+v", tc.rank, buffs)
		}
		if len(m.PanelInputs) != 1 || m.PanelInputs[0].Value != 24000 {
			t.Fatalf("调整战斗影画改变了队友的初始生命：%v", m.PanelInputs)
		}
		r, err := s.Analyze(ctx, in, true)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := s.Store.Report(ctx, r.ReportID)
		if err != nil {
			t.Fatal(err)
		}
		snapshot := saved.Result
		if r.Evaluated != 1 || snapshot.TeamLoadouts[0].Rank != tc.rank || snapshot.Input.Team[0].Rank != tc.rank {
			t.Fatal("搜索报告的队友影画与预览不一致")
		}
		override := snapshot.Input.Team[0].RankOverride
		if (override == nil) != (tc.override == nil) || override != nil && *override != tc.rank {
			t.Fatal("计算记录丢失了跟随或指定影画的选择")
		}
		closeTo(t, r.Alternative.Combat.DefenseReduction-base.Alternative.Combat.DefenseReduction, buffs.DefenseReduction)
	}
	for _, invalid := range []int{-1, 7} {
		in.Team[0].RankOverride = &invalid
		if _, err := s.PreviewTeam(ctx, in); err == nil {
			t.Fatalf("接受了无效影画 %d", invalid)
		}
	}
	stored, err := s.Store.Agent(ctx, robin.Name)
	if err != nil || stored.Rank != 2 || activeSkillLevels(stored)["special_attack"] != 8 {
		t.Fatal("模拟修改了导入战绩", err)
	}
}

func TestTeammateRankCrossingAnInitialStatBonusRebuildsThePanel(t *testing.T) {
	s := testLab(t)
	for _, ranks := range [][2]int{{3, 4}, {4, 3}, {4, 6}} {
		a := Agent{Name: "南宫羽", Level: 60, Rank: ranks[0], Recorded: &RecordedBase{}}
		simulated, err := s.Catalog.trainedAgent(a, TrainingOverride{Rank: &ranks[1]})
		if err != nil {
			t.Fatal(err)
		}
		// This agent's fourth mindscape grants 40 initial anomaly proficiency.
		crossesFourth := (a.Rank >= 4) != (simulated.Rank >= 4)
		if (simulated.Recorded == nil) != crossesFourth {
			t.Fatalf("影画从 %d 切换到 %d 时，局外面板处理错误", a.Rank, simulated.Rank)
		}
	}
}

func TestExternalStatsRespectPanelPhase(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	saveAgent(t, s, "主角")
	in := AnalysisInput{Agent: "主角", OutGameBuff: models.AgentAttribute{Attack: 100, AttackBonus: .10, CriticalDamage: .20},
		Buff: models.AgentAttribute{Attack: 50, AttackBonus: .10, CriticalRate: .10}}
	r, err := s.Analyze(ctx, in, false)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, r.DiscFree.Panel.Attack, 1000)
	closeTo(t, r.Baseline.Panel.Attack, 1200)
	closeTo(t, r.Baseline.Combat.Attack, 1370)
	closeTo(t, r.Baseline.Panel.CriticalRate, .99)
	closeTo(t, r.Baseline.Combat.CriticalRate, 1)
	closeTo(t, r.Baseline.Combat.CriticalDamage, 1.2)
}
