package lab

import (
	"context"
	"testing"

	"zzz_helper/modules/zzz/models"
)

func TestRoseUsesInitialDefenseAtBothBoundaries(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	const set = "荆棘玫瑰"
	a := Agent{Name: "测试佩戴者", Element: "fire", Specialty: "attack", Base: &models.AgentAttribute{Attack: 1000, Defense: 500, CriticalRate: .05, CriticalDamage: .5}}
	if _, err := s.Store.SaveAgent(ctx, a); err != nil {
		t.Fatal(err)
	}
	for slot := 1; slot <= 4; slot++ {
		d := makeDisc(slot, a.Name)
		d.Set = set
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ def, bonus float64 }{{999, 0}, {1000, .08}, {1799, .08}, {1800, .16}} {
		// 500 base, 16% from the set, and 184 from slot 3.
		in := AnalysisInput{Agent: a.Name, OutGameBuff: models.AgentAttribute{Defense: tc.def - 764}, Buff: models.AgentAttribute{Defense: 2000}}
		r, err := s.Analyze(ctx, in, false)
		if err != nil {
			t.Fatal(err)
		}
		closeTo(t, r.Baseline.Panel.Defense, tc.def)
		closeTo(t, r.Baseline.Combat.CriticalRate, .05+tc.bonus)
		closeTo(t, r.Baseline.Combat.CommonDamageBonus, .15)
		p, err := s.PreviewSets(ctx, SetPreviewInput{AnalysisInput: in})
		if err != nil {
			t.Fatal(err)
		}
		closeTo(t, *p.Sets[0].FourGain, gain(p.ReferenceScore, r.Baseline.Score))
	}
}

func TestBranchBladeAndIndependentVeilWindows(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	a := Agent{Name: "测试代理人", Element: "ice", Specialty: "attack", Base: &models.AgentAttribute{Attack: 1000, AnomalyMastery: 114, CriticalDamage: .5, CriticalRate: .05}}
	if _, err := s.Store.SaveAgent(ctx, a); err != nil {
		t.Fatal(err)
	}
	apply := func(set string) {
		for slot := 1; slot <= 4; slot++ {
			d := makeDisc(slot, a.Name)
			d.Set = set
			if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d}); err != nil {
				t.Fatal(err)
			}
		}
	}
	apply("折枝剑歌")
	for _, tc := range []struct{ mastery, freeze, cd, cr float64 }{{0, 0, .66, .05}, {1, 0, .96, .05}, {0, 1, .66, .17}, {1, 1, .96, .17}} {
		r, err := s.Analyze(ctx, AnalysisInput{Agent: a.Name, Buff: models.AgentAttribute{AnomalyMastery: tc.mastery}, SetTriggers: map[string]float64{"折枝剑歌": tc.freeze}}, false)
		if err != nil {
			t.Fatal(err)
		}
		closeTo(t, r.Baseline.Combat.CriticalRate, tc.cr)
		closeTo(t, r.Baseline.Combat.CriticalDamage, tc.cd)
	}
	apply("沧浪行歌")
	in := AnalysisInput{Agent: a.Name, FourPieceSets: []string{"沧浪行歌"}, SetTriggers: map[string]float64{"沧浪行歌": 0, "沧浪行歌/帷幕延展": 1}}
	r, err := s.Analyze(ctx, in, false)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, r.Baseline.Combat.CriticalRate, .15)
	closeTo(t, r.Baseline.Combat.AttackBonus, .10)
	p, err := s.PreviewSets(ctx, SetPreviewInput{AnalysisInput: in})
	if err != nil {
		t.Fatal(err)
	}
	row := p.Sets[0]
	if row.Trigger.Value != 0 || len(row.AdditionalTriggers) != 1 || row.AdditionalTriggers[0].Source != "input" || row.TriggerGain == nil || *row.TriggerGain <= 0 {
		t.Fatalf("separate windows: %+v", row)
	}
	a.Specialty = "stun"
	if _, err := s.Store.SaveAgent(ctx, a); err != nil {
		t.Fatal(err)
	}
	p, err = s.PreviewSets(ctx, SetPreviewInput{AnalysisInput: in})
	if err != nil {
		t.Fatal(err)
	}
	if p.Sets[0].AdditionalTriggers[0].Source != "ineligible" {
		t.Fatal("non-Attack wearer triggered veil extension")
	}
}

func TestKingOfTheSummitChecksItsWearerAndDeduplicates(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	for _, a := range []Agent{
		{Name: "主输出", Specialty: "attack", Base: &models.AgentAttribute{Attack: 1000, CriticalRate: .9, CriticalDamage: .5}},
		{Name: "击破甲", Specialty: "stun", Base: &models.AgentAttribute{Attack: 900, CriticalRate: .49}},
		{Name: "击破乙", Specialty: "stun", Base: &models.AgentAttribute{Attack: 900, CriticalRate: .5}},
	} {
		if _, err := s.Store.SaveAgent(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	fighter := func(name string) Support {
		return Support{Name: name, Mode: "imported", Set: "山大王", SetTriggers: map[string]float64{"山大王": 1}}
	}
	for _, tc := range []struct {
		team   []Support
		damage float64
	}{{[]Support{fighter("击破甲")}, .15}, {[]Support{fighter("击破乙")}, .30}, {[]Support{fighter("击破甲"), fighter("击破乙")}, .30}, {[]Support{fighter("击破乙"), fighter("击破甲")}, .30}} {
		in := AnalysisInput{Agent: "主输出", Team: tc.team}
		r, err := s.Analyze(ctx, in, false)
		if err != nil {
			t.Fatal(err)
		}
		closeTo(t, r.Baseline.Combat.CriticalDamage, .5+tc.damage)
		p, err := s.PreviewTeam(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Effects) != 1 {
			t.Fatalf("same-name party buff: %+v", p.Effects)
		}
	}
}
