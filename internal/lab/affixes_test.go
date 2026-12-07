package lab

import (
	"context"
	"testing"
)

func TestEffectiveAffixesFollowTheAnalyzedAgent(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	revision := seedTestLogin(t, s)
	fi := Member{Agent: Agent{Name: "菲欧妮", GameID: 1641}}
	other := Member{Agent: Agent{Name: "其他代理人", GameID: 2}}
	saveAgent(t, s, fi.Agent.Name)
	plan := func(keys ...string) *EffectivePlan {
		p := &EffectivePlan{Substats: map[string]bool{}}
		for _, d := range StatDefs {
			if d.Roll > 0 {
				p.Substats[d.Key] = false
			}
		}
		for _, key := range keys {
			p.Substats[key] = true
		}
		return p
	}
	fi.Agent.EffectivePlan = plan("anomaly_proficiency", "attack_bonus")
	other.Agent.EffectivePlan = plan("critical_rate")
	for i, sub := range []Stats{
		{"anomaly_proficiency": 45, "critical_damage": .048, "critical_rate": .024, "defense_bonus": .096},
		{"anomaly_proficiency": 18, "attack_bonus": .12, "critical_rate": .024, "critical_damage": .048},
		{"anomaly_proficiency": 18, "attack_bonus": .12, "critical_damage": .048, "hp_bonus": .06},
		{"attack_bonus": .09, "defense_bonus": .096, "critical_rate": .024, "penetration": 27},
		{"anomaly_proficiency": 27, "attack_bonus": .03, "penetration": 18, "hp_bonus": .06},
		{"anomaly_proficiency": 27, "attack_bonus": .09, "defense": 15, "penetration": 18},
	} {
		d := makeDisc(i+1, "")
		d.Rarity, d.Sub = "S", sub
		if i >= 3 {
			d.Main = []Stats{{"anomaly_proficiency": 92}, {"fire_damage_bonus": .3}, {"anomaly_mastery_bonus": .3}}[i-3]
		}
		fi.Discs = append(fi.Discs, d)
	}
	fi.Discs[0].SubUpgrades = map[string]SubUpgrade{"anomaly_proficiency": {Count: 4}}
	d := makeDisc(1, "")
	d.Rarity, d.Sub = "S", Stats{"critical_rate": .072, "attack": 19, "attack_bonus": .03, "anomaly_proficiency": 9}
	other.Discs = []Disc{d}
	if _, err := s.importRoster(ctx, Roster{"123", []Member{fi, other}}, revision); err != nil {
		t.Fatal(err)
	}
	check := func(got *AffixHits, hits int) {
		t.Helper()
		if got == nil || got.Incomplete || got.Hits != hits {
			t.Fatalf("hits = %+v, want %d", got, hits)
		}
	}
	a, err := s.Store.Agent(ctx, fi.Agent.Name)
	if err != nil {
		t.Fatal(err)
	}
	check(a.EffectiveHits, 30)
	ws, err := s.Workspace(ctx)
	if err != nil {
		t.Fatal(err)
	}
	worn := equippedSlots(ws.Discs)
	if got := worn[a.Name][0].SubUpgrades["anomaly_proficiency"]; got.Estimated || got.Count != 4 {
		t.Fatal("lost synchronized upgrades", got)
	}
	for _, agent := range ws.Agents {
		if agent.Name == a.Name {
			check(agent.EffectiveHits, 30)
		} else {
			check(agent.EffectiveHits, 3)
		}
	}
	borrowed := worn[other.Agent.Name][0]
	r, err := s.Analyze(ctx, AnalysisInput{Agent: a.Name, Candidate: borrowed.ID, IncludeOccupied: true}, false)
	if err != nil || r.Alternative == nil {
		t.Fatal(err)
	}
	check(r.Baseline.EffectiveHits, 30)
	check(r.Alternative.EffectiveHits, 27)
	if _, err = s.Store.Equip(ctx, EquipInput{ID: borrowed.ID, Owner: a.Name}); err != nil {
		t.Fatal(err)
	}
	a, err = s.Store.Agent(ctx, fi.Agent.Name)
	if err != nil {
		t.Fatal(err)
	}
	check(a.EffectiveHits, 27)
	fi.Agent.EffectivePlan = plan("critical_damage")
	if _, err = s.importRoster(ctx, Roster{"123", []Member{fi, other}}, revision); err != nil {
		t.Fatal(err)
	}
	saved, err := s.Store.Report(ctx, r.ReportID)
	if err != nil {
		t.Fatal(err)
	}
	check(saved.Result.Baseline.EffectiveHits, 30)
	check(saved.Result.Alternative.EffectiveHits, 27)
	if !saved.Result.Agent.EffectivePlan.Substats["attack_bonus"] {
		t.Fatal("saved report lost its evaluation plan")
	}
}

func TestPartialAffixEvidence(t *testing.T) {
	d := Disc{Rarity: "A", Level: 12, Sub: Stats{"critical_rate": .032, "attack": 12}}
	d.inferUpgrades()
	p := EffectivePlan{Substats: map[string]bool{"critical_rate": true, "attack": false}}
	slots := [6]*Disc{&d}
	if hits := p.countHits(slots); hits.Hits != 1 || !hits.Incomplete {
		t.Fatal("unreported upgrade counts should give a lower bound", hits)
	}
	d.setUpgrade("critical_rate", SubUpgrade{Count: 0})
	if hits := p.countHits(slots); hits.Hits != 1 || hits.Incomplete {
		t.Fatal("an explicit zero still counts the initial roll", hits)
	}
	p.SpecialOnly = true
	if p.countHits(slots) != nil || (*EffectivePlan)(nil).countHits(slots) != nil {
		t.Fatal("a missing or special-only plan cannot grade regular substats")
	}
}
