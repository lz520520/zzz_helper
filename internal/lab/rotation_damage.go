package lab

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"zzz_helper/modules/zzz/calc"
	"zzz_helper/modules/zzz/models"
)

type moveSetBonus struct {
	set     string
	pieces  int
	bonus   float64
	trigger string
}

type weightedMove struct {
	name  string
	share float64
	buff  models.AgentAttribute
	sets  []moveSetBonus
}

func matchesMove(move string, targets []string, aftershock bool) bool {
	family, _, _ := strings.Cut(move, ".")
	return slices.Contains(targets, "*") || slices.Contains(targets, move) || slices.Contains(targets, family) ||
		aftershock && slices.Contains(targets, "follow_up")
}

func (e *evaluator) prepareRotation(in AnalysisInput, engine *models.WeaponEngineInfo, settings []EquipmentTriggerSetting) error {
	e.triggers = map[string]float64{}
	e.triggerBasis = map[string]TriggerBasis{}
	e.triggerAttrs = map[string]models.AgentAttribute{}
	e.triggerThresholds = map[string][]models.PanelBonus{}
	for _, set := range e.sets {
		var attr models.AgentAttribute
		for key, t := range set.Triggers() {
			if value, ok := in.SetTriggers[key]; ok && (math.IsNaN(value) || value < 0 || value > t.Max) {
				return fmt.Errorf("%s 的触发值须在 0 和 %g 之间", key, t.Max)
			}
			value, basis := resolveTrigger(key, t, e.wearerSpecialty, e.param.Attribute, e.weights, settings, in.SetTriggers)
			// A manual stack estimate replaces the preset timing. At an
			// intermediate mean we cannot infer how many hits had full stacks.
			if t.AtMaxStacks && (basis.Source == "preset" || basis.Source == "generic" || basis.Source == "unknown") {
				main := e.triggerBasis[set.Name]
				if main.Source == "input" || main.Source == "user" || main.Source == "agent" {
					switch e.triggers[set.Name] {
					case 0:
						value, basis = 0, main
					case set.FourTrigger.Max:
						value, basis = 1, main
					default:
						value, basis = 0, TriggerBasis{"unknown", "已调整平均层数，需另填满层覆盖率"}
					}
				}
			}
			e.triggers[key], e.triggerBasis[key] = value, basis
			prior := 0.0
			if t.Team {
				prior = e.team.setTriggerStrength[key]
			}
			amount := max(0, value-prior)
			attr.Add(t.Attributes(amount, e.param.Attribute))
			if t.WearerCritThreshold > 0 {
				extra := max(0, 2*value-prior) - amount
				if extra > 0 {
					e.triggerThresholds[set.Name] = append(e.triggerThresholds[set.Name], models.PanelBonus{Stat: "combat_critical_rate", Minimum: t.WearerCritThreshold, Bonus: t.Attributes(extra, e.param.Attribute)})
				}
			}
		}
		if attr != (models.AgentAttribute{}) {
			e.triggerAttrs[set.Name] = attr
		}
	}
	for name := range in.SetTriggers {
		if _, ok := e.triggers[name]; !ok {
			return fmt.Errorf("套装「%s」没有可配置的触发条件", name)
		}
	}
	effects := e.param.AgentInfo.MoveEffects
	recipient := e.param.Attribute
	if in.hitElement != "" {
		recipient = in.hitElement
	}
	bonuses, conditions, err := engineBonuses(engine, e.param.WeaponEngine.Level, e.param.AgentInfo.Name, e.wearerSpecialty, e.param.Attribute, recipient, e.weights, settings, in.EngineConditions, false, false)
	if err != nil {
		return err
	}
	e.engineConditions = conditions
	effects = slices.Clone(effects)
	for _, effect := range e.teamEffects {
		if len(effect.Moves) > 0 {
			effects = append(effects, models.MoveEffect{Moves: effect.Moves, InGame: effect.Buff})
		}
	}
	for _, bonus := range bonuses {
		attr := bonus.attributes
		if prior, exists := e.team.engineEffects[bonus.key]; exists && bonus.Unique {
			if prior.strength >= bonus.strength {
				continue
			}
			// The teammate's weaker copy is already present in the combat panel.
			attr.Add(prior.Buff.Scaled(-1))
		}
		switch {
		case bonus.MinAP > 0:
			e.param.WeaponEngine.Thresholds = append(e.param.WeaponEngine.Thresholds, models.PanelBonus{Stat: "combat_anomaly_proficiency", Minimum: bonus.MinAP, Bonus: attr})
		case len(bonus.Moves) > 0:
			effects = append(effects, models.MoveEffect{Moves: bonus.Moves, InGame: attr})
		default:
			e.param.WeaponEngine.InGame.Add(attr)
		}
	}
	if rule := e.param.WeaponEngine.Stacks; rule != nil {
		var value float64
		if in.EngineStacks != nil {
			value = float64(*in.EngineStacks)
		}
		estimate, basis := resolveEquipmentTrigger(EquipmentTriggerKey{Engine: engine.Name}, e.weights, settings, engine.StackDefault, value, in.EngineStacks != nil)
		n := int(estimate)
		if n < 0 || n > rule.Limit {
			return fmt.Errorf("音擎层数须在 0 和 %d 之间", rule.Limit)
		}
		e.engineStacks = &n
		e.engineBasis = &basis
		for range n {
			e.param.WeaponEngine.InGame.Add(rule.PerStack)
		}
		if n == rule.Limit {
			effects = append(slices.Clone(effects), rule.AtMax...)
		}
	} else if in.EngineStacks != nil {
		return fmt.Errorf("当前音擎没有可调整的层数")
	}
	for _, move := range slices.Concat(Moves, moveVariants[in.Agent]) {
		weight := e.weights.Shares[move]
		if weight <= 0 {
			continue
		}
		m := weightedMove{name: move, share: weight}
		applies := func(moves []string) bool { return matchesMove(move, moves, e.param.Aftershock) }
		for _, f := range effects {
			if e.param.AgentInfo.Star >= f.MinRank && (!f.AttackAlly || e.team.attackAlly) && applies(f.Moves) {
				m.buff.Add(f.InGame)
				e.moveEffects = true
			}
		}
		for _, set := range e.sets {
			for _, f := range set.Scoped {
				if applies(f.Moves) {
					m.sets = append(m.sets, moveSetBonus{set: set.Name, pieces: f.Pieces, bonus: f.Bonus})
				}
			}
			for key, t := range set.Triggers() {
				if t.Bonus != 0 && applies(t.Moves) {
					m.sets = append(m.sets, moveSetBonus{set: set.Name, pieces: 4, bonus: t.Bonus, trigger: key})
				}
			}
		}
		e.moves = append(e.moves, m)
	}
	return nil
}

func (m weightedMove) setBonus(counts map[string]int, triggers map[string]float64) float64 {
	var bonus float64
	for _, f := range m.sets {
		if counts[f.set] >= f.pieces {
			value := f.bonus
			if f.trigger != "" {
				value *= triggers[f.trigger]
			}
			bonus += value
		}
	}
	return bonus
}

// Keep the physical slots and every roll fixed. The virtual set names never
// enter the inventory or qualify a combination for the optimizer.
func (e *evaluator) sameStatsScore(current [6]preparedDisc, pair setPair) (*float64, error) {
	four, err := e.sets.GetInfo(pair.four)
	if err != nil || !modeledTier(four, 4) {
		return nil, nil
	}
	two, err := e.sets.GetInfo(pair.two)
	if err != nil || !modeledTier(two, 2) {
		return nil, nil
	}
	for i := range current {
		if current[i].id == "" {
			return nil, nil
		}
		current[i].stat.Name = pair.four
		if i >= 4 {
			current[i].stat.Name = pair.two
		}
	}
	b, err := e.run(current, models.DriverDiskStat{})
	if err != nil {
		return nil, err
	}
	return &b.Score, nil
}

// The mean uses capped hit rates and the same base weights as the rotation.
// The lowest raw rate determines how much sheet crit caps every included hit.
func (e *evaluator) rotationDamage(p models.DamageParam, shares map[string]float64, detail *Build) (*models.DamageCalcResult, float64, error) {
	// Pure additive damage bonuses are linear. Other move-specific multipliers
	// (critical damage, defense, resistance) must be multiplied on each hit first.
	var meanBonus float64
	for _, m := range e.moves {
		meanBonus += m.share * (m.setBonus(p.DriverDisks.SetMap, e.triggers) + m.buff.CommonDamageBonus)
	}
	panel := p
	panel.TestData.Attribute.InGame.CommonDamageBonus += meanBonus
	result, err := calc.DamageCalc(panel, nil)
	if err != nil {
		return nil, 0, err
	}
	if !e.moveEffects && shares == nil || len(e.moves) == 0 {
		return result, result.RawCriticalRate, nil
	}
	if shares != nil {
		detail.moveCrit = make(map[string]float64, len(e.moves))
	}
	minRawCrit := math.Inf(1)
	result.InGameAttr.CriticalRate = 0
	result.Output = 0
	for _, m := range e.moves {
		move := p
		move.HitMove = m.name
		move.TestData.Attribute.InGame.Add(m.buff)
		move.TestData.Attribute.InGame.CommonDamageBonus += m.setBonus(p.DriverDisks.SetMap, e.triggers)
		hit, err := calc.DamageCalc(move, nil)
		if err != nil {
			return nil, 0, err
		}
		minRawCrit = min(minRawCrit, hit.RawCriticalRate)
		result.InGameAttr.CriticalRate += m.share * hit.InGameAttr.CriticalRate
		contribution := m.share * hit.Output
		if detail.moveInputs != nil {
			detail.moveInputs[m.name] = hit.CombatEffectInput
		}
		result.Output += contribution
		if shares != nil {
			shares[m.name] = contribution
			detail.moveCrit[m.name] = hit.InGameAttr.CriticalRate
		}
	}
	if shares != nil && result.Output > 0 {
		for move, damage := range shares {
			shares[move] = damage / result.Output
		}
	}
	return result, minRawCrit, nil
}
