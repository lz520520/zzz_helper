package lab

import (
	"fmt"
	"maps"
	"slices"

	"zzz_helper/modules/zzz/calc"
	"zzz_helper/modules/zzz/models"
)

type TeamEffect struct {
	AboveInitialAttack *float64              `json:"aboveInitialAttack,omitempty" jsonschema:"only applies when this build's initial attack exceeds the other eligible attack agent's initial attack"`
	Reactions          []string              `json:"reactions,omitempty"`
	Moves              []string              `json:"moves,omitempty"`
	Name               string                `json:"name"`
	Condition          string                `json:"condition"`
	Buff               models.AgentAttribute `json:"buff"`
	uniqueKey          string
	strength           float64
}

type WindowState struct {
	Name      string `json:"name"`
	Reason    string `json:"reason"`
	Active    bool   `json:"active"`
	MaxStacks int    `json:"maxStacks,omitempty"`
	Stacks    int    `json:"stacks,omitempty"`
}

// The panel and steps used by a scaling effect, including a zero award.
type SupportPanelInput struct {
	reactions []string
	Name      string  `json:"name"`
	Stat      string  `json:"stat"`
	Value     float64 `json:"value"`
	Combat    bool    `json:"combat,omitempty"`
	Threshold float64 `json:"threshold,omitempty"`
	Step      float64 `json:"step,omitempty"`
	Units     float64 `json:"units"`
	MaxUnits  float64 `json:"maxUnits,omitempty"`
}

func combatWindows(info models.AgentInfo, rank int, overrides map[string]bool, stacks map[string]int) (map[string]int, []WindowState, error) {
	states := map[string]int{}
	stackable := map[string]bool{}
	var view []WindowState
	for _, w := range info.CombatWindows {
		active, explicitWindow := overrides[w.Key]
		if !explicitWindow {
			active = w.Default
		}
		count := 1
		if w.MaxStacks > 0 {
			stackable[w.Key] = true
			count = w.DefaultStacks
			if supplied, ok := stacks[w.Key]; ok {
				count = supplied
				if !explicitWindow {
					active = count > 0
				}
			}
			if count < 0 || count > w.MaxStacks {
				return nil, nil, fmt.Errorf("%s 须为 0 至 %d 层", w.Key, w.MaxStacks)
			}
		}
		states[w.Key] = 0
		if active && rank >= w.MinRank {
			states[w.Key] = count
		}
		if rank >= w.MinRank {
			view = append(view, WindowState{Name: w.Key, Reason: w.Reason, Active: active, MaxStacks: w.MaxStacks, Stacks: count})
		}
	}
	for key := range stacks {
		if !stackable[key] {
			return nil, nil, fmt.Errorf("%s 没有可叠层的角色状态「%s」", info.Name, key)
		}
	}
	for key := range overrides {
		if _, ok := states[key]; !ok {
			return nil, nil, fmt.Errorf("%s 没有战斗条件「%s」", info.Name, key)
		}
	}
	return states, view, nil
}

// Only expose steps that this party can activate. A manual switch or stack
// count takes precedence for the whole sequence, including explicit zero.
func (w Weights) activeWindowSteps(in AnalysisInput, windows []WindowState, info models.AgentInfo, party []Agent) map[string][]int {
	steps := maps.Clone(w.WindowSteps)
	maps.DeleteFunc(steps, func(name string, _ []int) bool {
		_, on := in.CombatWindows[name]
		_, stacks := in.CombatStacks[name]
		if on || stacks || !slices.ContainsFunc(windows, func(s WindowState) bool { return s.Name == name }) {
			return true
		}
		return !slices.ContainsFunc(info.CombatEffects, func(rule models.CombatEffect) bool {
			return (rule.Window == name || rule.StackWindow == name) && partyEligible(party[0], party, rule.Party)
		})
	})
	return steps
}

// A group shares its parent's maps until a step overrides them.
func (in *AnalysisInput) applyWindowStep(steps map[string][]int, windows []WindowState, step int) {
	if len(steps) == 0 {
		return
	}
	switches, stacks := make(map[string]bool), make(map[string]int)
	maps.Copy(switches, in.CombatWindows)
	maps.Copy(stacks, in.CombatStacks)
	for _, state := range windows {
		if levels, ok := steps[state.Name]; ok {
			n := levels[step-1]
			switches[state.Name] = n > 0
			if state.MaxStacks > 0 {
				stacks[state.Name] = n
			}
		}
	}
	in.CombatWindows, in.CombatStacks = switches, stacks
}

func skillAmount(a Agent, amount models.SkillAmount) (float64, error) {
	if amount.Skill == "" {
		return amount.Flat, nil
	}
	var skill Skill
	for _, s := range a.Skills {
		if s.Kind == amount.Skill {
			skill = s
			break
		}
	}
	level := skill.Level
	if level == 0 && a.Recorded == nil {
		level = 1
	}
	if amount.Skill == "potential" {
		level = 0
		if a.Potential != nil {
			level = *a.Potential
		}
	}
	if level >= 1 && level <= len(amount.Levels) {
		return amount.Levels[level-1], nil
	}
	return 0, fmt.Errorf("%s 的 %s 等级 %d 缺少可核验的效果数值", a.Name, amount.Skill, level)
}

func partyEligible(owner Agent, party []Agent, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, ally := range party {
		if ally.Name == owner.Name {
			continue
		}
		if slices.Contains(allowed, ally.Specialty) || slices.Contains(allowed, "same_element") && owner.Element != "" && ally.Element == owner.Element ||
			slices.Contains(allowed, "same_faction") && owner.Faction != "" && ally.Faction == owner.Faction {
			return true
		}
	}
	return false
}

func resolvedCombatEffects(a, recipient Agent, party []Agent, info models.AgentInfo, switches map[string]bool, stacks map[string]int, stunned bool) ([]models.ActiveCombatEffect, []WindowState, error) {
	states, view, err := combatWindows(info, a.Rank, switches, stacks)
	if err != nil {
		return nil, nil, err
	}
	var out []models.ActiveCombatEffect
	potential := agentPotential(a)
	for i := range info.CombatEffects {
		e := &info.CombatEffects[i]
		if e.PartyCount != "" {
			count := 0
			for _, ally := range party {
				if ally.Specialty == e.PartyCount {
					count++
				}
			}
			if count != e.PartySize {
				continue
			}
		}
		if potential < e.MinPotential || e.MaxPotential != nil && potential > *e.MaxPotential {
			continue
		}
		self := a.Name == recipient.Name
		if e.WindowStacks > states[e.Window] {
			continue
		}
		if e.Target == "self" && !self || e.Target == "others" && self || a.Rank < e.MinRank || e.MaxRank != nil && a.Rank > *e.MaxRank ||
			e.Window != "" && states[e.Window] == 0 || e.AlsoWindow != "" && states[e.AlsoWindow] == 0 || states[e.UnlessWindow] > 0 || e.WhenStunned && !stunned || e.Recipient != "" && e.Recipient != recipient.Specialty || !partyEligible(a, party, e.Party) {
			continue
		}
		factor := 1.0
		if e.StackWindow != "" {
			factor = float64(states[e.StackWindow])
			if factor == 0 {
				continue
			}
		}
		if e.AmplifierWindow != "" && states[e.AmplifierWindow] > 0 {
			factor *= e.Multiplier
		}
		base, err := skillAmount(a, e.Base)
		if err != nil {
			return nil, view, err
		}
		rate, err := skillAmount(a, e.PerUnit)
		if err != nil {
			return nil, view, err
		}
		cap := e.Cap
		if e.SkillCap.Skill != "" {
			cap, err = skillAmount(a, e.SkillCap)
			if err != nil {
				return nil, view, err
			}
		}
		out = append(out, models.ActiveCombatEffect{Rule: e, Base: base, Rate: rate, Factor: factor, Level: a.Level, Cap: cap})
	}
	return out, view, nil
}

func (c *Catalog) supportRoleEffects(a Agent, main Agent, party []Agent, config Support, member *SupportLoadout, info models.AgentInfo, element string, scenario AnalysisInput, settings []EquipmentTriggerSetting) error {
	effects, view, err := resolvedCombatEffects(a, main, party, info, config.CombatWindows, config.CombatStacks, scenario.Stun)
	member.CombatWindows = view
	if err != nil {
		return err
	}
	var panel, combat *models.AgentAttribute
	for _, effect := range effects {
		e := effect.Rule
		if len(e.Elements) > 0 && !slices.Contains(e.Elements, element) {
			continue
		}
		var initial models.AgentAttribute
		if e.Stat != "" && e.Stat != "level" {
			if e.CombatInput {
				if combat == nil {
					value, err := c.supportCombatPanel(a, party, config, member, info, scenario, settings)
					if err != nil {
						return err
					}
					combat = &value
				}
				initial = *combat
			} else {
				if panel == nil {
					p, err := c.supportParameters(a, *member)
					if err != nil {
						return err
					}
					_, value := calc.OutGamePanel(p)
					panel = &value
				}
				initial = *panel
			}
			if e.Stat == "hp" && initial.HP <= 0 || e.Stat == "attack" && initial.Attack <= 0 {
				return fmt.Errorf("%s 缺少计算%s所需的初始面板", a.Name, e.Name)
			}
			value := effect.PanelValue(initial)
			member.PanelInputs = append(member.PanelInputs, SupportPanelInput{
				Name: e.Name, Stat: e.Stat, Value: value, Combat: e.CombatInput,
				Threshold: e.Threshold, Step: e.Step, Units: effect.Units(value), MaxUnits: e.MaxUnits,
				reactions: e.Reactions,
			})
		}
		condition := e.Name
		if e.Stat == "hp" {
			condition += fmt.Sprintf(" · 初始生命 %.0f", initial.HP)
		}
		if e.AmplifierWindow != "" && effect.Factor == e.Multiplier {
			condition += " · " + e.AmplifierWindow
		}
		if n := effect.Amount(initial); n != 0 {
			applied := TeamEffect{Name: a.Name + " · " + e.Name, Condition: condition, Buff: e.Bonus.Scaled(n), Moves: e.Moves, Reactions: e.Reactions}
			if e.Unique != "" {
				applied.uniqueKey, applied.strength = "role/"+e.Unique, n
			}
			member.Effects = append(member.Effects, applied)
		}
	}
	return nil
}

// Evaluate the wearer's own equipment and rotation before sampling a combat
// stat for a teammate's buff. This never starts a second party simulation.
func (c *Catalog) supportCombatPanel(a Agent, party []Agent, config Support, m *SupportLoadout, info models.AgentInfo, scenario AnalysisInput, settings []EquipmentTriggerSetting) (models.AgentAttribute, error) {
	var empty models.AgentAttribute
	p, err := c.supportParameters(a, *m)
	if err != nil {
		return empty, err
	}
	p.CombatEffects, _, err = resolvedCombatEffects(a, a, party, info, config.CombatWindows, config.CombatStacks, scenario.Stun)
	if err != nil {
		return empty, err
	}
	p.CombatEffects = slices.DeleteFunc(p.CombatEffects, func(e models.ActiveCombatEffect) bool {
		return len(e.Rule.Techniques) > 0 || len(e.Rule.Moves) > 0 || len(e.Rule.Reactions) > 0
	})
	w := Weights{Agent: a.Name, Scenario: scenarioName(scenario.Scenario), Shares: map[string]float64{"other": 1}}
	ev := evaluator{param: p, weights: w, sets: c.Sets, wearerSpecialty: a.Specialty}
	in := AnalysisInput{Agent: a.Name, Scenario: w.Scenario, EngineConditions: config.EngineConditions, SetTriggers: config.SetTriggers}
	if err := ev.prepareRotation(in, c.Engines.Find(m.Engine.Name), settings); err != nil {
		return empty, err
	}
	for name, count := range p.DriverDisks.SetMap {
		if count >= 4 {
			ev.param.DriverDisks.SetAttribute.InGame.Add(ev.triggerAttrs[name])
		}
	}
	view, err := calc.DamageCalc(ev.param, nil)
	if err != nil {
		return empty, err
	}
	panel := view.InGameAttr
	panel.CriticalRate = view.RawCriticalRate
	panel.AnomalyMastery = view.Damage.AnomalyMastery
	return panel, nil
}
