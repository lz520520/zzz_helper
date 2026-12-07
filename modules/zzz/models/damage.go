package models

type DamageCalcResult struct {
	CombatEffectInput AgentAttribute `yaml:"-" json:"-"`
	RawCriticalRate   float64
	Output            float64 `yaml:"output"`
	Damage            Damage  `yaml:"damage"`

	OutGameAttr AgentAttribute `yaml:"out_game_attr"`
	InGameAttr  AgentAttribute `yaml:"in_game_attr"`
	BaseAttr    AgentAttribute `yaml:"base_attr"`
	Set         DriverDiskSet  `yaml:"set"`
}
