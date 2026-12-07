package lab

import (
	"context"
	"database/sql"
	"testing"
	"zzz_helper/modules/zzz/calc"
	"zzz_helper/modules/zzz/models"
)

func TestRepeatedSleevesMatchSeparateCopies(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	saveAgent(t, s, "甲")
	worn, err := s.Store.SaveDisc(ctx, DiscInput{Disc: makeDisc(2, "甲")})
	if err != nil {
		t.Fatal(err)
	}
	const img = "observed"
	if err := s.Store.transaction(ctx, func(tx *sql.Tx) error {
		return insertImage(ctx, tx, Image{ID: img, MIME: "image/png", Data: []byte{1}})
	}); err != nil {
		t.Fatal(err)
	}
	loose := makeDisc(2, "")
	loose.Image = img
	first, err := s.Store.SaveDisc(ctx, DiscInput{Disc: loose})
	if err != nil || first.ID == worn.ID {
		t.Fatal("空闲实物覆盖了同词条的已装备盘", err)
	}
	ids := make(map[string]bool)
	for pass := 0; pass < 2; pass++ {
		seen := make(map[string]bool)
		for index := 0; index < 3; index++ {
			scan, err := s.persistObservation(ctx, Image{ID: img}, Scan{Image: img, Disc: &loose}, seen, first.ID)
			if err != nil {
				t.Fatal(err)
			}
			if pass == 1 && !ids[scan.Disc.ID] {
				t.Fatal("重复扫描新建了实物盘")
			}
			ids[scan.Disc.ID] = true
		}
	}
	if len(ids) != 3 {
		t.Fatal("相同词条的三张盘被合并")
	}
}

func TestSharpCriticalExpectation(t *testing.T) {
	for _, tc := range []struct{ rate, want float64 }{{0, 1}, {.5, 1.75}, {1, 2.5}, {1.5, 4.375}, {2, 6.25}, {2.4, 6.25}} {
		p := models.DamageParam{AgentInfo: models.AgentInfo{Specialty: models.SpecialtyArmorer, Attribute: models.AgentAttribute{Defense: 1000, Attack: 5, CriticalRate: tc.rate, CriticalDamage: 4, SharpCritDamage: 1.5}}, TestData: models.TestData{LevelBase: 794, DamageMultiplier: 1}}
		v, err := calc.DamageCalc(p, nil)
		if err != nil {
			t.Fatal(err)
		}
		closeTo(t, v.Output, 1000*tc.want)
	}
}

func TestMaxRobinAndExactSetCounts(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	for _, a := range []Agent{
		{Name: "挽昼", Specialty: "armorer", Element: "fire", Base: &models.AgentAttribute{Defense: 1000, CriticalRate: .9, SharpCritDamage: 1.5}},
		{Name: "知更鸟", Specialty: "defense", Rank: 0, Engine: "星韵流彩", EngineRank: 1, EngineLevel: 60},
	} {
		if _, err := s.Store.SaveAgent(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	for n := 1; n <= 6; n++ {
		d := makeDisc(n, "挽昼")
		d.Set = "星之碑"
		if n <= 2 {
			d.Set = "荆棘玫瑰"
		}
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d}); err != nil {
			t.Fatal(err)
		}
	}
	d := makeDisc(1, "")
	for n := 1; n <= 4; n++ {
		allyDisc := makeDisc(n, "知更鸟")
		allyDisc.Set = "雪兔梦游仙境 "
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: allyDisc}); err != nil {
			t.Fatal(err)
		}
	}
	d.Set = "星之碑"
	d.Sub = Stats{"defense": 45}
	if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d}); err != nil {
		t.Fatal(err)
	}
	in := AnalysisInput{Agent: "挽昼", MatchEquippedSets: true, Team: []Support{{Name: "知更鸟", Mode: "max", OutGameBuff: &models.AgentAttribute{HP: 20000}}}}
	r, err := s.Analyze(ctx, in, true)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, r.Baseline.Combat.Defense-r.Baseline.Panel.Defense, 1000)
	closeTo(t, r.Baseline.Combat.SharpCritDamage, 1.9)
	closeTo(t, r.Baseline.Combat.CommonDamageBonus, .55)
	if r.Input.Team[0].Set != "雪兔梦游仙境" || r.Input.Team[0].EngineRank != 1 {
		t.Fatal("队友快照缺少实际四件套或音擎")
	}
	if r.Evaluated != 1 || r.Alternative.Sets["星之碑"] != 4 || r.Alternative.Sets["荆棘玫瑰"] != 2 {
		t.Fatal("exact set count admitted a five-piece result")
	}
	d = makeDisc(3, "")
	d.Set = "荆棘玫瑰"
	d.Sub = Stats{"critical_rate": .072}
	if _, err = s.Store.SaveDisc(ctx, DiscInput{Disc: d}); err != nil {
		t.Fatal(err)
	}
	r, err = s.Analyze(ctx, in, true)
	if err != nil {
		t.Fatal(err)
	}
	if r.Evaluated != 2 || r.Alternative.Discs[0].Set != "星之碑" || r.Alternative.Discs[2].Set != "荆棘玫瑰" {
		t.Fatal("set exchange between slots missing")
	}
}
