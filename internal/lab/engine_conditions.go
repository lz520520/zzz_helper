package lab

import (
	"fmt"
	"math"
	"slices"

	"zzz_helper/modules/zzz/models"
)

type engineBonus struct {
	models.EngineBonus
	attributes models.AgentAttribute
	key, label string
	strength   float64
}

// Resolve the wearer's conditions once per scenario. Recipients and move
// families are filtered separately from the wearer's own specialty/element.
func engineBonuses(entry *models.WeaponEngineInfo, rank int, wearer, specialty, element, recipient string, w Weights, settings []EquipmentTriggerSetting, overrides map[string]float64, toggle, teamOnly bool) ([]engineBonus, []TriggerPreview, error) {
	var buffs []engineBonus
	var previews []TriggerPreview
	known := map[string]bool{}
	if entry != nil {
		for _, c := range entry.Conditions {
			key := entry.Name + "/" + c.Key
			value := 1.0
			eligible := entry.Specialty == specialty && c.Eligible(wearer, element)
			if c.Max > 0 {
				known[key] = true
				given, ok := overrides[key]
				if !ok && toggle && c.Toggle {
					given, ok = c.Max, true
				}
				if ok && (math.IsNaN(given) || given < 0 || given > c.Max || c.Discrete && given != math.Trunc(given)) {
					return nil, nil, fmt.Errorf("%s 的触发值须在 0 和 %g 之间，并符合层数要求", key, c.Max)
				}
				estimate, basis := resolveEquipmentTrigger(EquipmentTriggerKey{Engine: key}, w, settings, c.Default, given, ok)
				if !eligible {
					estimate, basis = 0, TriggerBasis{"ineligible", "当前佩戴者不满足音擎的特性、元素或指定角色条件"}
				}
				value = estimate
				if !teamOnly || slices.ContainsFunc(c.Bonuses, func(b models.EngineBonus) bool { return b.Team }) {
					previews = append(previews, TriggerPreview{TriggerBasis: basis, Name: key, Label: c.Label, Max: c.Max, Value: value, Discrete: c.Discrete, Specialty: entry.Specialty})
				}
			}
			if !eligible || value == 0 {
				continue
			}
			for i, b := range c.Bonuses {
				if b.Panel || teamOnly && !b.Team || len(b.Elements) > 0 && !slices.Contains(b.Elements, recipient) {
					continue
				}
				attr, strength := b.Amount(rank, value)
				if strength > 0 {
					buffs = append(buffs, engineBonus{b, attr, fmt.Sprintf("%s/%d", key, i), c.Label, strength})
				}
			}
		}
	}
	for key := range overrides {
		if !known[key] {
			return nil, nil, fmt.Errorf("当前佩戴的音擎没有条件 %s", key)
		}
	}
	return buffs, previews, nil
}
