package models

import (
	"fmt"
	"math"
)

// Promotion stages are 0..5. At the five breakpoints a level alone can describe
// either side of the promotion. An unspecified stage uses the unpromoted side.
func TrainingStage(level int, promotion *int) (int, error) {
	if level < 1 || level > 60 {
		return 0, fmt.Errorf("养成等级须为 1 至 60")
	}
	low, high := (level-1)/10, min(level/10, 5)
	if promotion == nil {
		return low, nil
	}
	if *promotion < low || *promotion > high {
		return 0, fmt.Errorf("%d 级的突破阶段须在 %d 至 %d 之间", level, low, high)
	}
	return *promotion, nil
}

type AgentGrowth struct {
	Base      AgentAttribute   `yaml:"base"`
	PerLevel  AgentAttribute   `yaml:"per_level"`
	Promotion []AgentAttribute `yaml:"promotion"`
	Core      []AgentAttribute `yaml:"core"`
}

type SheerConversion struct {
	Attack float64 `yaml:"attack"`
	HP     float64 `yaml:"hp"`
}

func (s SheerConversion) From(panel AgentAttribute) float64 {
	return math.Floor(panel.Attack*s.Attack+1e-8) + math.Floor(panel.HP*s.HP+1e-8)
}

type CoreWindow struct {
	Condition     string           `yaml:"condition" json:"condition"`
	DefaultActive bool             `yaml:"default_active" json:"defaultActive"`
	Levels        []AgentAttribute `yaml:"levels" json:"levels"`
	RankBonuses   map[int]AgentAttribute `yaml:"rank_bonuses,omitempty" json:"rankBonuses,omitempty"`
}

// Calculate the character's own panel before adding a W-engine or discs. Flat
// base stats are truncated before summing other sources, as in the game record.
func (g AgentGrowth) At(level int, promotion *int, core int) (AgentAttribute, error) {
	stage, err := TrainingStage(level, promotion)
	if err != nil {
		return AgentAttribute{}, err
	}
	if len(g.Promotion) != 6 || len(g.Core) != 7 || core < 0 || core > 6 {
		return AgentAttribute{}, fmt.Errorf("角色成长需六档突破和基础至 F 的七档核心技")
	}
	a := g.Base
	a.Add(g.PerLevel.Scaled(float64(level - 1)))
	a.Add(g.Promotion[stage])
	a.Add(g.Core[core])
	a.HP, a.Attack, a.Defense = math.Floor(a.HP+1e-8), math.Floor(a.Attack+1e-8), math.Floor(a.Defense+1e-8)
	return a, nil
}

type EngineGrowth struct {
	Base      AgentAttribute `yaml:"base" json:"base"`
	Secondary AgentAttribute `yaml:"secondary" json:"secondary"`
}

func EngineTrainingStage(level int, promotion *int) (int, error) {
	if level == 0 {
		if promotion != nil && *promotion != 0 {
			return 0, fmt.Errorf("初始音擎的突破阶段须为 0")
		}
		return 0, nil
	}
	return TrainingStage(level, promotion)
}

// Level and promotion contributions are additive. The encyclopedia lists the
// initial panel separately from the level-10 through level-60 promotion rows.
// Level table: github.com/frzyc/genshin-optimizer/blob/master/libs/zzz/stats/src/wengine.ts
var engineLevelBonus = [...]int{
	0, 1568, 3136, 4705, 6273, 7841, 9409, 10977, 12545, 14114, 15682, 17250, 18818, 20386, 21954, 23523,
	25091, 26659, 28227, 29795, 31363, 32932, 34500, 36068, 37636, 39204, 40772, 42341, 43909, 45477,
	47045, 48613, 50181, 51750, 53318, 54886, 56454, 58022, 59590, 61159, 62727, 64295, 65863, 67431,
	68999, 70568, 72136, 73704, 75272, 76840, 78408, 79977, 81545, 83113, 84681, 86249, 87817, 89386,
	90954, 92522, 94090,
}

func (g EngineGrowth) At(level int, promotion *int) (AgentAttribute, error) {
	stage, err := EngineTrainingStage(level, promotion)
	if err != nil {
		return AgentAttribute{}, err
	}
	base := g.Base.Scaled(float64(10000+engineLevelBonus[level]+8922*stage) / 10000)
	base.Attack, base.Defense = math.Floor(base.Attack+1e-8), math.Floor(base.Defense+1e-8)
	base.Add(g.Secondary.Scaled(float64(10+3*stage) / 10))
	base.AnomalyProficiency = math.Floor(base.AnomalyProficiency + 1e-8)
	return base, nil
}
