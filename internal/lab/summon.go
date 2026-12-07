package lab

import "zzz_helper/modules/zzz/models"

type SummonHit struct {
	Technique  string  `json:"technique"`
	Stage      string  `json:"stage"`
	Multiplier float64 `json:"multiplier"`
	BaseDamage float64 `json:"baseDamage" jsonschema:"damage before critical strikes, damage bonuses and enemy mitigation"`
}

type SummonPreview struct {
	Name        string      `json:"name"`
	Attack      float64     `json:"attack"`
	Impact      float64     `json:"impact"`
	Proficiency float64     `json:"proficiency"`
	CritRate    *float64    `json:"inheritedCritRate,omitempty"`
	CritDamage  *float64    `json:"inheritedCritDamage,omitempty"`
	Hits        []SummonHit `json:"hits"`
}

func (e *evaluator) summonPreview(build *Build) *SummonPreview {
	info := e.param.AgentInfo
	rule := info.Summon
	if rule == nil {
		return nil
	}
	owner := e.team.party[0]
	core := coreEnhancement(owner)
	attack := build.Combat.Attack
	for _, effect := range e.param.CombatEffects {
		if effect.Rule.Name == rule.AttackBuff {
			attack += effect.Amount(build.Panel) * (rule.BuffScale[core] - 1)
		}
	}
	out := &SummonPreview{Name: rule.Name, Attack: attack, Impact: build.Combat.Impact, Proficiency: build.Combat.AnomalyProficiency}
	if partyEligible(owner, e.team.party, rule.CritParty) {
		out.CritRate, out.CritDamage = &build.Combat.CriticalRate, &build.Combat.CriticalDamage
	}
	levels := activeSkillLevels(owner)
	for _, tech := range info.Techniques {
		if owner.Rank < tech.MinRank {
			continue
		}
		for _, row := range tech.Rows {
			if amount := models.SkillRateAt(row.Summon, levels[tech.Skill]); amount != nil {
				out.Hits = append(out.Hits, SummonHit{Technique: tech.Name, Stage: row.Name, Multiplier: *amount, BaseDamage: attack * (*amount) / 100})
			}
		}
	}
	return out
}
