package models

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Combat windows describe a state in the chosen rotation, never a property of
// an account. Defaults describe the active skill scenario shown next to them.
type CombatWindow struct {
	Key           string `yaml:"key"`
	Reason        string `yaml:"reason"`
	Default       bool   `yaml:"default,omitempty"`
	MinRank       int    `yaml:"min_rank,omitempty"`
	MaxStacks     int    `yaml:"max_stacks,omitempty"`
	DefaultStacks int    `yaml:"default_stacks,omitempty"`
}

// A teammate's equipment estimate can depend on a character window.
type SupportEstimate struct {
	TriggerEstimate `yaml:",inline"`
	Window          string `yaml:"window,omitempty"`
}

// Skill levels are one-based, including the initial core passive.
type SkillAmount struct {
	Flat   float64   `yaml:"flat,omitempty"`
	Skill  string    `yaml:"skill,omitempty"`
	Levels []float64 `yaml:"levels,omitempty"`
}

type CombatEffect struct {
	WindowStacks int `yaml:"window_stacks,omitempty"`
	// CombatInput reads a stat after initial-panel and equipment buffs have been applied.
	CombatInput     bool           `yaml:"combat_input,omitempty"`
	StackCap        float64        `yaml:"stack_cap,omitempty"`
	Unique          string         `yaml:"unique,omitempty"`
	WhenStunned     bool           `yaml:"when_stunned,omitempty"`
	AlsoWindow      string         `yaml:"also_window,omitempty"`
	UnlessWindow    string         `yaml:"unless_window,omitempty"`
	MinPotential    int            `yaml:"min_potential,omitempty"`
	MaxPotential    *int           `yaml:"max_potential,omitempty"`
	Name            string         `yaml:"name"`
	Target          string         `yaml:"target"` // self, team, or others
	Window          string         `yaml:"window,omitempty"`
	MinRank         int            `yaml:"min_rank,omitempty"`
	MaxRank         *int           `yaml:"max_rank,omitempty"`
	Moves           []string       `yaml:"moves,omitempty"`
	Techniques      []string       `yaml:"techniques,omitempty"`
	Stages          []string       `yaml:"stages,omitempty"`
	Elements        []string       `yaml:"hit_elements,omitempty"`
	StackWindow     string         `yaml:"stack_window,omitempty"`
	Recipient       string         `yaml:"recipient_specialty,omitempty"`
	Party           []string       `yaml:"party_any,omitempty"`
	PartyCount      string         `yaml:"count_specialty,omitempty"`
	PartySize       int            `yaml:"specialty_count,omitempty"`
	Reactions       []string       `yaml:"reactions,omitempty"`
	Base            SkillAmount    `yaml:"base,omitempty"`
	Stat            string         `yaml:"input_stat,omitempty"`
	PerUnit         SkillAmount    `yaml:"per_unit,omitempty"`
	Threshold       float64        `yaml:"threshold,omitempty"`
	Minimum         float64        `yaml:"minimum,omitempty"`
	Step            float64        `yaml:"step,omitempty"`
	MaxUnits        float64        `yaml:"max_units,omitempty"`
	Cap             float64        `yaml:"cap,omitempty"`
	SkillCap        SkillAmount    `yaml:"skill_cap,omitempty"`
	AmplifierWindow string         `yaml:"amplifier_window,omitempty"`
	Multiplier      float64        `yaml:"multiplier,omitempty"`
	Bonus           AgentAttribute `yaml:"bonus"`
}

// An aftershock keeps its original category, so one hit can benefit from
// both an EX Special bonus and an aftershock bonus. Some entries apply to a
// single stage or require the character's additional ability.
type AftershockRule struct {
	MinPotential int      `yaml:"min_potential,omitempty"`
	Techniques   []string `yaml:"techniques"`
	Stages       []string `yaml:"stages,omitempty"`
	Party        []string `yaml:"party_any,omitempty"`
}

// Training, team and selected windows are resolved once per search. The wearer
// panel is supplied for every candidate so that thresholds follow gear swaps.
type ActiveCombatEffect struct {
	Rule               *CombatEffect
	Base, Rate, Factor float64
	Cap                float64
	Level              int
}

func (a AgentInfo) ValidateCombat() error {
	for _, tag := range a.Aftershocks {
		if len(tag.Techniques) == 0 || tag.MinPotential < 0 || tag.MinPotential > a.MaxPotential {
			return fmt.Errorf("%s 的追加攻击缺少招式", a.Name)
		}
		for _, name := range tag.Techniques {
			if !slices.ContainsFunc(a.Techniques, func(t SkillTechnique) bool { return t.Name == name }) {
				return fmt.Errorf("%s 的追加攻击引用了未知招式 %s", a.Name, name)
			}
			for _, stage := range tag.Stages {
				if _, row := a.TechniqueRow(name, stage); row == nil {
					return fmt.Errorf("%s 的追加攻击缺少 %s · %s", a.Name, name, stage)
				}
			}
		}
	}
	if len(a.PotentialPanel) != 0 && len(a.PotentialPanel) != a.MaxPotential+1 {
		return fmt.Errorf("%s 的常驻潜能属性缺少档位", a.Name)
	}
	windows := map[string]CombatWindow{}
	for _, w := range a.CombatWindows {
		if w.Key == "" || w.Reason == "" || w.MinRank < 0 || w.MinRank > 6 || w.DefaultStacks < 0 || w.DefaultStacks > w.MaxStacks || windows[w.Key].Key != "" {
			return fmt.Errorf("%s 的战斗条件 %q 无效或重复", a.Name, w.Key)
		}
		windows[w.Key] = w
	}
	for _, triggers := range []map[string]SupportEstimate{a.SupportEngineTriggers, a.SupportSetTriggers} {
		for name, trigger := range triggers {
			if trigger.Value == nil {
				return fmt.Errorf("%s 的队友装备条件 %s 需要覆盖率或层数", a.Name, name)
			}
			if trigger.Window != "" && windows[trigger.Window].Key == "" {
				return fmt.Errorf("%s 的队友装备条件 %s 引用了未知战斗条件 %s", a.Name, name, trigger.Window)
			}
		}
	}
	for _, p := range a.Rotation.Presets() {
		for name, steps := range p.WindowSteps {
			window, ok := windows[name]
			if !ok || len(steps) != len(p.Actions) || slices.ContainsFunc(steps, func(n int) bool { return n < 0 || n > max(1, window.MaxStacks) }) {
				return fmt.Errorf("%s 的 %s 需要有效的逐招战斗条件 %s", a.Name, p.Name, name)
			}
		}
	}
	for _, r := range a.CombatEffects {
		if r.WindowStacks < 0 || r.WindowStacks > windows[r.Window].MaxStacks {
			return fmt.Errorf("%s 的%s需要有效的战斗窗口层数", a.Name, r.Name)
		}
		if (r.PartyCount == "") != (r.PartySize == 0) || r.PartySize < 0 || r.PartySize > 3 {
			return fmt.Errorf("%s 的%s配队人数条件无效", a.Name, r.Name)
		}
		for _, reaction := range r.Reactions {
			if !slices.Contains([]string{"elemental", "disorder", "abloom", "wind", "turbulence", "weathering"}, reaction) || r.Unique != "" {
				return fmt.Errorf("%s 的%s反应范围无效", a.Name, r.Name)
			}
		}
		if len(r.Stages) > 0 && len(r.Techniques) == 0 {
			return fmt.Errorf("%s 的%s分段缺少招式名", a.Name, r.Name)
		}
		for _, name := range r.Techniques {
			i := slices.IndexFunc(a.Techniques, func(t SkillTechnique) bool { return t.Name == name })
			if i < 0 || r.Target != "self" {
				return fmt.Errorf("%s 的%s引用了未收录的自身招式 %s", a.Name, r.Name, name)
			}
			for _, stage := range r.Stages {
				if _, row := a.TechniqueRow(name, stage); row == nil {
					return fmt.Errorf("%s 的%s缺少分段 %s", a.Name, name, stage)
				}
			}
		}
		if r.Name == "" || !slices.Contains([]string{"team", "self", "others"}, r.Target) || r.Bonus == (AgentAttribute{}) ||
			r.MinRank < 0 || r.MinRank > 6 || r.MaxRank != nil && (*r.MaxRank < r.MinRank || *r.MaxRank > 6) || r.Step < 0 || r.Cap < 0 || r.StackCap < 0 ||
			r.MinPotential < 0 || r.MinPotential > a.MaxPotential || r.MaxPotential != nil && (*r.MaxPotential < r.MinPotential || *r.MaxPotential > a.MaxPotential) ||
			r.Minimum < 0 || r.Minimum > 0 && r.Stat == "" ||
			!slices.Contains([]string{"", "hp", "attack", "defense", "penetration_radio", "anomaly_proficiency", "anomaly_mastery", "sheer_force", "impact", "energy_regen", "critical_rate", "critical_damage", "level"}, r.Stat) {
			return fmt.Errorf("%s 的角色效果 %q 定义无效", a.Name, r.Name)
		}
		for _, key := range []string{r.Window, r.AlsoWindow, r.UnlessWindow, r.StackWindow, r.AmplifierWindow} {
			if key != "" && windows[key].Key == "" {
				return fmt.Errorf("%s 的%s引用了未定义的条件 %s", a.Name, r.Name, key)
			}
		}
		if r.StackWindow != "" && windows[r.StackWindow].MaxStacks == 0 || r.AmplifierWindow != "" && r.Multiplier <= 0 {
			return fmt.Errorf("%s 的%s缺少层数上限或增幅倍率", a.Name, r.Name)
		}
		if r.CombatInput && !slices.Contains([]string{"impact", "sheer_force", "critical_rate", "critical_damage", "anomaly_proficiency", "anomaly_mastery"}, r.Stat) || r.StackCap > 0 && r.StackWindow == "" {
			return fmt.Errorf("%s 的%s局内取值或总层数上限无效", a.Name, r.Name)
		}
		if r.SkillCap.Skill != "" && r.Cap != 0 || r.Unique != "" && (r.Target != "team" || r.Stat != "" || r.StackWindow != "" || r.Base.Skill != "" || r.AmplifierWindow != "" || len(r.Moves)+len(r.Elements) > 0) {
			return fmt.Errorf("%s 的%s存在重叠上限或不确定的同名增益", a.Name, r.Name)
		}
		for _, v := range []SkillAmount{r.Base, r.PerUnit, r.SkillCap} {
			if v.Skill == "" {
				if len(v.Levels) > 0 {
					return fmt.Errorf("%s 的%s缺少技能类型", a.Name, r.Name)
				}
				continue
			}
			n := 16
			if v.Skill == "core_skill" {
				n = 7
			}
			if v.Skill == "potential" {
				n = a.MaxPotential
			}
			if !slices.Contains([]string{"potential", "core_skill", "basic_attack", "dodge", "assist", "special_attack", "chain_attack"}, v.Skill) || len(v.Levels) != n {
				return fmt.Errorf("%s 的%s缺少%s的逐级数值", a.Name, r.Name, v.Skill)
			}
		}
	}
	return a.validateStoredDamage(windows)
}

func MatchesReaction(allowed []string, reaction string) bool {
	return len(allowed) == 0 || slices.Contains(allowed, reaction) ||
		(reaction == "turbulence" || reaction == "weathering") && slices.Contains(allowed, "wind")
}

func (e ActiveCombatEffect) PanelValue(panel AgentAttribute) float64 {
	switch e.Rule.Stat {
	case "hp":
		return panel.HP
	case "attack":
		return panel.Attack
	case "defense":
		return panel.Defense
	case "penetration_radio":
		return panel.PenetrationRadio
	case "anomaly_proficiency":
		return panel.AnomalyProficiency
	case "anomaly_mastery":
		return panel.AnomalyMastery
	case "sheer_force":
		return panel.SheerForce
	case "critical_damage":
		return panel.CriticalDamage
	case "impact":
		return panel.Impact
	case "energy_regen":
		return panel.EnergyRegen
	case "critical_rate":
		return panel.CriticalRate
	case "level":
		return float64(e.Level)
	}
	return 0
}

func (e ActiveCombatEffect) Units(input float64) float64 {
	r := e.Rule
	units := input
	if units+1e-9 < r.Minimum {
		return 0
	}
	units = max(0, units-r.Threshold)
	if r.Step > 0 {
		units = math.Floor(units/r.Step + 1e-9)
	}
	if r.MaxUnits > 0 {
		units = min(units, r.MaxUnits)
	}
	return units
}

func (e ActiveCombatEffect) Amount(panel AgentAttribute) float64 {
	r := e.Rule
	input := e.PanelValue(panel)
	if input+1e-9 < r.Minimum {
		return 0
	}
	value := e.Base + e.Units(input)*e.Rate
	if e.Cap > 0 {
		value = min(value, e.Cap)
	}
	value *= e.Factor
	if r.StackCap > 0 {
		value = min(value, r.StackCap)
	}
	return value
}

func (e ActiveCombatEffect) Applies(move, element string, aftershock bool) bool {
	if len(e.Rule.Elements) > 0 && !slices.Contains(e.Rule.Elements, element) {
		return false
	}
	if len(e.Rule.Moves) == 0 {
		return true
	}
	family, _, _ := strings.Cut(move, ".")
	return slices.Contains(e.Rule.Moves, move) || slices.Contains(e.Rule.Moves, family) || aftershock && slices.Contains(e.Rule.Moves, "follow_up")
}
