package models

import (
	"fmt"
	"math"
	"slices"
)

// Rates are percentages of the original anomaly or stored strength, indexed by
// core enhancement. These events do not use direct attack skill multipliers.
type ReactionEventRule struct {
	Name              string               `yaml:"name"`
	Basis             string               `yaml:"basis"`
	Trigger           string               `yaml:"trigger"`
	Reaction          string               `yaml:"reaction,omitempty"`
	MinRank           int                  `yaml:"min_rank,omitempty"`
	DoubleAtRank      int                  `yaml:"double_at_rank,omitempty"`
	Rates             map[string][]float64 `yaml:"rates"`
	Input             string               `yaml:"input,omitempty"`
	FlareTechnique    string               `yaml:"flare_technique,omitempty"`
	PolarityTechnique string               `yaml:"polarity_technique,omitempty"`
	Party             []string             `yaml:"party_any,omitempty"`
	RankAdd           map[int]float64      `yaml:"rank_add,omitempty"`
	RankScale         map[int]float64      `yaml:"rank_scale,omitempty"`
	StunScale         float64              `yaml:"stun_scale,omitempty"`
	TripleAnomalyAdd  float64              `yaml:"triple_anomaly_add,omitempty"`
}

func (a AgentInfo) ValidateReactionEvents() error {
	seen := map[string]bool{}
	for _, r := range a.ReactionEvents {
		if r.Name == "" || seen[r.Name] || r.Basis == "" || r.Trigger == "" || len(r.Rates) == 0 ||
			!slices.Contains([]string{"", "initial_am_per_10", "combat_ap_per_10", "combat_ap", "flare"}, r.Input) {
			return fmt.Errorf("%s 的异常事件规则 %q 不完整或重复", a.Name, r.Name)
		}
		seen[r.Name] = true
		if !slices.Contains([]string{"", "abloom", "elemental"}, r.Reaction) || r.MinRank < 0 || r.MinRank > 6 || r.DoubleAtRank < 0 || r.DoubleAtRank > 6 {
			return fmt.Errorf("%s 的 %s 事件类别或影画无效", a.Name, r.Name)
		}
		for key, values := range r.Rates {
			if !slices.Contains([]string{"original", "stored", "ether", "electric", "fire", "physical", "ice", "wind"}, key) ||
				(len(values) != 1 && len(values) != 7) || slices.ContainsFunc(values, func(x float64) bool { return x < 0 || math.IsNaN(x) || math.IsInf(x, 0) }) {
				return fmt.Errorf("%s 的 %s 缺少 %s 核心等级倍率", a.Name, r.Name, key)
			}
		}
		for _, ranks := range []map[int]float64{r.RankAdd, r.RankScale} {
			for threshold, val := range ranks {
				if threshold < 1 || threshold > 6 || val <= 0 {
					return fmt.Errorf("%s 的 %s 影画档位无效", a.Name, r.Name)
				}
			}
		}
		if r.Input == "flare" {
			_, row := a.TechniqueRow(r.FlareTechnique, "合计")
			if row == nil || len(row.Flare) != 16 || slices.Contains(row.Flare, nil) {
				return fmt.Errorf("%s 的 %s 缺少逐级耀变系数", a.Name, r.Name)
			}
		}
		if r.PolarityTechnique != "" {
			_, row := a.TechniqueRow(r.PolarityTechnique, "额外附加")
			if r.Reaction != "" || row == nil || len(row.Polarity) != 16 || slices.Contains(row.Polarity, nil) {
				return fmt.Errorf("%s 的 %s 缺少独立的极性紊乱附伤倍率", a.Name, r.Name)
			}
		}
	}
	return nil
}
