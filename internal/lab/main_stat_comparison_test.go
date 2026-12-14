package lab

import (
	"context"
	"maps"
	"testing"

	"zzz_helper/modules/zzz/models"
)

func TestMainStatComparisonMatchesPhysicalSwap(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	const actor, fire, pen = "对照角色", "fire_damage_bonus", "penetration_radio"
	_, err := s.Store.SaveAgent(ctx, Agent{Name: actor, Element: "fire", Level: 60, Base: &models.AgentAttribute{
		Attack: 1000, Defense: 500, CriticalRate: .05, CriticalDamage: .5,
	}})
	if err != nil {
		t.Fatal(err)
	}
	var candidate, original Disc
	for slot := 1; slot <= 6; slot++ {
		d := makeDisc(slot, actor)
		d.Rarity, d.Set = "S", "星之碑"
		if slot == 1 || slot == 3 {
			d.Set = "啄木鸟电音"
		}
		if slot == 5 {
			d.Main, d.Sub = Stats{fire: .3}, Stats{"defense_bonus": .096, "penetration": 27, "critical_rate": .048}
		}
		saved, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d})
		if err != nil {
			t.Fatal(err)
		}
		if slot == 5 {
			original = saved
			d.Owner, d.Main = "", Stats{pen: .24}
			candidate, err = s.Store.SaveDisc(ctx, DiscInput{Disc: d})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	in := AnalysisInput{Agent: actor, Candidate: candidate.ID, FourPieceSets: []string{"荆棘玫瑰"},
		TwoPieceSets: []string{"河豚电音"}, Buff: models.AgentAttribute{CommonDamageBonus: .1},
		OutGameBuff: models.AgentAttribute{PenetrationRadio: .08}}
	opts := MainStatOptions{Slot: 5}
	preview := func() map[string]MainStatRow {
		t.Helper()
		p, err := s.PreviewSets(ctx, SetPreviewInput{AnalysisInput: in, Comparison: &SetComparisonOptions{}, MainStatComparison: &opts})
		c := p.MainStatComparison
		if err != nil || p.Comparison == nil || c == nil || c.Note != "" || c.Equipped != fire || c.Set != original.Set || p.EquippedSlots != 6 {
			t.Fatalf("main comparison: %+v, %v", c, err)
		}
		rows := map[string]MainStatRow{}
		for _, row := range c.Rows {
			rows[row.Key] = row
		}
		if len(rows) != 10 || !rows["defense_bonus"].ConflictsWithSub || rows[pen].ConflictsWithSub || rows["penetration"].Score != 0 {
			t.Fatal("wrong slot choices or main/sub conflict")
		}
		return rows
	}
	rows := preview()
	ref, alt := rows[fire], rows[pen]
	closeTo(t, ref.RelativeGain, 0)
	closeTo(t, alt.RelativeGain, gain(ref.Score, alt.Score))
	closeTo(t, ref.Panel.FireDamageBonus-alt.Panel.FireDamageBonus, .30)
	closeTo(t, alt.Panel.PenetrationRadio-ref.Panel.PenetrationRadio, .24)
	closeTo(t, alt.Panel.Penetration, 27)
	closeTo(t, alt.Panel.Defense, ref.Panel.Defense)
	closeTo(t, alt.Combat.FireSharpIgnore, .2)
	opts.Reference = pen
	reversed := preview()
	closeTo(t, reversed[pen].RelativeGain, 0)
	closeTo(t, reversed[fire].RelativeGain, gain(alt.Score, ref.Score))
	in.Buff.DefenseReduction = 1
	capped := preview()
	closeTo(t, capped["ice_damage_bonus"].Score, capped[pen].Score)
	if alt.Score <= rows["ice_damage_bonus"].Score {
		t.Fatal("penetration should help against a target with defense remaining")
	}
	var count int
	if err := s.Store.db.QueryRowContext(ctx, "SELECT count(*) FROM lab_record WHERE kind='report'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("preview wrote %d reports: %v", count, err)
	}
	in.Buff.DefenseReduction = 0
	actual, err := s.Analyze(ctx, in, false)
	if err != nil || actual.Alternative == nil || actual.Baseline.Slots[4] != original.ID || actual.Alternative.Slots[4] != candidate.ID {
		t.Fatalf("physical comparison: %v", err)
	}
	closeTo(t, ref.Score, actual.Baseline.Score)
	closeTo(t, alt.Score, actual.Alternative.Score)
	closeTo(t, alt.RelativeGain, actual.GainPct)
	if !maps.Equal(actual.Baseline.Discs[4].Main, original.Main) || !maps.Equal(actual.Baseline.Discs[4].Sub, original.Sub) {
		t.Fatal("preview changed the worn disc")
	}
}

func TestMainStatChoicesByLevel(t *testing.T) {
	for _, tc := range []struct {
		slot, level int
		rarity      string
		key         string
		value       float64
		count       int
	}{
		{4, 15, "S", "anomaly_proficiency", 92, 6}, {4, 0, "S", "critical_rate", .06, 6},
		{5, 15, "S", "wind_damage_bonus", .30, 10}, {5, 10, "S", "penetration_radio", .18, 10},
		{6, 15, "S", "impact", .18, 6}, {6, 15, "S", "energy_regen", .60, 6},
		{5, 12, "A", "penetration_radio", .16, 10}, {4, 9, "B", "anomaly_proficiency", 32, 6},
	} {
		values, _ := mainStatValues(tc.slot, tc.rarity, tc.level)
		if len(values) != tc.count || values[tc.key] != tc.value {
			t.Fatalf("%+v: %v", tc, values)
		}
		for key, v := range values {
			if v <= 0 || !mainAllowed(tc.slot, key) {
				t.Fatalf("bad value %s = %g in slot %d", key, v, tc.slot)
			}
		}
	}
}

func TestMainStatPreviewUsesEffectiveRankAndParty(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	const name = "挽昼"
	if _, err := s.Store.SaveAgent(ctx, Agent{Name: name, Level: 60, Rank: 6, Element: "fire", Specialty: models.SpecialtyArmorer,
		Base: &models.AgentAttribute{Defense: 1300, CriticalRate: 1, SharpCritDamage: 1.5}}); err != nil {
		t.Fatal(err)
	}
	d := makeDisc(5, name)
	d.Main = Stats{"fire_damage_bonus": .3}
	if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d}); err != nil {
		t.Fatal(err)
	}
	req := SetPreviewInput{AnalysisInput: AnalysisInput{Agent: name}, MainStatComparison: &MainStatOptions{Slot: 5}}
	preview := func(rank int, teammate string) MainStatRow {
		t.Helper()
		p, err := s.PreviewSets(ctx, req)
		if err != nil || p.Rank != rank || (teammate == "" && len(p.Teammates) != 0) ||
			(teammate != "" && (len(p.Teammates) != 1 || p.Teammates[0] != teammate)) {
			t.Fatalf("rank %d, party %v, error %v", p.Rank, p.Teammates, err)
		}
		for _, row := range p.MainStatComparison.Rows {
			if row.Key == "penetration_radio" {
				return row
			}
		}
		t.Fatalf("no penetration comparison: %s", p.MainStatComparison.Note)
		return MainStatRow{}
	}
	worn := preview(6, "")
	rank := 2
	req.Training = &TrainingOverride{Rank: &rank}
	sim := preview(2, "")
	closeTo(t, worn.Combat.DefenseReduction-sim.Combat.DefenseReduction, .15)
	closeTo(t, worn.Value, sim.Value)
	if worn.RelativeGain == sim.RelativeGain || worn.Score == sim.Score {
		t.Fatal("changing the mindscape did not recalculate the comparison")
	}
	saveAgent(t, s, "队友")
	req.Team = []Support{{Name: "队友", Mode: "imported"}}
	preview(2, "队友")
	req.Training, req.Team = nil, nil
	closeTo(t, preview(6, "").RelativeGain, worn.RelativeGain)
}

func TestMainStatPreviewOnlyForEquippedVariableSlots(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	saveAgent(t, s, "甲")
	req := SetPreviewInput{AnalysisInput: AnalysisInput{Agent: "甲"}, Comparison: &SetComparisonOptions{}}
	p, err := s.PreviewSets(ctx, req)
	if err != nil || p.MainStatComparison != nil {
		t.Fatal("main comparison must be opt-in", err)
	}
	req.MainStatComparison = &MainStatOptions{Slot: 3}
	if _, err := s.PreviewSets(ctx, req); err == nil {
		t.Fatal("slot 3 has a fixed main stat")
	}
	req.MainStatComparison.Slot = 6
	p, err = s.PreviewSets(ctx, req)
	if err != nil || p.Comparison == nil || p.MainStatComparison.Note == "" || len(p.MainStatComparison.Rows) != 0 {
		t.Fatalf("empty slot: %v, %v", p.MainStatComparison, err)
	}
}
