package models

import (
	"fmt"
	"math"
	"slices"
)

// A mark stores part of final damage already dealt to one target. Discharge
// uses the stored amount without applying attack, crit or mitigation again.
type StoredDamageRule struct {
	Window           string   `yaml:"window"`
	Marking          []string `yaml:"marking"`
	Discharge        []string `yaml:"discharge"`
	MarkedRate       float64  `yaml:"marked_rate"`
	RuinRate         float64  `yaml:"ruin_rate"`
	RuinStage        string   `yaml:"ruin_stage"`
	ExpansionRank    int      `yaml:"expansion_rank"`
	OtherRate        float64  `yaml:"other_rate"`
	AccumulationBuff float64  `yaml:"accumulation_buff"`
	FirstWindow      string   `yaml:"first_window"`
	Prepare          string   `yaml:"prepare"`
	FirstBoost       float64  `yaml:"first_boost"`
	FirstRank        int      `yaml:"first_rank"`
	EchoTechnique    string   `yaml:"echo_technique"`
	EchoRate         float64  `yaml:"echo_rate"`
	EchoRank         int      `yaml:"echo_rank"`
}

func (a AgentInfo) validateStoredDamage(windows map[string]CombatWindow) error {
	r := a.StoredDamage
	if r == nil {
		return nil
	}
	if windows[r.Window].Key == "" || windows[r.FirstWindow].Key == "" || len(r.Discharge) == 0 ||
		!slices.Contains(r.Marking, r.Prepare) || !slices.Contains(r.Discharge, r.EchoTechnique) ||
		r.ExpansionRank < 1 || r.FirstRank < r.ExpansionRank || r.EchoRank < r.FirstRank || r.EchoRank > 6 ||
		!slices.ContainsFunc(a.Techniques, func(t SkillTechnique) bool {
			return slices.ContainsFunc(t.Rows, func(row SkillRateRow) bool { return row.Name == r.RuinStage })
		}) {
		return fmt.Errorf("%s 的伤害积攒或释放条件无效", a.Name)
	}
	for _, rate := range []float64{r.MarkedRate, r.RuinRate, r.OtherRate, r.AccumulationBuff, r.FirstBoost, r.EchoRate} {
		if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
			return fmt.Errorf("%s 的积攒倍率无效", a.Name)
		}
	}
	for _, name := range slices.Concat(r.Marking, r.Discharge) {
		if !slices.ContainsFunc(a.Techniques, func(t SkillTechnique) bool { return t.Name == name }) {
			return fmt.Errorf("%s 的积攒规则引用了未知招式 %s", a.Name, name)
		}
	}
	return nil
}
