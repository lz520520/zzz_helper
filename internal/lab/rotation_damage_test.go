package lab

import (
	"context"
	"strings"
	"testing"

	"zzz_helper/modules/zzz/models"
)

func TestSetCoverageFollowsAgentAndRotation(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	const seed, other, wood = "「席德」", "另一位代理人", "啄木鸟电音"
	for _, name := range []string{seed, other} {
		_, err := s.Store.SaveAgent(ctx, Agent{Name: name, Specialty: "attack", Skills: rotationTestSkills(12, 11, 11), Base: &models.AgentAttribute{Attack: 1000, CriticalRate: .99, CriticalDamage: 1}})
		if err != nil {
			t.Fatal(err)
		}
		for slot := 1; slot <= 4; slot++ {
			d := makeDisc(slot, name)
			d.Set = wood
			if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d, Distinct: true}); err != nil {
				t.Fatal(err)
			}
		}
	}
	run := func(who, scene, source string, want float64, overrides map[string]float64) Result {
		t.Helper()
		in := AnalysisInput{Agent: who, Scenario: scene, SetTriggers: overrides}
		if who == seed {
			in.Team = []Support{{Name: other, Mode: "imported"}}
			in.ReferenceRotation = "双强攻速切"
		}
		r, err := s.Analyze(ctx, in, false)
		if err != nil {
			t.Fatal(err)
		}
		value, recorded := r.AppliedSetTriggers[wood]
		basis := r.SetTriggerBasis[wood]
		if !recorded || value != want || basis.Source != source || (basis.Reason == "" && source != "input") {
			t.Fatalf("%s/%s expected %v %s, got %v %+v", who, scene, want, source, r.AppliedSetTriggers, basis)
		}
		if (source == "unknown") != strings.Contains(strings.Join(r.Warnings, " "), "触发效果尚未估算") {
			t.Fatal(r.Warnings)
		}
		return r
	}
	project := run(seed, "速切", "preset", 2, nil)
	zero := run(seed, "速切", "input", 0, map[string]float64{wood: 0})
	closeTo(t, project.Baseline.Score/zero.Baseline.Score, 1.18)
	run(other, "速切", "generic", 1, nil)
	key := EquipmentTriggerKey{Agent: seed, Scenario: "速切", Set: wood}
	save := func(source string, value float64) {
		t.Helper()
		if _, err := s.SaveEquipmentTrigger(ctx, EquipmentTriggerSetting{key, models.TriggerEstimate{Value: &value, Reason: "本段出招覆盖"}, source}); err != nil {
			t.Fatal(err)
		}
	}
	save("agent", 1.25)
	run(seed, " 速切 ", "agent", 1.25, nil)
	save("user", 0)
	save("agent", 1.5)
	run(seed, "速切", "user", 0, nil)
	run(seed, "速切", "input", 1, map[string]float64{wood: 1})
	run(other, "速切", "generic", 1, nil)
	run(seed, "另一个场景", "preset", 2, nil)
	_, err := s.Store.SaveWeights(ctx, Weights{Agent: seed, Scenario: "另一个场景", Source: "user", Shares: map[string]float64{"ultimate": 1}, Reason: "仅终结技"})
	if err != nil {
		t.Fatal(err)
	}
	run(seed, "另一个场景", "generic", 1, nil)
	if err := s.ResetEquipmentTrigger(ctx, key, "user"); err != nil {
		t.Fatal(err)
	}
	run(seed, "速切", "agent", 1.5, nil)
	ws, err := s.Workspace(ctx)
	if err != nil || len(ws.TriggerSettings) == 0 || ws.TriggerSettings[0].EquipmentTriggerKey != key || ws.TriggerSettings[0].Source != "agent" {
		t.Fatalf("workspace settings: %v %+v", err, ws.TriggerSettings)
	}
	history, err := s.Store.Report(ctx, project.ReportID)
	if err != nil || history.Result.SetTriggerBasis[wood].Source != "preset" || history.Result.AppliedSetTriggers[wood] != 2 {
		t.Fatalf("historical assumptions changed: %v %+v", err, history.Result)
	}
	if _, err := s.SaveEquipmentTrigger(ctx, EquipmentTriggerSetting{EquipmentTriggerKey: key, Source: "user", TriggerEstimate: models.TriggerEstimate{Reason: "缺数值"}}); err == nil {
		t.Fatal("missing value treated as an explicit zero")
	}
	if _, err := s.SaveEquipmentTrigger(ctx, EquipmentTriggerSetting{key, models.TriggerEstimate{Value: new(float64)}, "user"}); err == nil {
		t.Fatal("accepted estimate without evidence")
	}
	dawn, _ := s.Catalog.Sets.GetInfo("拂晓生花")
	v, b := resolveTrigger(dawn.Name, dawn.FourTrigger, "armorer", "fire", project.Weights, ws.TriggerSettings, map[string]float64{dawn.Name: 1})
	if v != 0 || b.Source != "ineligible" {
		t.Fatal("override bypassed the set's wearer requirement")
	}
}

func TestSeedMoveMultipliersAndTheoreticalSets(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	const name = "「席德」"
	actor := Agent{Name: name, Rank: 1, Specialty: "attack", Element: "electric",
		Engine: "机巧心种", EngineRank: 1, EngineLevel: 60, Skills: []Skill{{Kind: "core_skill", Level: 7}},
		Base: &models.AgentAttribute{Attack: 1000, CriticalRate: .75, CriticalDamage: 1}}
	ally := Agent{Name: "测试正兵", Specialty: "attack", Base: &models.AgentAttribute{Attack: 1000}}
	for _, a := range []Agent{actor, ally} {
		if _, err := s.Store.SaveAgent(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	for slot := 1; slot <= 6; slot++ {
		d := makeDisc(slot, name)
		d.Set = "拂晓生花"
		if slot > 4 {
			d.Set = "折枝剑歌"
		}
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d}); err != nil {
			t.Fatal(err)
		}
	}
	in := AnalysisInput{Agent: name, Team: []Support{{Name: ally.Name, Mode: "imported"}},
		FourPieceSets: []string{"拂晓生花", "啄木鸟电音", "河豚电音"}, TwoPieceSets: []string{"折枝剑歌"},
		SetTriggers: map[string]float64{"拂晓生花": 1, "河豚电音": 1, "啄木鸟电音": 2}}
	fullStacks := 2
	in.EngineStacks = &fullStacks
	for _, move := range []string{"basic", "basic.slaughter", "basic.downfall", "special", "ultimate"} {
		t.Run(move, func(t *testing.T) {
			_, err := s.Store.SaveWeights(ctx, Weights{Agent: name, Source: "user", Shares: map[string]float64{move: 1}, Reason: "单招校验"})
			if err != nil {
				t.Fatal(err)
			}
			r, err := s.Analyze(ctx, in, true)
			if err != nil {
				t.Fatal(err)
			}
			// Flat core ATK is added after any in-combat percentage ATK.
			panelATK := float64(1000 + 75 + 713 + 316)
			criticalDMG := 1.0 + .288 + .16 + .30
			if move == "basic.downfall" {
				criticalDMG += .30
			}
			bonus, resistance, ignore := .25+.25, 1.0, 0.0
			if move != "special" {
				ignore = .20
			}
			if move == "basic.slaughter" || move == "basic.downfall" || move == "ultimate" {
				bonus += .30
				resistance += .25
			}
			for _, p := range r.SetComparisons {
				if p.SameStatsScore == nil {
					t.Fatalf("missing same-stat score for %s", p.FourPiece)
				}
				atk, dmg, pen := panelATK+1000, bonus, 0.0
				switch p.FourPiece {
				case "拂晓生花":
					if move != "special" && move != "ultimate" {
						dmg += .55
					}
					if p.BestScore == nil {
						t.Fatal("worn combination missing")
					}
					closeTo(t, *p.BestScore, r.Baseline.Score)
				case "河豚电音":
					atk += panelATK * .15
					pen = .08
					if move == "ultimate" {
						dmg += .20
					}
				case "啄木鸟电音":
					atk += panelATK * .18
				}
				defense := 1 / (1 + 1.2*(1-pen)*(1-ignore))
				want := atk * (1 + criticalDMG) * (1 + dmg) * resistance * defense
				closeTo(t, *p.SameStatsScore, want)
				if p.FourPiece != "拂晓生花" && (p.BestScore != nil || p.Evaluated != 0) {
					t.Fatal("hypothetical set appeared in physical inventory results")
				}
			}
			closeTo(t, r.Baseline.Panel.CriticalRate, .99)
			closeTo(t, r.Baseline.Combat.CriticalRate, 1)
			closeTo(t, r.Baseline.MoveShares[move], 1)
		})
	}
	// Without a second Attack agent only the personal engine and M1 effects remain.
	in.Team = nil
	n := 0
	in.EngineStacks = &n
	in.SetTriggers["拂晓生花"] = 0
	_, err := s.Store.SaveWeights(ctx, Weights{Agent: name, Source: "user", Shares: map[string]float64{"basic.downfall": .6, "special": .4}, Reason: "混合循环"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Analyze(ctx, in, false)
	if err != nil {
		t.Fatal(err)
	}
	const withoutAllyATK = 1000.0 + 75 + 713 + 316
	const withoutAllyCD = 1.0 + .288 + .16
	closeTo(t, r.Baseline.Score, withoutAllyATK/2.2*(.6*(1+withoutAllyCD+.30)*1.35+.4*(1+withoutAllyCD)))
	closeTo(t, r.Baseline.MoveShares["basic.downfall"], withoutAllyATK/2.2*.6*(1+withoutAllyCD+.30)*1.35/r.Baseline.Score)
	n = 1
	r, err = s.Analyze(ctx, in, false)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, r.Baseline.Score, withoutAllyATK/2.2*(.6*(1+withoutAllyCD+.30)*1.475+.4*(1+withoutAllyCD)*1.125))
	n = 3
	if _, err := s.Analyze(ctx, in, false); err == nil {
		t.Fatal("accepted impossible engine stacks")
	}
}
