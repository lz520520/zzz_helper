package lab

import (
	"context"
	"slices"
	"testing"

	"zzz_helper/modules/zzz/models"
)

func TestCompareSetEffectsWithTheOtherTierActive(t *testing.T) {
	const actor, rose, star, wood = "对照角色", "荆棘玫瑰", "星之碑", "啄木鸟电音"
	s, ctx := testLab(t), context.Background()
	_, err := s.Store.SaveAgent(ctx, Agent{Name: actor, Base: &models.AgentAttribute{
		Attack: 1000, Defense: 500, CriticalRate: .05, CriticalDamage: .5,
	}})
	if err != nil {
		t.Fatal(err)
	}
	for slot := 1; slot <= 6; slot++ {
		d := makeDisc(slot, actor)
		d.Set = rose
		if slot > 4 {
			d.Set = wood
		}
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d}); err != nil {
			t.Fatal(err)
		}
	}
	in := AnalysisInput{Agent: actor, FourPieceSets: []string{rose}, TwoPieceSets: []string{star, wood},
		OutGameBuff: models.AgentAttribute{Defense: 210}}
	compare := func(options SetComparisonOptions) SetEffectComparison {
		t.Helper()
		p, err := s.PreviewSets(ctx, SetPreviewInput{AnalysisInput: in, Comparison: &options})
		if err != nil || p.Comparison == nil || p.EquippedSlots != 6 {
			t.Fatalf("comparison: %v, %v", p.Comparison, err)
		}
		return *p.Comparison
	}
	find := func(c SetEffectComparison, name string) SetComparisonRow {
		t.Helper()
		for _, r := range c.Rows {
			if r.Name == name {
				return r
			}
		}
		t.Fatalf("missing %s in %+v", name, c)
		return SetComparisonRow{}
	}
	c := compare(SetComparisonOptions{})
	if c.Pieces != 2 || c.FixedSet != rose || c.ReferenceSet != wood {
		t.Fatal(c)
	}
	ref, alt := find(c, wood), find(c, star)
	if ref.Score == nil || alt.Score == nil || !ref.Equipped || alt.Equipped {
		t.Fatal(ref, alt)
	}
	closeTo(t, *ref.RelativeGain, 0)
	closeTo(t, *alt.RelativeGain, gain(*ref.Score, *alt.Score))
	// A different two-piece crosses the fixed four-piece's 1000 DEF threshold.
	closeTo(t, ref.Panel.Defense, 974)
	closeTo(t, alt.Panel.Defense, 1054)
	closeTo(t, alt.Panel.CriticalRate-ref.Panel.CriticalRate, -.08)
	closeTo(t, alt.Combat.CriticalRate, ref.Combat.CriticalRate)
	closeTo(t, alt.Combat.CommonDamageBonus, .15)
	reversed := find(compare(SetComparisonOptions{Pieces: 2, ReferenceSet: star}), wood)
	closeTo(t, *reversed.RelativeGain, gain(*alt.Score, *ref.Score))

	without := ""
	alone := compare(SetComparisonOptions{Pieces: 2, FixedSet: &without})
	closeTo(t, find(alone, star).Combat.CriticalRate-find(alone, wood).Combat.CriticalRate, -.08)
	in.FourPieceSets, in.TwoPieceSets = []string{star, rose}, []string{wood}
	four := compare(SetComparisonOptions{})
	if four.Pieces != 4 || four.FixedSet != wood || four.ReferenceSet != rose {
		t.Fatal(four)
	}
	closeTo(t, *find(four, rose).Score, *ref.Score)
	starFour := find(four, star)
	closeTo(t, starFour.Panel.Defense, ref.Panel.Defense)
	closeTo(t, starFour.Combat.CriticalRate-ref.Combat.CriticalRate, .12)
	closeTo(t, starFour.Combat.FireSharpIgnore, .20)

	in.TwoPieceSets = []string{rose, "未建模"}
	fixed := rose
	partial := compare(SetComparisonOptions{Pieces: 2, FixedSet: &fixed, ReferenceSet: "未建模"})
	for _, name := range []string{rose, "未建模"} {
		r := find(partial, name)
		if r.Note == "" || r.Score != nil || r.RelativeGain != nil {
			t.Fatal(r)
		}
	}
	if r := find(partial, wood); r.Score == nil || r.RelativeGain != nil {
		t.Fatal(r)
	}
	var history int
	if err := s.Store.db.QueryRowContext(ctx, "SELECT count(*) FROM lab_record WHERE kind='report'").Scan(&history); err != nil || history != 0 {
		t.Fatalf("preview wrote %d reports: %v", history, err)
	}
	equipped, err := s.Analyze(ctx, in, false)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, *ref.Score, equipped.Baseline.Score)
}

func TestSetComparisonDefaultsWithPartialEquipment(t *testing.T) {
	for _, tc := range []struct {
		worn    map[string]int
		general []string
		pieces  int
		want    []string
	}{
		{nil, nil, 2, nil},
		{map[string]int{"甲": 6}, nil, 4, []string{"甲"}},
		{nil, []string{"乙"}, 2, []string{"乙"}},
	} {
		c, err := selectSetComparison(AnalysisInput{}, SetComparisonOptions{}, tc.general, tc.worn)
		if err != nil || c.Pieces != tc.pieces || c.FixedChoices == nil || c.FixedSet != "" || len(c.Rows) != len(tc.want) {
			t.Fatal(c, err)
		}
		for _, row := range c.Rows {
			if row.Note != "" || !slices.Contains(tc.want, row.Name) {
				t.Fatal(row)
			}
		}
	}
	if _, err := selectSetComparison(AnalysisInput{}, SetComparisonOptions{Pieces: 3}, nil, nil); err == nil {
		t.Fatal("accepted invalid tier")
	}
}
