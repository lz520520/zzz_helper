package calc

import (
	"zzz_helper/modules/zzz/data"
	"zzz_helper/modules/zzz/models"
)

// Game level factors, indexed by combatant level. Source:
// github.com/frzyc/genshin-optimizer/blob/master/libs/zzz/formula/src/data/common/dmg.ts
var defenseLevels = [...]float64{0, 50, 54, 58, 62, 66, 71, 76, 82, 88, 94, 100, 107, 114, 121, 129, 137, 145, 153, 162, 172, 181, 191, 201, 211, 222, 233, 245, 256, 268, 281, 293, 306, 319, 333, 347, 361, 375, 390, 405, 421, 436, 452, 469, 485, 502, 519, 537, 555, 573, 592, 610, 629, 649, 669, 689, 709, 730, 751, 772, 794}

func DefenseLevelFactor(level int) float64 {
	if level <= 0 || level >= 60 {
		return defenseLevels[60]
	}
	return defenseLevels[level]
}

func DefenseCalc(param models.DefenseParam) float64 {
	if param.PenetrationRadio > 1 {
		param.PenetrationRadio = 1
	}
	if param.DefenseReduction > 1 {
		param.DefenseReduction = 1
	}
	monsterBasicDefense := param.MonsterBaseDefense / 50 * DefenseLevelFactor(param.MonsterLevel)
	monsterValidDefense := monsterBasicDefense* // 怪物防御力
		(1-param.PenetrationRadio)* // 穿透率
		(1-param.DefenseReduction) - // 减防
		param.Penetration // 穿透值
	if monsterValidDefense < 0 {
		monsterValidDefense = 0
	}

	return param.LevelBase / (monsterValidDefense + param.LevelBase)
}

func DefensePenetrationImprove(param models.DefenseParam) float64 {
	out1 := DefenseCalc(param)
	param.Penetration += data.BaseDriverDiskSubStat.Penetration
	out2 := DefenseCalc(param)
	return out2/out1 - 1
}
