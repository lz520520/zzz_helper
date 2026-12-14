package models

import "reflect"

const (
	AttrIce      = "ice"
	AttrElectric = "electric"
	AttrPhysical = "physical"
	AttrFire     = "fire"
	AttrEther    = "ether"
	AttrWind     = "wind"
	AttrLumiflux = "lumiflux"
)

const (
	SpecialtyArmorer = "armorer" // 锋御
	SpecialtyAttack  = "attack"  // 强攻
	SpecialtyRupture = "rupture" // 命破
	SpecialtyAnomaly = "anomaly" // 异常
	SpecialtyStun    = "stun"    // 击破
	SpecialtySupport = "support" // 支援
	SpecialtyDefense = "defense" // 防护
)

type Damage struct {
	Attack               float64 `yaml:"attack,omitempty"`                 // 攻击力
	DamageMultiplier     float64 `yaml:"damage_multiplier,omitempty"`      // 伤害倍率
	CriticalDamage       float64 `yaml:"critical_damage,omitempty"`        // 暴击伤害
	CriticalRate         float64 `yaml:"critical_rate,omitempty"`          // 暴击率
	DamageResistance     float64 `yaml:"damage_resistance,omitempty"`      // 抗性
	CommonDamageBonus    float64 `yaml:"common_damage_bonus,omitempty"`    // 伤害加成
	DefenseReduction     float64 `yaml:"defense_reduction,omitempty"`      // 防御减伤
	StunDamageMultiplier float64 `yaml:"stun_damage_multiplier,omitempty"` // 失衡易伤

	CommonSheerDamageBonus float64 `yaml:"common_sheer_damage_bonus,omitempty"` // 贯穿伤害加成
	SheerForce             float64 `yaml:"sheer_force,omitempty"`               // 贯穿力
	AnomalyProficiency     float64 `yaml:"anomaly_proficiency,omitempty"`       // 异常精通
	AnomalyMastery         float64 `yaml:"anomaly_mastery,omitempty"`           // 异常掌控

	HP float64 `yaml:"hp,omitempty"` // 生命值

}
type AgentAttribute struct {
	FinalDamageBonus           float64 `yaml:"final_damage_bonus,omitempty" json:"final_damage_bonus,omitempty"`
	DamageTakenBonus           float64 `yaml:"damage_taken_bonus,omitempty" json:"damage_taken_bonus,omitempty"`
	UnstunnedStunBonus         float64 `yaml:"unstunned_stun_bonus,omitempty" json:"unstunned_stun_bonus,omitempty"`
	VeilVulnerabilityCap       float64 `yaml:"veil_vulnerability_cap,omitempty" json:"veil_vulnerability_cap,omitempty"`
	BuildupBonus               float64 `yaml:"buildup_bonus,omitempty" json:"buildup_bonus,omitempty"`
	DisorderDamageBonus        float64 `yaml:"disorder_damage_bonus,omitempty" json:"disorder_damage_bonus,omitempty"`
	AbloomDamageBonus          float64 `yaml:"abloom_damage_bonus,omitempty" json:"abloom_damage_bonus,omitempty"`
	WindReactionBonus          float64 `yaml:"wind_reaction_bonus,omitempty" json:"wind_reaction_bonus,omitempty"`
	ElectricSharpBonus         float64 `yaml:"electric_sharp_bonus,omitempty" json:"electric_sharp_bonus,omitempty"`
	EnergyPerTrigger           float64 `yaml:"energy_per_trigger,omitempty" json:"energy_per_trigger,omitempty"`
	AdrenalineRegen            float64 `yaml:"adrenaline_regen,omitempty" json:"adrenaline_regen,omitempty"`
	SharpEnergyRegen           float64 `yaml:"sharp_energy_regen,omitempty" json:"sharp_energy_regen,omitempty"`
	ShieldBonus                float64 `yaml:"shield_bonus,omitempty" json:"shield_bonus,omitempty"`
	DazeBonus                  float64 `yaml:"daze_bonus,omitempty" json:"daze_bonus,omitempty"`
	AnomalyDamageBonus         float64 `yaml:"anomaly_damage_bonus,omitempty" json:"anomaly_damage_bonus,omitempty"`
	AnomalyCritRate            float64 `yaml:"anomaly_crit_rate,omitempty" json:"anomaly_crit_rate,omitempty"`
	ReactionCoefficientAdd     float64 `yaml:"reaction_coefficient_add,omitempty" json:"reaction_coefficient_add,omitempty"`
	AnomalyCritDamage          float64 `yaml:"anomaly_crit_damage,omitempty" json:"anomaly_crit_damage,omitempty"`
	EnergyGainBonus            float64 `yaml:"energy_gain_bonus,omitempty" json:"energy_gain_bonus,omitempty"`
	BuildupResistanceReduction float64 `yaml:"buildup_resistance_reduction,omitempty" json:"buildup_resistance_reduction,omitempty"`
	SharpCritDamage            float64 `yaml:"sharp_crit_damage,omitempty" json:"sharp_crit_damage,omitempty"`
	FireSharpBonus             float64 `yaml:"fire_sharp_bonus,omitempty" json:"fire_sharp_bonus,omitempty"`
	FireSharpIgnore            float64 `yaml:"fire_sharp_ignore,omitempty" json:"fire_sharp_ignore,omitempty"`
	HP                         float64 `yaml:"hp,omitempty" json:"hp,omitempty"`                                   // 生命值
	Attack                     float64 `yaml:"attack,omitempty" json:"attack,omitempty"`                           // 攻击力
	Defense                    float64 `yaml:"defense,omitempty" json:"defense,omitempty"`                         // 防御值
	Impact                     float64 `yaml:"impact,omitempty" json:"impact,omitempty"`                           // 冲击力
	CriticalRate               float64 `yaml:"critical_rate,omitempty" json:"critical_rate,omitempty"`             // 暴击率
	CriticalDamage             float64 `yaml:"critical_damage,omitempty" json:"critical_damage,omitempty"`         // 暴击伤害
	AnomalyMastery             float64 `yaml:"anomaly_mastery,omitempty" json:"anomaly_mastery,omitempty"`         // 异常掌控
	AnomalyProficiency         float64 `yaml:"anomaly_proficiency,omitempty" json:"anomaly_proficiency,omitempty"` // 异常精通
	PenetrationRadio           float64 `yaml:"penetration_radio,omitempty" json:"penetration_radio,omitempty"`     // 穿透率
	Penetration                float64 `yaml:"penetration,omitempty" json:"penetration,omitempty"`                 // 穿透值
	EnergyRegen                float64 `yaml:"energy_regen,omitempty" json:"energy_regen,omitempty"`               // 能量回复
	SheerForce                 float64 `yaml:"sheer_force,omitempty" json:"sheer_force,omitempty"`                 // 贯穿力

	// 偏局内加成
	ImpactBonus         float64 `yaml:"impact_bonus,omitempty" json:"impact_bonus,omitempty"`
	EnergyRegenBonus    float64 `yaml:"energy_regen_bonus,omitempty" json:"energy_regen_bonus,omitempty"`
	HPBonus             float64 `yaml:"hp_bonus,omitempty" json:"hp_bonus,omitempty"`                           // 生命值加成
	DefenseBonus        float64 `yaml:"defense_bonus,omitempty" json:"defense_bonus,omitempty"`                 // 防御力加成
	AttackBonus         float64 `yaml:"attack_bonus,omitempty" json:"attack_bonus,omitempty"`                   // 局内攻击加成
	AnomalyMasteryBonus float64 `yaml:"anomaly_mastery_bonus,omitempty" json:"anomaly_mastery_bonus,omitempty"` // 异常掌控加成

	CommonDamageBonus   float64 `yaml:"common_damage_bonus,omitempty" json:"common_damage_bonus,omitempty"` // 通用伤害加成
	IceDamageBonus      float64 `yaml:"ice_damage_bonus,omitempty" json:"ice_damage_bonus,omitempty"`       // 冰属性伤害加成
	WindDamageBonus     float64 `yaml:"wind_damage_bonus,omitempty" json:"wind_damage_bonus,omitempty"`
	LumifluxDamageBonus float64 `yaml:"lumiflux_damage_bonus,omitempty" json:"lumiflux_damage_bonus,omitempty"`
	ElectricDamageBonus float64 `yaml:"electric_damage_bonus,omitempty" json:"electric_damage_bonus,omitempty"` // 电属性伤害加成
	PhysicalDamageBonus float64 `yaml:"physical_damage_bonus,omitempty" json:"physical_damage_bonus,omitempty"` // 物理属性伤害加成
	FireDamageBonus     float64 `yaml:"fire_damage_bonus,omitempty" json:"fire_damage_bonus,omitempty"`         // 火属性伤害加成
	EtherDamageBonus    float64 `yaml:"ether_damage_bonus,omitempty" json:"ether_damage_bonus,omitempty"`       // 以太伤害加成

	CommonSheerDamageBonus   float64 `yaml:"common_sheer_damage_bonus,omitempty" json:"common_sheer_damage_bonus,omitempty"`     // 贯穿伤害加成
	IceSheerDamageBonus      float64 `yaml:"ice_sheer_damage_bonus,omitempty" json:"ice_sheer_damage_bonus,omitempty"`           // 贯穿冰属性伤害加成
	ElectricSheerDamageBonus float64 `yaml:"electric_sheer_damage_bonus,omitempty" json:"electric_sheer_damage_bonus,omitempty"` // 贯穿电属性伤害加成
	PhysicalSheerDamageBonus float64 `yaml:"physical_sheer_damage_bonus,omitempty" json:"physical_sheer_damage_bonus,omitempty"` // 贯穿物理属性伤害加成
	FireSheerDamageBonus     float64 `yaml:"fire_sheer_damage_bonus,omitempty" json:"fire_sheer_damage_bonus,omitempty"`         // 贯穿火属性伤害加成
	EtherSheerDamageBonus    float64 `yaml:"ether_sheer_damage_bonus,omitempty" json:"ether_sheer_damage_bonus,omitempty"`       // 贯穿以太伤害加成

	DefenseReduction     float64 `yaml:"defense_reduction,omitempty" json:"defense_reduction,omitempty"`           // 防御减伤
	DamageResistance     float64 `yaml:"damage_resistance,omitempty" json:"damage_resistance,omitempty"`           // 抗性
	StunDamageMultiplier float64 `yaml:"stun_damage_multiplier,omitempty" json:"stun_damage_multiplier,omitempty"` // 失衡易伤

}

func (a *AgentAttribute) Add(other AgentAttribute) {
	a.AddWithoutBonus(other)

	a.ImpactBonus += other.ImpactBonus
	a.EnergyRegenBonus += other.EnergyRegenBonus
	a.HPBonus += other.HPBonus
	a.AttackBonus += other.AttackBonus
	a.DefenseBonus += other.DefenseBonus
	a.AnomalyMasteryBonus += other.AnomalyMasteryBonus
	//a.SheerForce += other.SheerForce
}

func (a *AgentAttribute) AddWithoutBonus(other AgentAttribute) {
	a.FinalDamageBonus += other.FinalDamageBonus
	a.DamageTakenBonus += other.DamageTakenBonus
	a.UnstunnedStunBonus += other.UnstunnedStunBonus
	a.VeilVulnerabilityCap += other.VeilVulnerabilityCap
	a.BuildupBonus += other.BuildupBonus
	a.DisorderDamageBonus += other.DisorderDamageBonus
	a.AbloomDamageBonus += other.AbloomDamageBonus
	a.WindReactionBonus += other.WindReactionBonus
	a.ElectricSharpBonus += other.ElectricSharpBonus
	a.EnergyPerTrigger += other.EnergyPerTrigger
	a.AdrenalineRegen += other.AdrenalineRegen
	a.SharpEnergyRegen += other.SharpEnergyRegen
	a.ShieldBonus += other.ShieldBonus
	a.DazeBonus += other.DazeBonus
	a.AnomalyDamageBonus += other.AnomalyDamageBonus
	a.AnomalyCritRate += other.AnomalyCritRate
	a.ReactionCoefficientAdd += other.ReactionCoefficientAdd
	a.AnomalyCritDamage += other.AnomalyCritDamage
	a.EnergyGainBonus += other.EnergyGainBonus
	a.BuildupResistanceReduction += other.BuildupResistanceReduction
	a.SharpCritDamage += other.SharpCritDamage
	a.SheerForce += other.SheerForce
	a.FireSharpBonus += other.FireSharpBonus
	a.FireSharpIgnore += other.FireSharpIgnore
	a.HP += other.HP
	a.Attack += other.Attack
	a.Defense += other.Defense

	a.Impact += other.Impact
	a.CriticalRate += other.CriticalRate
	a.CriticalDamage += other.CriticalDamage
	a.AnomalyMastery += other.AnomalyMastery
	a.AnomalyProficiency += other.AnomalyProficiency
	a.PenetrationRadio += other.PenetrationRadio
	a.Penetration += other.Penetration
	a.EnergyRegen += other.EnergyRegen

	a.CommonDamageBonus += other.CommonDamageBonus
	a.IceDamageBonus += other.IceDamageBonus
	a.WindDamageBonus += other.WindDamageBonus
	a.LumifluxDamageBonus += other.LumifluxDamageBonus
	a.ElectricDamageBonus += other.ElectricDamageBonus
	a.PhysicalDamageBonus += other.PhysicalDamageBonus
	a.FireDamageBonus += other.FireDamageBonus
	a.EtherDamageBonus += other.EtherDamageBonus

	a.CommonSheerDamageBonus += other.CommonSheerDamageBonus
	a.IceSheerDamageBonus += other.IceSheerDamageBonus
	a.ElectricSheerDamageBonus += other.ElectricSheerDamageBonus
	a.PhysicalSheerDamageBonus += other.PhysicalSheerDamageBonus
	a.FireSheerDamageBonus += other.FireSheerDamageBonus
	a.EtherSheerDamageBonus += other.EtherSheerDamageBonus

	a.DefenseReduction += other.DefenseReduction
	a.DamageResistance += other.DamageResistance
	a.StunDamageMultiplier += other.StunDamageMultiplier

}

// Scaled is used when resolving the effective layers of a preset, before
// enumerating loadouts. Every field of AgentAttribute is an additive float.
func (a AgentAttribute) Scaled(factor float64) AgentAttribute {
	if factor == 0 {
		return AgentAttribute{}
	}
	if factor == 1 {
		return a
	}
	v := reflect.ValueOf(&a).Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		f.SetFloat(f.Float() * factor)
	}
	return a
}

func (this *AgentAttribute) AddDisk(set DriverDiskStat) {
	this.CommonDamageBonus += set.Main.CommonDamageBonus
	this.IceDamageBonus += set.Main.IceDamageBonus
	this.FireDamageBonus += set.Main.FireDamageBonus
	this.PhysicalDamageBonus += set.Main.PhysicalDamageBonus
	this.WindDamageBonus += set.Main.WindDamageBonus
	this.ElectricDamageBonus += set.Main.ElectricDamageBonus
	this.EtherDamageBonus += set.Main.EtherDamageBonus

	this.CommonSheerDamageBonus += set.Main.CommonSheerDamageBonus
	this.IceSheerDamageBonus += set.Main.IceSheerDamageBonus
	this.ElectricSheerDamageBonus += set.Main.ElectricSheerDamageBonus
	this.PhysicalSheerDamageBonus += set.Main.PhysicalSheerDamageBonus
	this.FireSheerDamageBonus += set.Main.FireSheerDamageBonus
	this.EtherSheerDamageBonus += set.Main.EtherSheerDamageBonus

	//agentOutGameAttribute.EtherSheerDamageBonus += set.Main.EtherSheerDamageBonus

	this.AttackBonus += set.Main.AttackBonus + set.Sub.AttackBonus
	this.HPBonus += set.Main.HPBonus + set.Sub.HPBonus
	this.DefenseBonus += set.Main.DefenseBonus + set.Sub.DefenseBonus

	this.Attack += set.Main.Attack + set.Sub.Attack
	this.HP += set.Main.HP + set.Sub.HP
	this.Defense += set.Main.Defense + set.Sub.Defense

	this.CriticalRate += set.Main.CriticalRate + set.Sub.CriticalRate
	this.CriticalDamage += set.Main.CriticalDamage + set.Sub.CriticalDamage

	this.Penetration += set.Sub.Penetration
	this.PenetrationRadio += set.Main.PenetrationRadio

	this.AnomalyProficiency += set.Main.AnomalyProficiency + set.Sub.AnomalyProficiency
	this.AnomalyMastery += set.Sub.AnomalyMastery
	this.AnomalyMasteryBonus += set.Main.AnomalyMasteryBonus + set.Sub.AnomalyMasteryBonus

	this.EnergyRegenBonus += set.Main.EnergyRegen
	this.ImpactBonus += set.Main.Impact
}

func CriticalRateCap(specialty string) float64 {
	if specialty == SpecialtyArmorer {
		return 2
	}
	return 1
}

func (a *AgentAttribute) Fix(critCap float64) {
	a.CriticalRate = max(0, min(critCap, a.CriticalRate))
	if a.PenetrationRadio > 1 {
		a.PenetrationRadio = 1
	}
}

//func (a *AgentAttribute) AddEngine(other WeaponEngineInfo) {
//    a.Add(other.OutGame)
//}

type CommonAttribute struct {
	OutGame AgentAttribute `json:"out_game" yaml:"out_game,omitempty"`
	InGame  AgentAttribute `json:"in_game" yaml:"in_game,omitempty"`
	Buff    AgentAttribute `json:"buff" yaml:"buff,omitempty"`
}

type AgentInfo struct {
	StoredDamage          *StoredDamageRule          `yaml:"stored_damage,omitempty"`
	RankNotes             map[int]string             `yaml:"rank_notes,omitempty"`
	UnrevealedRanks       []int                      `yaml:"unrevealed_ranks,omitempty"`
	Summon                *SummonRule                `yaml:"summon,omitempty"`
	ReactionEvents        []ReactionEventRule        `yaml:"reaction_events,omitempty"`
	Aftershocks           []AftershockRule           `yaml:"aftershocks,omitempty"`
	SetCandidates         *SetCandidates             `yaml:"set_candidates,omitempty"`
	CombatWindows         []CombatWindow             `yaml:"combat_windows,omitempty"`
	CombatEffects         []CombatEffect             `yaml:"combat_effects,omitempty"`
	Techniques            []SkillTechnique           `yaml:"core_hits,omitempty"`
	SupportEngineTriggers map[string]SupportEstimate `yaml:"support_engine_triggers,omitempty"`
	SupportSetTriggers    map[string]SupportEstimate `yaml:"support_set_triggers,omitempty"`
	SheerFrom             *SheerConversion           `yaml:"sheer_from,omitempty"`
	InitialCritFromDamage float64                    `yaml:"initial_crit_from_damage,omitempty"`
	CoreWindow            *CoreWindow                `yaml:"core_window,omitempty"`
	GameID                int                        `yaml:"game_id,omitempty"`
	Aliases               []string                   `yaml:"aliases,omitempty"`
	Faction               string                     `yaml:"faction,omitempty"`
	MaxPotential          int                        `yaml:"max_potential,omitempty"`
	PotentialPanel        []AgentAttribute           `yaml:"potential_panel,omitempty"` // Cumulative permanent stats, locked through final stage.
	Source                string                     `yaml:"source,omitempty"`
	Growth                *AgentGrowth               `yaml:"growth,omitempty"`
	MoveEffects           []MoveEffect               `yaml:"move_effects,omitempty"`
	AttackAllyCore        []AgentAttribute           `yaml:"attack_ally_core,omitempty"` // Starting skill level, then A through F.
	Rotation              *RotationFamily            `yaml:"rotation,omitempty"`
	DamageModel           string                     `yaml:"damage_model,omitempty"`
	Name                  string                     `yaml:"name"` // 角色名称
	SelfAttribute         string                     `yaml:"self_attribute"`
	Specialty             string                     `yaml:"specialty"`
	Star                  int                        `yaml:"-"`
	Stars                 []AgentStar                `yaml:"stars"`
	Attribute             AgentAttribute             `yaml:"attribute,omitempty"`
	CorePassive           CommonAttribute            `yaml:"core_passive,omitempty"`
	Buff                  AgentAttribute             `yaml:"buff,omitempty"`

	Features AgentFeatures `yaml:"-"` // 代理人特性

}

type SetCandidates struct {
	Four   []string `yaml:"four" json:"four"`
	Two    []string `yaml:"two" json:"two"`
	Basis  string   `yaml:"basis" json:"basis"`
	Source string   `yaml:"source" json:"source"`
}

// Variants are ordered from the most specific supported rotation to the general reference.
type RotationFamily struct {
	RotationPreset `yaml:",inline"`
	Variants       []RotationPreset `yaml:"variants,omitempty"`
}

func (f *RotationFamily) Presets() []*RotationPreset {
	if f == nil {
		return nil
	}
	presets := make([]*RotationPreset, 0, len(f.Variants)+1)
	for i := range f.Variants {
		presets = append(presets, &f.Variants[i])
	}
	return append(presets, &f.RotationPreset)
}

type RotationConditions struct {
	MinRank      int      `yaml:"min_rank,omitempty" json:"minRank,omitempty"`
	MaxRank      *int     `yaml:"max_rank,omitempty" json:"maxRank,omitempty"`
	MinPotential int      `yaml:"min_potential,omitempty" json:"minPotential,omitempty"`
	MaxPotential *int     `yaml:"max_potential,omitempty" json:"maxPotential,omitempty"`
	Teammates    []string `yaml:"teammates,omitempty" json:"teammates,omitempty"`
	Stun         *bool    `yaml:"stun,omitempty" json:"stun,omitempty"`
	EnergyCost   int      `yaml:"energy_cost,omitempty" json:"energyCost,omitempty"`
}

// RotationPreset describes this agent's reference rotation before move-specific damage bonuses.
type RotationPreset struct {
	RotationConditions `yaml:",inline"`
	OptIn              bool                       `yaml:"opt_in,omitempty"`
	Name               string                     `yaml:"name"`
	Source             string                     `yaml:"source"`
	Actions            []RotationAction           `yaml:"actions"`
	WindowSteps        map[string][]int           `yaml:"window_steps,omitempty"`
	AttackAlly         bool                       `yaml:"attack_ally,omitempty"`
	Reason             string                     `yaml:"reason"`
	SetTriggers        map[string]TriggerEstimate `yaml:"set_triggers,omitempty"`
	EngineStacks       map[string]TriggerEstimate `yaml:"engine_stacks,omitempty"`
}

// Multipliers lists the damage coefficient of one use at each effective skill level, starting at one.
type RotationAction struct {
	TechniqueRule *SkillTechnique `yaml:"-" json:"-"`
	RateRow       *SkillRateRow   `yaml:"-" json:"-"`
	Element       string          `yaml:"element,omitempty"`
	Technique     string          `yaml:"technique,omitempty"`
	Stage         string          `yaml:"stage,omitempty"`
	Name          string          `yaml:"name"`
	Move          string          `yaml:"move"`
	Skill         string          `yaml:"skill"`
	Count         int             `yaml:"count"`
	Multipliers   []float64       `yaml:"multipliers"`
}

type AgentStar struct {
	Level   int            `yaml:"level"`
	OutGame AgentAttribute `yaml:"out_game,omitempty"`
	InGame  AgentAttribute `yaml:"in_game,omitempty"`
	Buff    AgentAttribute `yaml:"buff,omitempty"`
}
type DamageParam struct {
	TeamThresholds []PanelBonus
	HitScaleStat   string
	CombatEffects  []ActiveCombatEffect
	HitMove        string
	Aftershock     bool
	AgentInfo      AgentInfo
	DriverDisks    DriverDiskSet
	WeaponEngine   WeaponEngine

	Attribute  string // Wearer's attribute, used by equipment eligibility.
	HitElement string // Selected stage's damage element. Empty follows the wearer.
	Improve    bool   // 提升
	Stun       bool   // 失衡状态

	TestData TestData
}
type TestData struct {
	AgentLevel          int      `json:"agent_level,omitempty"`
	AnomalyReaction     string   `json:"anomaly_reaction,omitempty"`
	ReactionCoefficient *float64 `json:"reaction_coefficient,omitempty"`
	MonsterLevel        int      `json:"monster_level"`
	LevelBase           float64  `json:"level_base"`           // 等级基数
	MonsterBaseDefense  float64  `json:"monster_base_defense"` // 怪物基础防御

	DamageMultiplier float64         `json:"damage_multiplier"` // 技能伤害倍率
	Disk             DriverDiskStat  `json:"-"`
	Attribute        CommonAttribute `json:"attribute"`
}

type WeaponEngineInfo struct {
	Conditions   []EngineCondition `yaml:"conditions,omitempty" json:"conditions,omitempty"`
	GameID       int               `yaml:"game_id,omitempty" json:"gameId,omitempty"`
	Aliases      []string          `yaml:"aliases,omitempty" json:"aliases,omitempty"`
	Source       string            `yaml:"source,omitempty" json:"source,omitempty"`
	Growth       *EngineGrowth     `yaml:"growth,omitempty" json:"growth,omitempty"`
	StackDefault *TriggerEstimate  `yaml:"stack_default,omitempty" json:"stackDefault,omitempty"`
	Name         string            `yaml:"name" json:"name"`
	Specialty    string            `yaml:"specialty,omitempty" json:"specialty,omitempty"`
	Star         int               `yaml:"-" json:"-"`
	Stars        []WeaponEngine    `yaml:"stars" json:"stars"`
}
type WeaponEngine struct {
	Thresholds     []PanelBonus   `yaml:"-" json:"-"`
	PassiveOutGame AgentAttribute `yaml:"passive_out_game,omitempty" json:"passiveOutGame,omitempty"`
	Stacks         *EngineStacks  `yaml:"stacks,omitempty" json:"stacks,omitempty"`
	UniqueBuff     bool           `yaml:"unique_buff,omitempty" json:"uniqueBuff,omitempty"`
	Trigger        string         `yaml:"trigger,omitempty" json:"trigger,omitempty"`
	TriggeredBuff  AgentAttribute `yaml:"triggered_buff,omitempty" json:"triggeredBuff,omitempty"`
	Level          int            `yaml:"level" json:"rank"`
	OutGame        AgentAttribute `yaml:"out_game,omitempty" json:"outGame"`
	InGame         AgentAttribute `yaml:"in_game,omitempty" json:"inGame"`
	Buff           AgentAttribute `yaml:"buff,omitempty" json:"buff"`
}

type AgentFeatures struct {
	CritDamageToRate float64                           `yaml:"-"`
	Attribute2Sheer  func(attr AgentAttribute) float64 `yaml:"-"`
}
