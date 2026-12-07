package lab

import (
	"context"
	"testing"

	"zzz_helper/modules/zzz/models"
)

func TestFilteredSetPreviewSharesScoresAndWritesNoHistory(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	const actor, set = "预览角色", "激素朋克"
	saveAgent(t, s, actor)
	for slot := 1; slot <= 6; slot++ {
		d := makeDisc(slot, actor)
		d.Set = set
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d}); err != nil {
			t.Fatal(err)
		}
	}
	in := AnalysisInput{Agent: actor, FourPieceSets: []string{set}}
	preview := func() (SetPreview, SetEstimate) {
		t.Helper()
		p, err := s.PreviewSets(ctx, SetPreviewInput{AnalysisInput: in})
		if err != nil || p.EquippedSlots != 6 || len(p.Sets) != 1 {
			t.Fatalf("preview: %+v, %v", p, err)
		}
		return p, p.Sets[0]
	}
	p, row := preview()
	if row.Trigger == nil || row.Trigger.Source != "generic" || row.Trigger.Value != .5 || row.Trigger.Reason == "" {
		t.Fatal(row.Trigger)
	}
	const baseATK = 1316.0 // white ATK 1000 and slot two +316
	closeTo(t, *row.TwoGain, 100*(100/baseATK))
	closeTo(t, *row.FourGain, gain(baseATK, (baseATK+100)*1.125))
	closeTo(t, *row.TriggerGain, 12.5)
	for _, value := range []float64{0, 1} {
		in.SetTriggers = map[string]float64{set: value}
		_, v := preview()
		closeTo(t, *v.TwoGain, *row.TwoGain)
		closeTo(t, *v.FourGain, gain(baseATK, (baseATK+100)*(1+.25*value)))
		closeTo(t, *v.TriggerGain, 25*value)
		if v.Trigger.Source != "input" || v.Trigger.Value != value {
			t.Fatal(v.Trigger)
		}
	}
	in.FourPieceSets, in.TwoPieceSets = nil, []string{set}
	_, two := preview()
	if two.Trigger != nil || two.TriggerGain != nil || two.FourGain != nil || two.TwoGain == nil {
		t.Fatal(two)
	}
	in.TwoPieceSets, in.Sets = nil, []string{"待收录套装"}
	_, missing := preview()
	if missing.TwoGain != nil || missing.FourGain != nil || missing.Note == "" {
		t.Fatal(missing)
	}
	var reports int
	if err := s.Store.db.QueryRowContext(ctx, "SELECT count(*) FROM lab_record WHERE kind='report'").Scan(&reports); err != nil || reports != 0 {
		t.Fatalf("read-only preview created history: %d %v", reports, err)
	}
	in.Sets, in.SetTriggers = nil, nil
	result, err := s.Analyze(ctx, in, false)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, *row.FourGain, gain(p.ReferenceScore, result.Baseline.Score))
}

func TestEquipmentEstimatesRespectWearerSceneAndWeapon(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	const seed, other, support, engine, scene = "「席德」", "另一位强攻", "支援角色", "机巧心种", "冷启动"
	for _, a := range []Agent{{Name: seed, Skills: rotationTestSkills(12, 11, 11)}, {Name: other, Specialty: "attack"}, {Name: support, Specialty: "support"}} {
		a.Base = &models.AgentAttribute{Attack: 1000, CriticalRate: .4, CriticalDamage: .5}
		a.Engine, a.EngineRank = engine, 1
		if _, err := s.Store.SaveAgent(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	in := AnalysisInput{Agent: seed, Scenario: scene, ReferenceRotation: "双强攻速切", Model: "direct", Team: []Support{{Name: other, Mode: "imported"}}, FourPieceSets: []string{"拂晓生花"}}
	check := func(source string, value float64) {
		t.Helper()
		p, err := s.PreviewSets(ctx, SetPreviewInput{AnalysisInput: in})
		if err != nil || p.Engine == nil || p.Engine.Source != source || p.Engine.Value != value {
			t.Fatalf("engine %v, %v, expected %s %g", p.Engine, err, source, value)
		}
	}
	check("preset", 2)
	active, err := s.PreviewSets(ctx, SetPreviewInput{AnalysisInput: in})
	if err != nil {
		t.Fatal(err)
	}
	in.SetTriggers = map[string]float64{"拂晓生花": 0}
	inactive, err := s.PreviewSets(ctx, SetPreviewInput{AnalysisInput: in})
	if err != nil {
		t.Fatal(err)
	}
	on, off := active.Sets[0], inactive.Sets[0]
	if *off.FourGain <= *off.TwoGain {
		t.Fatal("lost permanent four-piece basic damage")
	}
	closeTo(t, *on.TriggerGain, gain(100+*off.FourGain, 100+*on.FourGain))
	closeTo(t, *off.TriggerGain, 0)
	in.SetTriggers = nil
	in.Agent = other
	in.ReferenceRotation, in.Team = "", nil
	check("generic", 1)
	key := EquipmentTriggerKey{Agent: other, Scenario: scene, Engine: engine}
	save := func(source string, n float64) error {
		_, err := s.SaveEquipmentTrigger(ctx, EquipmentTriggerSetting{key, models.TriggerEstimate{Value: &n, Reason: "本段循环的命中记录"}, source})
		return err
	}
	if err := save("agent", 2); err != nil {
		t.Fatal(err)
	}
	check("agent", 2)
	if err := save("user", 0); err != nil {
		t.Fatal(err)
	}
	check("user", 0)
	n := 1
	in.EngineStacks = &n
	check("input", 1)
	in.EngineStacks, in.Scenario = nil, "另一场景"
	check("generic", 1)
	in.Scenario = scene
	if err := save("user", 1.5); err == nil {
		t.Fatal("accepted fractional engine stacks")
	}
	if err := s.ResetEquipmentTrigger(ctx, key, "user"); err != nil {
		t.Fatal(err)
	}
	check("agent", 2)
	// Changing the damage formula to direct must not grant an Attack passive.
	in.Agent = support
	in.SetTriggers = map[string]float64{"拂晓生花": 1}
	p, err := s.PreviewSets(ctx, SetPreviewInput{AnalysisInput: in})
	if err != nil || p.Engine != nil || p.Sets[0].Trigger.Source != "ineligible" || p.Sets[0].Trigger.Value != 0 {
		t.Fatalf("wrong wearer: %+v, %v", p, err)
	}
	a := Agent{Name: other, Specialty: "attack", Engine: "深海访客", EngineRank: 1, EngineLevel: 60, Base: &models.AgentAttribute{Attack: 1000}}
	if _, err := s.Store.SaveAgent(ctx, a); err != nil {
		t.Fatal(err)
	}
	in.Agent = other
	p, err = s.PreviewSets(ctx, SetPreviewInput{AnalysisInput: in})
	if err != nil || p.Engine != nil {
		t.Fatalf("old weapon stacks survived swap: %+v %v", p.Engine, err)
	}
	for _, spec := range []string{"attack", "support", ""} {
		a.Specialty = spec
		d, _ := s.Catalog.loadout(a)
		closeTo(t, d.WeaponEngine.OutGame.Attack, 713)
		closeTo(t, d.WeaponEngine.OutGame.CriticalRate, .24)
		if spec == "attack" {
			closeTo(t, d.WeaponEngine.PassiveOutGame.IceDamageBonus, .25)
		} else {
			closeTo(t, d.WeaponEngine.PassiveOutGame.IceDamageBonus, 0)
			closeTo(t, d.WeaponEngine.InGame.CriticalRate, 0)
		}
	}
}
