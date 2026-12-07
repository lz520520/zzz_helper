package models

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
)

// One independently timed condition. Max zero is an unconditional passive.
// Each bonus carries its own recipient and move scope, even with a shared timer.
type EngineCondition struct {
	Key           string           `yaml:"key" json:"key"`
	Label         string           `yaml:"label" json:"label"`
	Max           float64          `yaml:"max,omitempty" json:"max,omitempty"`
	Seconds       float64          `yaml:"seconds,omitempty" json:"seconds,omitempty"`
	Cooldown      float64          `yaml:"cooldown,omitempty" json:"cooldown,omitempty"`
	Discrete      bool             `yaml:"discrete,omitempty" json:"discrete,omitempty"`
	Default       *TriggerEstimate `yaml:"default,omitempty" json:"default,omitempty"`
	Wearer        string           `yaml:"wearer,omitempty" json:"wearer,omitempty"`
	WearerElement string           `yaml:"wearer_element,omitempty" json:"wearerElement,omitempty"`
	Toggle        bool             `yaml:"toggle,omitempty" json:"toggle,omitempty"`
	Bonuses       []EngineBonus    `yaml:"bonuses" json:"bonuses"`
}

type EngineBonus struct {
	Stats    map[string][]float64 `yaml:"stats" json:"stats"`
	Team     bool                 `yaml:"team,omitempty" json:"team,omitempty"`
	Unique   bool                 `yaml:"unique,omitempty" json:"unique,omitempty"`
	Panel    bool                 `yaml:"panel,omitempty" json:"panel,omitempty"`
	Moves    []string             `yaml:"moves,omitempty" json:"moves,omitempty"`
	Elements []string             `yaml:"elements,omitempty" json:"elements,omitempty"`
	AtStacks int                  `yaml:"at_stacks,omitempty" json:"atStacks,omitempty"`
	MinAP    float64              `yaml:"min_ap,omitempty" json:"minAP,omitempty"`
	ranks    [5]AgentAttribute
}

func (b *EngineBonus) compile() error {
	for stat, values := range b.Stats {
		model := reflect.TypeOf(AgentAttribute{})
		index := -1
		for i := range model.NumField() {
			name, _, _ := strings.Cut(model.Field(i).Tag.Get("json"), ",")
			if stat == name {
				index = i
				break
			}
		}
		if index < 0 || len(values) != 1 && len(values) != len(b.ranks) {
			return fmt.Errorf("属性 %s 需要一个固定值或五档精炼值", stat)
		}
		for i := range b.ranks {
			value := values[min(i, len(values)-1)]
			if math.IsNaN(value) || math.IsInf(value, 0) || value == 0 {
				return fmt.Errorf("属性 %s 的精炼值无效", stat)
			}
			reflect.ValueOf(&b.ranks[i]).Elem().Field(index).SetFloat(value)
		}
	}
	return nil
}

func (b EngineBonus) Amount(rank int, value float64) (AgentAttribute, float64) {
	if rank < 1 || rank > len(b.ranks) || value <= 0 {
		return AgentAttribute{}, 0
	}
	if b.AtStacks > 0 {
		if value < float64(b.AtStacks) {
			return AgentAttribute{}, 0
		}
		value = 1
	}
	attr := b.ranks[rank-1].Scaled(value)
	// Bonuses sharing a deduplication key have the same stats and sign.
	var strength float64
	for _, values := range b.Stats {
		strength += math.Abs(values[min(rank-1, len(values)-1)]) * value
	}
	return attr, strength
}

func (e *WeaponEngineInfo) CompileConditions() error {
	keys := map[string]bool{}
	for i := range e.Conditions {
		c := &e.Conditions[i]
		if c.Key == "" || strings.Contains(c.Key, "/") || keys[c.Key] || c.Label == "" || c.Max < 0 || len(c.Bonuses) == 0 {
			return fmt.Errorf("音擎条件 %q 缺少定义或重复", c.Key)
		}
		keys[c.Key] = true
		for j := range c.Bonuses {
			b := &c.Bonuses[j]
			if len(b.Stats) == 0 || b.AtStacks < 0 || float64(b.AtStacks) > c.Max || b.AtStacks > 0 && !c.Discrete ||
				b.Panel && (c.Max != 0 || b.Team || b.MinAP > 0 || len(b.Moves) > 0) || b.Unique && !b.Team {
				return fmt.Errorf("音擎条件 %s 的效果范围无效", c.Key)
			}
			if err := b.compile(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c EngineCondition) Eligible(wearer, element string) bool {
	return (c.Wearer == "" || c.Wearer == wearer) && (c.WearerElement == "" || c.WearerElement == element)
}

func (e WeaponEngineInfo) PassivePanel(wearer, element string, rank int) (panel AgentAttribute) {
	for _, c := range e.Conditions {
		if !c.Eligible(wearer, element) {
			continue
		}
		for _, b := range c.Bonuses {
			if b.Panel && (len(b.Elements) == 0 || slices.Contains(b.Elements, element)) {
				attr, _ := b.Amount(rank, 1)
				panel.Add(attr)
			}
		}
	}
	return panel
}
