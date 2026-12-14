package models

// ScopedBonus applies an additive damage bonus to the listed move families.
type ScopedBonus struct {
	Pieces int      `yaml:"pieces" json:"pieces"`
	Moves  []string `yaml:"moves" json:"moves"`
	Bonus  float64  `yaml:"bonus" json:"bonus"`
}

// A move family also matches its named variants (e.g. basic.downfall).
type MoveEffect struct {
	Moves      []string       `yaml:"moves" json:"moves"`
	InGame     AgentAttribute `yaml:"in_game" json:"inGame"`
	MinRank    int            `yaml:"min_rank,omitempty" json:"minRank,omitempty"`
	AttackAlly bool           `yaml:"attack_ally,omitempty" json:"attackAlly,omitempty"`
}

// FourPieceTrigger uses a fraction of affected damage or an effective stack count.
type FourPieceTrigger struct {
	Key                 string           `yaml:"key,omitempty" json:"key,omitempty"`
	Default             *TriggerEstimate `yaml:"default,omitempty" json:"default,omitempty"`
	Label               string           `yaml:"label" json:"label"`
	Max                 float64          `yaml:"max" json:"max"`
	Specialty           string           `yaml:"specialty,omitempty" json:"specialty,omitempty"`
	Effect              AgentAttribute   `yaml:"in_game,omitempty" json:"inGame,omitempty"`
	ElementEffect       *PanelBonus      `yaml:"element_effect,omitempty" json:"elementEffect,omitempty"`
	WearerCritThreshold float64          `yaml:"wearer_crit_threshold,omitempty" json:"wearerCritThreshold,omitempty"`
	AtMaxStacks         bool             `yaml:"at_max_stacks,omitempty" json:"atMaxStacks,omitempty"`
	Element             string           `yaml:"element,omitempty" json:"element,omitempty"`
	Team                bool             `yaml:"team,omitempty" json:"team,omitempty"`
	SameElement         bool             `yaml:"same_element,omitempty" json:"sameElement,omitempty"`
	Moves               []string         `yaml:"moves,omitempty" json:"moves,omitempty"`
	Bonus               float64          `yaml:"bonus,omitempty" json:"bonus,omitempty"`
}

func (t FourPieceTrigger) Attributes(value float64, element string) AgentAttribute {
	a := t.Effect
	if t.ElementEffect != nil && t.ElementEffect.Element == element {
		a.Add(t.ElementEffect.Bonus)
	}
	return a.Scaled(value)
}

// TriggerEstimate describes the affected damage fraction or average stacks for one rotation.
type TriggerEstimate struct {
	Value    *float64  `yaml:"value" json:"value" jsonschema:"fraction of affected damage, or effective stack count for stacking sets; zero means explicitly inactive"`
	ByAction []float64 `yaml:"by_action,omitempty" json:"byAction,omitempty" jsonschema:"published trigger states in reference sequence order"`
	Reason   string    `yaml:"reason" json:"reason"`
}

type EngineStacks struct {
	Limit    int            `yaml:"limit" json:"limit"`
	PerStack AgentAttribute `yaml:"per_stack" json:"perStack"`
	AtMax    []MoveEffect   `yaml:"at_max" json:"atMax"`
}
