package models

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"

	"gopkg.in/yaml.v3"
)

type DriverDiskStat struct {
	Name     string             `yaml:"name,omitempty"`
	Position int                `yaml:"position,omitempty"`
	Main     DriverDiskMainStat `yaml:"main,omitempty"` // 主词条
	Sub      DriverDiskSubStat  `yaml:"sub,omitempty"`  // 副词条
}

func (d *DriverDiskStat) Hash() string {
	b, _ := yaml.Marshal(d)
	hash := md5.Sum(b)
	hashStr := hex.EncodeToString(hash[:])
	return hashStr
}

func (d *DriverDiskStat) Add(other DriverDiskStat) {
	d.Main.Add(other.Main)
	d.Sub.Add(other.Sub)
}

type DriverDiskSet struct {
	Disks []DriverDiskStat `yaml:"disks"`

	AttackBonus  float64         `yaml:"attack_bonus"` // 攻击加成
	HPBonus      float64         `yaml:"hp_bonus"`
	SetAttribute CommonAttribute `yaml:"set_attribute"`

	SetMap map[string]int `yaml:"set_map"`

	FullDriverInfos SDriversInfo `yaml:"-"`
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

func (this *DriverDiskSet) ParseInGame(attr AgentAttribute) {
	if count, ok := this.SetMap["折枝剑歌"]; ok {
		if count >= 4 {
			info, _ := this.FullDriverInfos.GetInfo("折枝剑歌")
			if attr.AnomalyMastery >= 115 {
				this.SetAttribute.InGame.CriticalDamage += info.Piece4.InGame.CriticalDamage
			}
			this.SetAttribute.InGame.CriticalRate += info.Piece4.InGame.CriticalRate
		}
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

			if name != "折枝剑歌" {
				this.SetAttribute.InGame.Add(info.Piece4.InGame)
			}
		}
	}
	return nil
}

type SetExtendInfo struct {
	PolarMetal        int // 极地重金属
	PufferElectro     int // 河豚电音
	WoodpeckerElectro int // 啄木鸟电音
	BranchBladeSong   int // 折枝剑歌
	YKRW              int // 云岿如我
}

type DriverSetAttribute struct {
	Name   string          `yaml:"name,omitempty"`
	Piece2 CommonAttribute `yaml:"piece2,omitempty"`
	Piece4 CommonAttribute `yaml:"piece4,omitempty"`
}

type DriverDiskMainStat struct {
	HP           float64 `yaml:"hp,omitempty"`            // 生命值
	HPBonus      float64 `yaml:"hp_bonus,omitempty"`      // 生命加成
	Attack       float64 `yaml:"attack,omitempty"`        // 攻击力
	Defense      float64 `yaml:"defense,omitempty"`       // 防御值
	DefenseBonus float64 `yaml:"defense_bonus,omitempty"` // 防御加成

	CriticalDamage     float64 `yaml:"critical_damage,omitempty"`     // 暴击伤害
	CriticalRate       float64 `yaml:"critical_rate,omitempty"`       // 暴击率
	AnomalyProficiency float64 `yaml:"anomaly_proficiency,omitempty"` // 异常精通

	CommonDamageBonus   float64 `yaml:"common_damage_bonus,omitempty"`   // 伤害加成
	IceDamageBonus      float64 `yaml:"ice_damage_bonus,omitempty"`      // 冰属性伤害加成
	ElectricDamageBonus float64 `yaml:"electric_damage_bonus,omitempty"` // 电属性伤害加成
	PhysicalDamageBonus float64 `yaml:"physical_damage_bonus,omitempty"` // 物理属性伤害加成
	FireDamageBonus     float64 `yaml:"fire_damage_bonus,omitempty"`     // 火属性伤害加成
	EtherDamageBonus    float64 `yaml:"ether_damage_bonus,omitempty"`    // 以太伤害加成

	CommonSheerDamageBonus   float64 `yaml:"common_sheer_damage_bonus,omitempty"`   // 贯穿伤害加成
	IceSheerDamageBonus      float64 `yaml:"ice_sheer_damage_bonus,omitempty"`      // 贯穿冰属性伤害加成
	ElectricSheerDamageBonus float64 `yaml:"electric_sheer_damage_bonus,omitempty"` // 贯穿电属性伤害加成
	PhysicalSheerDamageBonus float64 `yaml:"physical_sheer_damage_bonus,omitempty"` // 贯穿物理属性伤害加成
	FireSheerDamageBonus     float64 `yaml:"fire_sheer_damage_bonus,omitempty"`     // 贯穿火属性伤害加成
	EtherSheerDamageBonus    float64 `yaml:"ether_sheer_damage_bonus,omitempty"`    // 贯穿以太伤害加成

	AttackBonus      float64 `yaml:"attack_bonus,omitempty"`      // 攻击加成
	PenetrationRadio float64 `yaml:"penetration_radio,omitempty"` // 穿透率

	AnomalyMasteryBonus float64 `yaml:"anomaly_mastery_bonus,omitempty"` // 异常掌控加成
	EnergyRegen         float64 `yaml:"energy_regen,omitempty"`          // 能量回复
	Impact              float64 `yaml:"impact,omitempty"`                // 冲击力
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
	Attack      float64 `yaml:"attack,omitempty"`       // 攻击力
	AttackBonus float64 `yaml:"attack_bonus,omitempty"` // 攻击加成
	Penetration float64 `yaml:"penetration,omitempty"`  // 穿透值

	CriticalDamage float64 `yaml:"critical_damage,omitempty"` // 暴击伤害
	CriticalRate   float64 `yaml:"critical_rate,omitempty"`   // 暴击率

	AnomalyProficiency  float64 `yaml:"anomaly_proficiency,omitempty"`   // 异常精通
	AnomalyMasteryBonus float64 `yaml:"anomaly_mastery_bonus,omitempty"` // 异常掌控加成
	AnomalyMastery      float64 `yaml:"anomaly_mastery,omitempty"`       // 异常掌控
	Defense             float64 `yaml:"defense,omitempty"`               // 防御值
	DefenseBonus        float64 `yaml:"defense_bonus,omitempty"`         // 防御加成

	HP      float64 `yaml:"hp,omitempty"`       // 生命值
	HPBonus float64 `yaml:"hp_bonus,omitempty"` // 生命值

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

type DiskCollection struct {
	Disk1 []DriverDiskStat
	Disk2 []DriverDiskStat
	Disk3 []DriverDiskStat
	Disk4 []DriverDiskStat
	Disk5 []DriverDiskStat
	Disk6 []DriverDiskStat
}
