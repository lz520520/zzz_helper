package models

import "slices"

// The companion inherits selected stats. Its attack buff uses the actual
// core level and should replace the owner's share of that same buff.
type SummonRule struct {
	Name       string    `yaml:"name"`
	AttackBuff string    `yaml:"attack_buff"`
	BuffScale  []float64 `yaml:"buff_scale"`
	CritParty  []string  `yaml:"crit_party"`
}

func (r SummonRule) Valid(effects []CombatEffect) bool {
	return r.Name != "" && len(r.BuffScale) == 7 && !slices.ContainsFunc(r.BuffScale, func(x float64) bool { return x < 1 }) &&
		len(r.CritParty) > 0 && slices.ContainsFunc(effects, func(e CombatEffect) bool { return e.Name == r.AttackBuff && e.Bonus.Attack == 1 })
}
