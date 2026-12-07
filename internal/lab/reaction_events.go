package lab

import (
	"slices"

	"zzz_helper/modules/zzz/models"
)

// Percent is relative to the stated anomaly source. A teammate's historical
// anomaly strength cannot be reconstructed from the active agent's panel.
type ReactionEvent struct {
	Name           string             `json:"name"`
	Basis          string             `json:"basis"`
	Trigger        string             `json:"trigger"`
	Percent        map[string]float64 `json:"percent"`
	Count          int                `json:"count"`
	Reaction       string             `json:"reaction,omitempty"`
	BaseAdditional *float64           `json:"baseAdditional,omitempty" jsonschema:"AP-scaled addition before mitigation, separate from the percentage of the original disorder"`
}

type reactionEvent struct {
	rule     *models.ReactionEventRule
	core     int
	count    int
	add      float64
	scale    float64
	skill    float64
	polarity *float64
}

func resolveReactionEvents(info models.AgentInfo, a Agent, party []Agent, stunned bool) []reactionEvent {
	var events []reactionEvent
	for i := range info.ReactionEvents {
		rule := &info.ReactionEvents[i]
		if a.Rank < rule.MinRank || !partyEligible(a, party, rule.Party) {
			continue
		}
		e := reactionEvent{rule: rule, core: coreEnhancement(a), count: 1, scale: 1}
		for rank := 1; rank <= a.Rank; rank++ {
			e.add += rule.RankAdd[rank]
			if mult := rule.RankScale[rank]; mult != 0 {
				e.scale *= mult
			}
		}
		if rule.TripleAnomalyAdd != 0 && len(party) == 3 && !slices.ContainsFunc(party, func(m Agent) bool { return m.Specialty != models.SpecialtyAnomaly }) {
			e.add += rule.TripleAnomalyAdd
		}
		if stunned && rule.StunScale != 0 {
			e.scale *= rule.StunScale
		}
		if rule.DoubleAtRank != 0 && a.Rank >= rule.DoubleAtRank {
			e.count = 2
		}
		if rule.FlareTechnique != "" {
			tech, row := info.TechniqueRow(rule.FlareTechnique, "合计")
			field := models.SkillRateAt(row.Flare, activeSkillLevels(a)[tech.Skill])
			if field == nil {
				continue
			}
			e.skill = *field
		}
		if rule.PolarityTechnique != "" {
			tech, row := info.TechniqueRow(rule.PolarityTechnique, "额外附加")
			e.polarity = models.SkillRateAt(row.Polarity, activeSkillLevels(a)[tech.Skill])
			if e.polarity == nil {
				continue
			}
		}
		events = append(events, e)
	}
	return events
}

func (e reactionEvent) percent(values []float64, build *Build) float64 {
	rate := values[min(e.core, len(values)-1)]
	switch e.rule.Input {
	case "initial_am_per_10":
		rate *= build.Panel.AnomalyMastery / 10
	case "combat_ap_per_10":
		rate *= build.Combat.AnomalyProficiency / 10
	case "combat_ap":
		rate *= build.Combat.AnomalyProficiency
	case "flare":
		rate = e.skill * (1 + build.Combat.AnomalyProficiency*rate/100)
	}
	return (rate + e.add) * e.scale
}

func (e reactionEvent) view(build *Build) ReactionEvent {
	r := e.rule
	result := ReactionEvent{Name: r.Name, Trigger: r.Trigger, Basis: r.Basis, Count: e.count, Reaction: r.Reaction, Percent: map[string]float64{}}
	if e.polarity != nil {
		amount := *e.polarity / 100 * build.Combat.AnomalyProficiency
		result.BaseAdditional = &amount
	}
	for element, values := range r.Rates {
		result.Percent[element] = e.percent(values, build)
	}
	return result
}
