package lab

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"zzz_helper/modules/zzz/models"
)

func TestRotationPresetInWorkspaceAndCombat(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	const agent = "挽昼"
	_, err := s.Store.SaveAgent(ctx, Agent{Name: agent, Specialty: models.SpecialtyArmorer, Skills: rotationTestSkills(12, 12, 12), Base: &models.AgentAttribute{Defense: 1000, SharpCritDamage: 1.5}})
	if err != nil {
		t.Fatal(err)
	}
	saveAgent(t, s, "未建模")
	for slot := 1; slot <= 6; slot++ {
		disc := makeDisc(slot, agent)
		disc.Set = "星之碑"
		if slot <= 2 {
			disc.Set = "拂晓生花"
		}
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: disc}); err != nil {
			t.Fatal(err)
		}
	}
	run := func(scenario, source string, share float64, optimize bool) Result {
		t.Helper()
		ws, err := s.Workspace(ctx)
		if err != nil {
			t.Fatal(err)
		}
		config, err := resolveWeights(ws.Weights, AnalysisInput{Agent: agent, Scenario: scenario}, false)
		if err != nil || config.Scenario != scenarioName(scenario) || config.Source != source || config.Reason == "" {
			t.Fatalf("workspace returned %+v", config)
		}
		closeTo(t, config.Shares["basic"], share)
		result, err := s.Analyze(ctx, AnalysisInput{Agent: agent, Scenario: scenario, Slots: []int{1, 2}}, optimize)
		if err != nil {
			t.Fatal(err)
		}
		if result.Weights.Source != source || result.Weights.Reason != config.Reason {
			t.Fatalf("report returned %+v", result.Weights)
		}
		closeTo(t, result.Weights.Shares["basic"], share)
		closeTo(t, result.Baseline.Combat.CommonDamageBonus, .15*share)
		if optimize {
			if result.Alternative == nil {
				t.Fatal("expected a recommended build")
			}
			closeTo(t, result.Alternative.Combat.CommonDamageBonus, .15*share)
		}
		return result
	}
	const scenario = "双终结爆发"
	const basicShare = 1961.8 / (1961.8 + 1924 + 2835.3 + 2307.6)
	first := run(scenario, "preset", basicShare, false)
	save := func(source string, basic float64) {
		t.Helper()
		_, err := s.Store.SaveWeights(ctx, Weights{Agent: agent, Scenario: scenario, Source: source,
			Shares: map[string]float64{"basic": basic, "special": 1 - basic}, Reason: "本场循环"})
		if err != nil {
			t.Fatal(err)
		}
	}
	save("agent", .4)
	run(scenario, "agent", .4, false)
	save("user", .6)
	save("agent", .3)
	run(scenario, "user", .6, true)
	run("其他场景", "default", 0, false)
	history, err := s.Store.Report(ctx, first.ReportID)
	if err != nil || history.Result.Weights.Source != "preset" {
		t.Fatalf("historical preset: %v, %+v", err, history.Result)
	}
	closeTo(t, history.Result.Weights.Shares["basic"], basicShare)
	for _, source := range []string{"user", "agent"} {
		if err := s.Store.ResetWeights(ctx, agent, scenario, source); err != nil {
			t.Fatal(err)
		}
		if source == "user" {
			run(scenario, "agent", .3, false)
		}
	}
	again := run("  "+scenario+" ", "preset", basicShare, true)
	closeTo(t, first.Baseline.Score, again.Baseline.Score)
	ws, err := s.Workspace(ctx)
	if err != nil || len(ws.Weights) != 1 || ws.Weights[0].Scenario != "" {
		t.Fatalf("catalog preset and saved overrides: %v %+v", err, ws.Weights)
	}
	unknown, err := resolveWeights(ws.Weights, AnalysisInput{Agent: "未建模"}, false)
	if err != nil || unknown.Source != "default" || unknown.Shares["other"] != 1 {
		t.Fatalf("unmodeled agent inherited another agent's preset: %+v", unknown)
	}
}

func rotationTestSkills(basic, special, ultimate int) []Skill {
	return []Skill{{Kind: "basic_attack", Level: basic}, {Kind: "special_attack", Level: special}, {Kind: "chain_attack", Level: ultimate}}
}

func TestSeedActionCoefficientsAndEligibility(t *testing.T) {
	const agent = "「席德」"
	catalog := testLab(t).Catalog
	info, err := catalog.Agents.GetInfo(agent)
	if err != nil {
		t.Fatal(err)
	}
	a := Agent{Name: agent, Rank: 1, Skills: rotationTestSkills(12, 11, 11)}
	in := AnalysisInput{Agent: agent}
	check := func(ally bool, source string) Weights {
		t.Helper()
		w, err := resolveWeights([]Weights{referenceWeights(a, info.Rotation)}, in, ally)
		if err != nil || w.Source != source || w.Reason == "" {
			t.Fatalf("source=%s got %+v, err=%v", source, w, err)
		}
		return w
	}
	for _, sample := range []struct {
		level        int
		heavy, crash float64
	}{{12, 333.8, 1057.4 + 1979.4}, {1, 166.6, 528.3 + 989.4}, {16, 394.6, 1249.8 + 2339.4}} {
		a.Skills[0].Level = sample.level
		w := check(true, "preset")
		total := 2*sample.heavy + 3*sample.crash + 2*1305.4 + 6204.7
		closeTo(t, w.Shares["basic.slaughter"], 2*sample.heavy/total)
		closeTo(t, w.Shares["basic.downfall"], 3*sample.crash/total)
	}
	check(false, "default")
	in.Scenario = "自定义手法"
	check(true, "default")
	in.ReferenceRotation = info.Rotation.Name
	check(true, "preset")
	a.Skills[0].Level = 0
	check(true, "default")
	a.Skills[0].Level = 12
	a.Rank = 2
	check(true, "default")
	in.ReferenceRotation = "none"
	a.Rank = 0
	check(true, "default")
	in.MoveShares = map[string]float64{"basic.downfall": 0, "ultimate": 1}
	w := check(false, "input")
	if w.Shares["ultimate"] != 1 {
		t.Fatal(w)
	}
	in.MoveShares["ultimate"] = .9
	if _, err := resolveWeights(nil, in, false); err == nil {
		t.Fatal("accepted unnormalized per-run weights")
	}
}

func TestRejectInvalidCatalogRotations(t *testing.T) {
	for _, preset := range []string{
		"{shares: {basic: 0.6}, reason: incomplete}",
		"{shares: {typo: 1}, reason: unknown}",
		"{shares: {basic: 1.2, other: -0.2}, reason: invalid}",
		"{shares: {basic: 1}}",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "agents.yml"), []byte("- name: test\n  rotation: "+preset+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadCatalog(dir); err == nil {
			t.Errorf("accepted invalid rotation %s", preset)
		}
	}
}
