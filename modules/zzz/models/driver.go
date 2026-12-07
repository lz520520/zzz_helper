package models

import (
	"fmt"
	"iter"
)

type DriverDiskStat struct {
	Name     string             `yaml:"name,omitempty" json:"name,omitempty"`
	Position int                `yaml:"position,omitempty" json:"position,omitempty"`
	Main     DriverDiskMainStat `yaml:"main,omitempty" json:"main,omitempty"` // 主词条
	Sub      DriverDiskSubStat  `yaml:"sub,omitempty" json:"sub,omitempty"`   // 副词条
}

func (d *DriverDiskStat) Add(other DriverDiskStat) {
	d.Main.Add(other.Main)
	d.Sub.Add(other.Sub)
}

type DriverDiskSet struct {
	Disks []DriverDiskStat `yaml:"disks" json:"disks"`

	AttackBonus  float64         `yaml:"attack_bonus" json:"attack_bonus"` // 攻击加成
	HPBonus      float64         `yaml:"hp_bonus" json:"hp_bonus"`
	SetAttribute CommonAttribute `yaml:"set_attribute" json:"set_attribute"`

	SetMap map[string]int `yaml:"set_map" json:"set_map"`

	FullDriverInfos SDriversInfo `yaml:"-" json:"-"`
	TriggeredPanel  []PanelBonus `yaml:"-" json:"-"`
}

func (d *DriverDiskSet) Parse(piece4 string) (bool, error) {
	if len(d.Disks) > 6 || len(d.Disks) == 0 {
		return false, fmt.Errorf("disks count is error")
	}
	d.SetMap = make(map[string]int)

	for _, disk := range d.Disks {
		if _, ok := d.SetMap[disk.Name]; ok {
			d.SetMap[disk.Name] += 1
		} else {
			d.SetMap[disk.Name] = 1
		}
	}
	if piece4 != "" {
		if count, ok := d.SetMap[piece4]; ok {
			if count < 4 {
				return false, nil
			}
		} else {
			return false, nil
		}
	}

	err := d.ParseOutGame()
	if err != nil {
		return false, err
	}
	for _, disk := range d.Disks {
		d.SetAttribute.OutGame.AddDisk(disk)
	}
	return true, nil
}

// Panel bonuses use the panel named by the game, including the current six discs.
func (d *DriverDiskSet) PanelBonus(initial, combat AgentAttribute, element string) (bonus AgentAttribute) {
	for name, count := range d.SetMap {
		if count < 4 {
			continue
		}
		rule, _ := d.FullDriverInfos.GetInfo(name)
		for _, threshold := range rule.PanelBonuses {
			if threshold.Applies(initial, combat, element) {
				bonus.Add(threshold.Bonus)
			}
		}
	}
	for _, threshold := range d.TriggeredPanel {
		if threshold.Applies(initial, combat, element) {
			bonus.Add(threshold.Bonus)
		}
	}
	return bonus
}

type PanelBonus struct {
	Stat    string         `yaml:"stat,omitempty" json:"stat,omitempty"`
	Minimum float64        `yaml:"at_least,omitempty" json:"atLeast,omitempty"`
	Element string         `yaml:"element,omitempty" json:"element,omitempty"`
	Bonus   AgentAttribute `yaml:"in_game" json:"inGame"`
}

func (t PanelBonus) Applies(initial, combat AgentAttribute, element string) bool {
	if t.Element != "" && t.Element != element {
		return false
	}
	switch t.Stat {
	case "higher_initial_attack":
		return initial.Attack > t.Minimum
	case "initial_defense":
		return initial.Defense >= t.Minimum
	case "anomaly_mastery":
		return combat.AnomalyMastery*(1+combat.AnomalyMasteryBonus) >= t.Minimum
	case "combat_anomaly_proficiency":
		return combat.AnomalyProficiency >= t.Minimum
	case "combat_critical_rate":
		return combat.CriticalRate >= t.Minimum
	case "":
		return true
	default:
		return false
	}
}

func (this *DriverDiskSet) ParseOutGame() error {
	for name, count := range this.SetMap {
		info, _ := this.FullDriverInfos.GetInfo(name)

		if count >= 2 {
			this.SetAttribute.OutGame.Add(info.Piece2.OutGame)
			this.SetAttribute.InGame.Add(info.Piece2.InGame)
		}
		if count >= 4 {
			this.SetAttribute.OutGame.Add(info.Piece4.OutGame)

			this.SetAttribute.InGame.Add(info.Piece4.InGame)
		}
	}
	return nil
}

type DriverSetAttribute struct {
	FourTrigger        *FourPieceTrigger  `yaml:"four_trigger,omitempty" json:"fourTrigger,omitempty"`
	AdditionalTriggers []FourPieceTrigger `yaml:"additional_triggers,omitempty" json:"additionalTriggers,omitempty"`
	PanelBonuses       []PanelBonus       `yaml:"panel_bonuses,omitempty" json:"panelBonuses,omitempty"`
	Source             string             `yaml:"source,omitempty" json:"source,omitempty"`
	Note               string             `yaml:"note,omitempty" json:"note,omitempty"`
	BuffSpecialty      string             `yaml:"buff_specialty,omitempty" json:"buff_specialty,omitempty"`
	Name               string             `yaml:"name,omitempty" json:"name,omitempty"`
	Piece2             CommonAttribute    `yaml:"piece2,omitempty" json:"piece2,omitempty"`
	Scoped             []ScopedBonus      `yaml:"scoped,omitempty" json:"scoped,omitempty"`
	Daze               []ScopedBonus      `yaml:"daze,omitempty" json:"daze,omitempty"`
	Piece4             CommonAttribute    `yaml:"piece4,omitempty" json:"piece4,omitempty"`
}

// A single window keeps the set name as its user-setting key. Independent
// windows have separate namespaced keys and may be set or reset independently.
func (s DriverSetAttribute) Triggers() iter.Seq2[string, *FourPieceTrigger] {
	return func(yield func(string, *FourPieceTrigger) bool) {
		if s.FourTrigger != nil && !yield(s.Name, s.FourTrigger) {
			return
		}
		for i := range s.AdditionalTriggers {
			t := &s.AdditionalTriggers[i]
			if !yield(s.Name+"/"+t.Key, t) {
				return
			}
		}
	}
}

type DriverDiskMainStat struct {
	HP           float64 `yaml:"hp,omitempty" json:"hp,omitempty"`                       // 生命值
	HPBonus      float64 `yaml:"hp_bonus,omitempty" json:"hp_bonus,omitempty"`           // 生命加成
	Attack       float64 `yaml:"attack,omitempty" json:"attack,omitempty"`               // 攻击力
	Defense      float64 `yaml:"defense,omitempty" json:"defense,omitempty"`             // 防御值
	DefenseBonus float64 `yaml:"defense_bonus,omitempty" json:"defense_bonus,omitempty"` // 防御加成

	CriticalDamage     float64 `yaml:"critical_damage,omitempty" json:"critical_damage,omitempty"`         // 暴击伤害
	CriticalRate       float64 `yaml:"critical_rate,omitempty" json:"critical_rate,omitempty"`             // 暴击率
	AnomalyProficiency float64 `yaml:"anomaly_proficiency,omitempty" json:"anomaly_proficiency,omitempty"` // 异常精通

	CommonDamageBonus   float64 `yaml:"common_damage_bonus,omitempty" json:"common_damage_bonus,omitempty"` // 伤害加成
	IceDamageBonus      float64 `yaml:"ice_damage_bonus,omitempty" json:"ice_damage_bonus,omitempty"`       // 冰属性伤害加成
	WindDamageBonus     float64 `yaml:"wind_damage_bonus,omitempty" json:"wind_damage_bonus,omitempty"`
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

	AttackBonus      float64 `yaml:"attack_bonus,omitempty" json:"attack_bonus,omitempty"`           // 攻击加成
	PenetrationRadio float64 `yaml:"penetration_radio,omitempty" json:"penetration_radio,omitempty"` // 穿透率

	AnomalyMasteryBonus float64 `yaml:"anomaly_mastery_bonus,omitempty" json:"anomaly_mastery_bonus,omitempty"` // 异常掌控加成
	EnergyRegen         float64 `yaml:"energy_regen,omitempty" json:"energy_regen,omitempty"`                   // 能量回复
	Impact              float64 `yaml:"impact,omitempty" json:"impact,omitempty"`                               // 冲击力
}

func (d *DriverDiskMainStat) Add(other DriverDiskMainStat) {
	d.HP += other.HP
	d.Attack += other.Attack
	d.Defense += other.Defense
	d.CriticalDamage += other.CriticalDamage
	d.CriticalRate += other.CriticalRate
	d.AnomalyProficiency += other.AnomalyProficiency

	d.CommonDamageBonus += other.CommonDamageBonus
	d.IceDamageBonus += other.IceDamageBonus
	d.WindDamageBonus += other.WindDamageBonus
	d.ElectricDamageBonus += other.ElectricDamageBonus
	d.PhysicalDamageBonus += other.PhysicalDamageBonus
	d.FireDamageBonus += other.FireDamageBonus
	d.EtherDamageBonus += other.EtherDamageBonus

	d.CommonSheerDamageBonus += other.CommonSheerDamageBonus
	d.IceSheerDamageBonus += other.IceSheerDamageBonus
	d.ElectricSheerDamageBonus += other.ElectricSheerDamageBonus
	d.PhysicalSheerDamageBonus += other.PhysicalSheerDamageBonus
	d.FireSheerDamageBonus += other.FireSheerDamageBonus
	d.EtherSheerDamageBonus += other.EtherSheerDamageBonus

	d.AttackBonus += other.AttackBonus
	d.HPBonus += other.HPBonus

	d.PenetrationRadio += other.PenetrationRadio
	d.AnomalyMasteryBonus += other.AnomalyMasteryBonus
	d.EnergyRegen += other.EnergyRegen
}

type DriverDiskSubStat struct {
	Attack      float64 `yaml:"attack,omitempty" json:"attack,omitempty"`             // 攻击力
	AttackBonus float64 `yaml:"attack_bonus,omitempty" json:"attack_bonus,omitempty"` // 攻击加成
	Penetration float64 `yaml:"penetration,omitempty" json:"penetration,omitempty"`   // 穿透值

	CriticalDamage float64 `yaml:"critical_damage,omitempty" json:"critical_damage,omitempty"` // 暴击伤害
	CriticalRate   float64 `yaml:"critical_rate,omitempty" json:"critical_rate,omitempty"`     // 暴击率

	AnomalyProficiency  float64 `yaml:"anomaly_proficiency,omitempty" json:"anomaly_proficiency,omitempty"`     // 异常精通
	AnomalyMasteryBonus float64 `yaml:"anomaly_mastery_bonus,omitempty" json:"anomaly_mastery_bonus,omitempty"` // 异常掌控加成
	AnomalyMastery      float64 `yaml:"anomaly_mastery,omitempty" json:"anomaly_mastery,omitempty"`             // 异常掌控
	Defense             float64 `yaml:"defense,omitempty" json:"defense,omitempty"`                             // 防御值
	DefenseBonus        float64 `yaml:"defense_bonus,omitempty" json:"defense_bonus,omitempty"`                 // 防御加成

	HP      float64 `yaml:"hp,omitempty" json:"hp,omitempty"`             // 生命值
	HPBonus float64 `yaml:"hp_bonus,omitempty" json:"hp_bonus,omitempty"` // 生命值

}

func (d *DriverDiskSubStat) Add(other DriverDiskSubStat) {
	d.Attack += other.Attack
	d.AttackBonus += other.AttackBonus
	d.Penetration += other.Penetration
	d.CriticalDamage += other.CriticalDamage
	d.CriticalRate += other.CriticalRate
	d.AnomalyProficiency += other.AnomalyProficiency
	d.AnomalyMasteryBonus += other.AnomalyMasteryBonus
	d.Defense += other.Defense
	d.DefenseBonus += other.DefenseBonus

	d.HP += other.HP
	d.HPBonus += other.HPBonus

}
