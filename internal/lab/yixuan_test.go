package lab

import (
	"context"
	"slices"
	"testing"

	"zzz_helper/modules/zzz/models"
)

func yixuanParty(t *testing.T) (*Service, AnalysisInput) {
	t.Helper()
	s, ctx := testLab(t), context.Background()
	const lucia, fufu = "卢西娅·艾洛温", "橘福福"
	potential := 6
	skills := append(rotationTestSkills(10, 9, 11), Skill{Kind: "core_skill", Level: 7})
	for _, a := range []Agent{
		{Name: "仪玄", Specialty: "rupture", Element: "ether", Engine: "青溟笼舍", EngineRank: 1, Rank: 2, Base: &models.AgentAttribute{HP: 9000, Attack: 900, CriticalRate: .05, CriticalDamage: .5}},
		{Name: lucia, Specialty: "support", Element: "ether", Engine: "铸梦炉歌", EngineRank: 1, Rank: 1, Base: &models.AgentAttribute{HP: 20000, Attack: 700}},
		{Name: fufu, Specialty: "stun", Element: "fire", Engine: "燃狱齿轮", EngineRank: 2, Rank: 1, Potential: &potential, Base: &models.AgentAttribute{Attack: 3000, CriticalRate: .25}},
	} {
		a.Level, a.EngineLevel, a.Skills = 60, 60, skills
		if _, err := s.Store.SaveAgent(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	for slot := 1; slot <= 6; slot++ {
		disc := makeDisc(slot, "仪玄")
		disc.Set = "云岿如我"
		if slot > 4 {
			disc.Set = "折枝剑歌"
		}
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: disc}); err != nil {
			t.Fatal(err)
		}
	}
	return s, AnalysisInput{Agent: "仪玄", Team: []Support{
		{Name: lucia, Mode: "imported", Set: "月光骑士颂"},
		{Name: fufu, Mode: "imported", Set: "山大王"},
	}}
}

func TestYixuanTeamWindows(t *testing.T) {
	s, in := yixuanParty(t)
	check := func(crit, king, hp, moon float64) {
		t.Helper()
		p, err := s.PreviewTeam(context.Background(), in)
		if err != nil {
			t.Fatal(err)
		}
		if p.Members[1].SetWearerCrit == nil {
			if in.Team[1].Set != "" {
				t.Fatal("missing wearer crit")
			}
		} else {
			closeTo(t, *p.Members[1].SetWearerCrit, crit)
		}
		effects := map[string]models.AgentAttribute{}
		for _, item := range p.Effects {
			b := effects[item.Name]
			b.Add(item.Buff)
			effects[item.Name] = b
		}
		closeTo(t, effects["山大王"].CriticalDamage, king)
		closeTo(t, effects["铸梦炉歌"].HPBonus, hp)
		closeTo(t, effects["月光骑士颂"].CommonDamageBonus, moon)
		if _, exists := effects["燃狱齿轮"]; exists {
			t.Fatal("wearer-only buff applied to teammate")
		}
	}
	check(.514, .30, .15, .18)
	in.Team[1].RankOverride = new(int)
	check(.394, .15, .15, .18)
	in.Team[0].CombatWindows = map[string]bool{"涌泉": false, "破暗": false}
	in.Team[1].CombatWindows = map[string]bool{"虎啸": false}
	check(.394, 0, 0, 0)
	in.Team[0].EngineConditions = map[string]float64{"铸梦炉歌/帷幕": .5}
	in.Team[1].SetTriggers = map[string]float64{"山大王": .4}
	check(.394, .06, .075, 0)
	in.Team[0].EngineOverride = &SupportEngine{}
	in.Team[1].Set = ""
	check(0, 0, 0, 0)
}

func TestYixuanReferenceAndMindscapes(t *testing.T) {
	s, in := yixuanParty(t)
	ctx := context.Background()
	solve := func(rank int) Result {
		t.Helper()
		in.Training = &TrainingOverride{Rank: &rank}
		r, err := s.Analyze(ctx, in, true)
		if err != nil {
			t.Fatal(err)
		}
		if r.Alternative == nil {
			t.Fatal("missing search result")
		}
		closeTo(t, r.Alternative.Score, r.Baseline.Score)
		return r
	}
	for rank, n := range []int{4, 5, 6, 6, 6, 6, 10} {
		r := solve(rank)
		closeTo(t, r.AppliedSetTriggers["云岿如我"], 3)
		closeTo(t, r.AppliedSetTriggers["云岿如我/满层贯穿"], 1)
		if rank == 0 {
			closeTo(t, r.Baseline.FullCritPanel, .68)
		} else {
			closeTo(t, r.Baseline.FullCritPanel, .58)
		}
		w := r.Weights
		if len(w.Teammates) != 2 || w.Sequence == nil || len(w.Sequence.Steps) != n || len(r.Baseline.ActionBonuses) != n {
			t.Fatalf("rank %d missing team hand: %s %s", rank, w.Reference, w.Reason)
		}
		if w.Sequence.Steps[0].Level != 11+skillRankBonus(rank) {
			t.Fatalf("rank %d effective skill level", rank)
		}
		var total float64
		for _, dmg := range r.Baseline.ActionDamage {
			total += dmg
		}
		closeTo(t, total, r.Baseline.Score*w.Sequence.Total/100)
		a := r.Baseline.ActionBonuses
		closeTo(t, a[0].CriticalDamage, 0)
		closeTo(t, a[0].FinalDamageBonus, .25)
		closeTo(t, a[0].CommonDamageBonus, 1)
		closeTo(t, a[1].CriticalDamage, .4)
		if rank == 0 {
			continue
		}
		closeTo(t, a[1].DamageResistance, 0)
		closeTo(t, w.Sequence.Steps[1].Damage, 50)
		if rank == 1 {
			closeTo(t, a[0].DamageResistance, 0)
			continue
		}
		closeTo(t, w.Sequence.Steps[5].Damage, 1200)
		closeTo(t, a[0].DamageResistance, -.15)
		closeTo(t, a[5].DamageResistance, -.15)
		closeTo(t, a[5].CommonDamageBonus, .6)
		for _, j := range []int{3, 4} {
			want := .6
			if rank >= 4 {
				want += .6
			}
			closeTo(t, a[j].CommonDamageBonus, want)
		}
		if rank == 6 {
			closeTo(t, a[1].CommonSheerDamageBonus, .20)
			closeTo(t, a[7].DamageResistance, 0)
			closeTo(t, w.Sequence.Steps[9].Damage, 1200)
		}
	}
	in.Stun = true
	full := solve(4)
	closeTo(t, full.Baseline.ActionBonuses[3].CommonDamageBonus, 1.5)
	in.CombatWindows = map[string]bool{"凝神": false}
	in.CombatStacks = map[string]int{"静心": 1}
	custom := solve(4)
	closeTo(t, custom.Baseline.ActionBonuses[3].CommonDamageBonus, 1.2)
	if len(custom.Weights.WindowSteps) > 0 || custom.Baseline.Score >= full.Baseline.Score {
		t.Fatal("manual windows not respected")
	}
	in.CombatWindows, in.CombatStacks = nil, nil
	slices.Reverse(in.Team)
	closeTo(t, solve(4).Baseline.Score, full.Baseline.Score)
	in.Team = in.Team[:1]
	other := solve(4)
	if len(other.Weights.Teammates) != 0 || other.Weights.Reference == full.Weights.Reference {
		t.Fatal("team preset leaked after changing party")
	}
	closeTo(t, other.Baseline.ActionBonuses[2].CommonDamageBonus, 1.2)
	in.Team = nil
	solo := solve(1)
	if len(solo.Weights.WindowSteps) > 0 || solo.Weights.Sequence.Steps[1].Technique != "影画：落雷" {
		t.Fatal("solo rotation should retain the bolt but not the party-only window")
	}
	closeTo(t, solo.Baseline.ActionBonuses[1].CriticalDamage, 0)
	in.MoveShares = map[string]float64{"basic": 1}
	if manual := solve(2); manual.Weights.Sequence != nil || len(manual.Weights.WindowSteps) > 0 {
		t.Fatal("manual rotation inherited preset")
	}
}

func TestYixuanSustainedAndOpeningCrit(t *testing.T) {
	s, in := yixuanParty(t)
	ctx := context.Background()
	initial, err := s.Analyze(ctx, in, false)
	if err != nil {
		t.Fatal(err)
	}
	solve := func(panel float64, requireFull bool) Result {
		t.Helper()
		in.OutGameBuff.CriticalRate = panel - initial.Baseline.Panel.CriticalRate
		in.FullCrit = requireFull
		r, err := s.Analyze(ctx, in, true)
		if err != nil {
			t.Fatal(err)
		}
		closeTo(t, r.Baseline.Panel.CriticalRate, panel)
		return r
	}
	checkRates := func(b Build, rates ...float64) {
		t.Helper()
		if len(b.ActionCritRates) != len(rates) {
			t.Fatalf("unexpected step rates %v", b.ActionCritRates)
		}
		for i, rate := range rates {
			closeTo(t, b.ActionCritRates[i], rate)
		}
	}
	nextCrit := func(r Result) float64 {
		for _, g := range r.Rolls {
			if g.Key == "critical_rate" {
				return g.GainPct
			}
		}
		t.Fatal("missing crit gain")
		return 0
	}
	near := solve(.578, false)
	checkRates(near.Baseline, .998, .998, .998, .998, .998, .998)
	full := solve(.58, true)
	checkRates(full.Baseline, 1, 1, 1, 1, 1, 1)
	closeTo(t, full.Baseline.FullCritPanel, .58)
	closeTo(t, nextCrit(full), 0)
	closeTo(t, nextCrit(near), gain(near.Baseline.Score, full.Baseline.Score))

	in.ReferenceRotation = "卢西娅橘福福 · 双终结接聚墨 · 零层起手"
	opening := solve(.626, false)
	checkRates(opening.Baseline, .966, .966, 1, 1, 1, 1)
	closeTo(t, opening.Baseline.FullCritPanel, .66)
	steps := opening.Weights.Sequence.Steps
	closeTo(t, opening.Baseline.Combat.CriticalRate, 1-.034*(steps[0].Share+steps[1].Share))
	if nextCrit(opening) <= 0 || opening.Baseline.Score >= full.Baseline.Score {
		t.Fatal("opening should miss early crit and full-stack sheer damage")
	}
	in.FullCrit = true
	if _, err := s.Analyze(ctx, in, true); err == nil {
		t.Fatal("a capped average must not qualify with the first two hits below cap")
	}
	checkRates(solve(.66, true).Baseline, 1, 1, 1, 1, 1, 1)

	in.ReferenceRotation = ""
	in.Team = nil
	alone := solve(.58, true)
	closeTo(t, alone.Baseline.FullCritPanel, .58)
	closeTo(t, alone.AppliedSetTriggers["云岿如我"], 3)
	in.SetTriggers = map[string]float64{"云岿如我": 0}
	off := solve(.58, false)
	closeTo(t, off.Baseline.Combat.CriticalRate, .88)
	closeTo(t, off.Baseline.FullCritPanel, .70)
	closeTo(t, off.AppliedSetTriggers["云岿如我/满层贯穿"], 0)
	in.SetTriggers["云岿如我"] = 2
	if solve(.58, false).SetTriggerBasis["云岿如我/满层贯穿"].Source != "unknown" {
		t.Fatal("a manual average cannot determine the three-stack window")
	}
	in.SetTriggers["云岿如我/满层贯穿"] = .5
	closeTo(t, solve(.58, false).AppliedSetTriggers["云岿如我/满层贯穿"], .5)
}
