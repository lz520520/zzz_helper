package calc

import models2 "zzz_helper/modules/zzz/models"

// OutGamePanel is shared by the empty-slot preview and all damage calculations.
func OutGamePanel(param models2.DamageParam) (models2.AgentAttribute, models2.AgentAttribute) {
	/*
	   局外
	*/
	// 局外白值计算
	// 代理人基本属性 + 武器属性 + 核心被动属性 + 影画加成
	baseAttribute := param.AgentInfo.Attribute
	baseAttribute.Add(param.WeaponEngine.OutGame)
	baseAttribute.Add(param.WeaponEngine.PassiveOutGame)
	baseAttribute.Add(param.AgentInfo.CorePassive.OutGame)
	for _, s := range param.AgentInfo.Stars {
		if s.Level <= param.AgentInfo.Star {
			baseAttribute.Add(s.OutGame)
		}
	}

	agentOutGameAttribute := models2.AgentAttribute{}
	agentOutGameAttribute.Add(baseAttribute)

	// 代理人黄值计算
	// 白值 + 驱动盘属性 + 驱动盘套装属性
	// 驱动盘套装
	agentOutGameAttribute.Add(param.DriverDisks.SetAttribute.OutGame)
	agentOutGameAttribute.Add(param.TestData.Attribute.OutGame)
	agentOutGameAttribute.AddDisk(param.TestData.Disk)

	// 计算局外黄字
	agentOutGameAttribute.Attack = baseAttribute.Attack*agentOutGameAttribute.AttackBonus +
		agentOutGameAttribute.Attack

	agentOutGameAttribute.HP = baseAttribute.HP*agentOutGameAttribute.HPBonus +
		agentOutGameAttribute.HP

	agentOutGameAttribute.AnomalyMastery = baseAttribute.AnomalyMastery*agentOutGameAttribute.AnomalyMasteryBonus +
		agentOutGameAttribute.AnomalyMastery

	agentOutGameAttribute.Impact += baseAttribute.Impact * agentOutGameAttribute.ImpactBonus
	agentOutGameAttribute.EnergyRegen += baseAttribute.EnergyRegen * agentOutGameAttribute.EnergyRegenBonus
	agentOutGameAttribute.Defense = baseAttribute.Defense*agentOutGameAttribute.DefenseBonus +
		agentOutGameAttribute.Defense
	agentOutGameAttribute.CriticalRate += param.AgentInfo.Features.CritDamageToRate * agentOutGameAttribute.CriticalDamage
	if param.AgentInfo.Features.Attribute2Sheer != nil {
		agentOutGameAttribute.SheerForce += param.AgentInfo.Features.Attribute2Sheer(agentOutGameAttribute)
	}

	return baseAttribute, agentOutGameAttribute
}

func DamageCalc(param models2.DamageParam, inGameAttrFilter func(attr models2.AgentAttribute) bool) (*models2.DamageCalcResult, error) {
	hitElement := param.HitElement
	if hitElement == "" {
		hitElement = param.Attribute
	}
	baseAttribute, agentOutGameAttribute := OutGamePanel(param)
	// 代理人局内面板 + 影画  + 武器属性 + 核心被动属性 + 驱动盘套装
	agentInGameAttribute := models2.AgentAttribute{}
	agentInGameAttribute.AddWithoutBonus(agentOutGameAttribute)
	agentInGameAttribute.Add(param.WeaponEngine.InGame)
	agentInGameAttribute.Add(param.AgentInfo.CorePassive.InGame)
	agentInGameAttribute.Add(param.DriverDisks.SetAttribute.InGame)

	for _, s := range param.AgentInfo.Stars {
		if s.Level <= param.AgentInfo.Star {
			agentInGameAttribute.Add(s.InGame)
		}
	}
	agentInGameAttribute.Add(param.TestData.Attribute.InGame)
	for _, effect := range param.TeamThresholds {
		if effect.Applies(agentOutGameAttribute, agentInGameAttribute, hitElement) {
			agentInGameAttribute.Add(effect.Bonus)
		}
	}
	for _, effect := range param.CombatEffects {
		if !effect.Rule.CombatInput && effect.Applies(param.HitMove, hitElement, param.Aftershock) {
			agentInGameAttribute.Add(effect.Rule.Bonus.Scaled(effect.Amount(agentOutGameAttribute)))
		}
	}
	agentInGameAttribute.Add(param.DriverDisks.PanelBonus(agentOutGameAttribute, agentInGameAttribute, param.Attribute))
	for _, threshold := range param.WeaponEngine.Thresholds {
		if threshold.Applies(agentOutGameAttribute, agentInGameAttribute, param.Attribute) {
			agentInGameAttribute.Add(threshold.Bonus)
		}
	}

	agentInGameAttribute.Impact += agentOutGameAttribute.Impact * agentInGameAttribute.ImpactBonus
	agentInGameAttribute.EnergyRegen += agentOutGameAttribute.EnergyRegen * agentInGameAttribute.EnergyRegenBonus
	// Read one snapshot. A derived buff cannot recursively feed its own input.
	triggerPanel := agentInGameAttribute
	triggerPanel.AnomalyMastery *= 1 + triggerPanel.AnomalyMasteryBonus
	for _, effect := range param.CombatEffects {
		if effect.Rule.CombatInput && effect.Applies(param.HitMove, hitElement, param.Aftershock) {
			agentInGameAttribute.Add(effect.Rule.Bonus.Scaled(effect.Amount(triggerPanel)))
		}
	}
	rawCriticalRate := agentInGameAttribute.CriticalRate
	agentInGameAttribute.Fix(models2.CriticalRateCap(param.AgentInfo.Specialty))
	agentInGameAttribute.Defense += agentOutGameAttribute.Defense * agentInGameAttribute.DefenseBonus

	if inGameAttrFilter != nil && !inGameAttrFilter(agentInGameAttribute) {
		return &models2.DamageCalcResult{}, nil
	}
	//data1, _ = json.MarshalIndent(agentInGameAttribute, "", "  ")

	//fmt.Printf("in: %s\n", string(data1))
	damage := models2.Damage{
		Attack:                 agentInGameAttribute.Attack + agentInGameAttribute.AttackBonus*agentOutGameAttribute.Attack,
		DamageMultiplier:       param.TestData.DamageMultiplier,
		CriticalDamage:         agentInGameAttribute.CriticalDamage,
		CriticalRate:           agentInGameAttribute.CriticalRate,
		DamageResistance:       agentInGameAttribute.DamageResistance,
		CommonDamageBonus:      agentInGameAttribute.CommonDamageBonus,
		CommonSheerDamageBonus: agentInGameAttribute.CommonSheerDamageBonus,
		//DefenseReduction:     1 - agentInGameAttribute.DefenseReduction,
		StunDamageMultiplier: 1.5 + agentInGameAttribute.StunDamageMultiplier,
		AnomalyProficiency:   agentInGameAttribute.AnomalyProficiency,

		AnomalyMastery: agentInGameAttribute.AnomalyMastery + agentInGameAttribute.AnomalyMasteryBonus*agentInGameAttribute.AnomalyMastery,

		HP:         agentInGameAttribute.HP + agentInGameAttribute.HPBonus*agentOutGameAttribute.HP,
		SheerForce: agentInGameAttribute.SheerForce,
	}
	// 贯穿力转模
	if param.AgentInfo.Features.Attribute2Sheer != nil {
		convert := param.AgentInfo.Features.Attribute2Sheer
		agentInGameAttribute.SheerForce += convert(models2.AgentAttribute{HP: damage.HP, Attack: damage.Attack}) - convert(agentOutGameAttribute)
		damage.SheerForce = agentInGameAttribute.SheerForce
	}

	//减防计算
	if param.AgentInfo.Specialty == models2.SpecialtyRupture {
		damage.DefenseReduction = 1
	} else {
		ignore := agentInGameAttribute.DefenseReduction
		if param.AgentInfo.Specialty == models2.SpecialtyArmorer && hitElement == models2.AttrFire {
			ignore += agentInGameAttribute.FireSharpIgnore
		}
		damage.DefenseReduction = DefenseCalc(models2.DefenseParam{
			MonsterLevel:       param.TestData.MonsterLevel,
			LevelBase:          param.TestData.LevelBase,
			MonsterBaseDefense: param.TestData.MonsterBaseDefense,
			DefenseReduction:   ignore,
			PenetrationRadio:   agentInGameAttribute.PenetrationRadio,
			Penetration:        agentInGameAttribute.Penetration,
		})
	}

	// 属性增伤计算
	damageBonus := 0.0
	sheerDamageBonus := 0.0
	switch hitElement {
	case models2.AttrIce:
		damageBonus = agentInGameAttribute.IceDamageBonus
		sheerDamageBonus = agentInGameAttribute.IceSheerDamageBonus
	case models2.AttrElectric:
		damageBonus = agentInGameAttribute.ElectricDamageBonus
		sheerDamageBonus = agentInGameAttribute.ElectricSheerDamageBonus
	case models2.AttrPhysical:
		damageBonus = agentInGameAttribute.PhysicalDamageBonus
		sheerDamageBonus = agentInGameAttribute.PhysicalSheerDamageBonus
	case models2.AttrFire:
		damageBonus = agentInGameAttribute.FireDamageBonus
		sheerDamageBonus = agentInGameAttribute.FireSheerDamageBonus
	case models2.AttrWind:
		damageBonus = agentInGameAttribute.WindDamageBonus
	case models2.AttrLumiflux:
		damageBonus = agentInGameAttribute.LumifluxDamageBonus
	case models2.AttrEther:
		damageBonus = agentInGameAttribute.EtherDamageBonus
		sheerDamageBonus = agentInGameAttribute.EtherSheerDamageBonus
	}
	damage.CommonDamageBonus += damageBonus
	damage.CommonSheerDamageBonus += sheerDamageBonus
	//damage.CriticalRate = 1
	// 输出计算
	// 爆伤 = (1 + CriticalDamage) * CriticalRate + 1 * (1-CriticalRate) =  CriticalDamage * CriticalRate + 1
	var output float64
	switch param.AgentInfo.Specialty {
	case models2.SpecialtyArmorer:
		cr, cd := damage.CriticalRate, agentInGameAttribute.SharpCritDamage
		// A second critical roll is possible only after a guaranteed first crit.
		critical := (1 + min(cr, 1)*cd) * (1 + max(0, cr-1)*cd)
		sharpBonus := 0.0
		if hitElement == models2.AttrFire {
			sharpBonus = agentInGameAttribute.FireSharpBonus
		} else if hitElement == models2.AttrElectric {
			sharpBonus = agentInGameAttribute.ElectricSharpBonus
		}
		output = agentInGameAttribute.Defense * damage.DamageMultiplier * critical *
			(1 + damage.CommonDamageBonus) * (1 + sharpBonus) *
			(1 - damage.DamageResistance) * damage.DefenseReduction
	case models2.SpecialtyRupture:
		output = damage.SheerForce *
			damage.DamageMultiplier *
			(damage.CriticalDamage*damage.CriticalRate + 1) *
			(1 - damage.DamageResistance) *
			(1 + damage.CommonDamageBonus) *
			(1 + damage.CommonSheerDamageBonus) *
			damage.DefenseReduction
	case models2.SpecialtyAnomaly:
		reaction := 0.0
		switch param.TestData.AnomalyReaction {
		case "disorder":
			reaction = agentInGameAttribute.DisorderDamageBonus
		case "abloom":
			reaction = agentInGameAttribute.AbloomDamageBonus
		case "wind", "turbulence", "weathering":
			if hitElement == "wind" {
				reaction = agentInGameAttribute.WindReactionBonus
			}
		}
		// Game formula per unit of reaction coefficient, with the wearer's own
		// level. See genshin-optimizer/libs/zzz/formula/src/data/common/prep.ts.
		levelFactor := 1 + float64(max(1, param.TestData.AgentLevel)-1)/59
		coefficient := 1.0
		if source := param.TestData.ReactionCoefficient; source != nil {
			coefficient = *source + agentInGameAttribute.ReactionCoefficientAdd
		}
		output = damage.Attack *
			damage.DamageMultiplier * coefficient *
			(damage.AnomalyProficiency / 100) * levelFactor *
			(1 - damage.DamageResistance) *
			(1 + damage.CommonDamageBonus) * (1 + agentInGameAttribute.AnomalyDamageBonus + reaction) *
			(1 + min(1, max(0, agentInGameAttribute.AnomalyCritRate))*agentInGameAttribute.AnomalyCritDamage) *
			damage.DefenseReduction
	default:
		hitBase := damage.Attack
		switch param.HitScaleStat {
		case "hp":
			hitBase = damage.HP
		case "anomaly_proficiency":
			hitBase = damage.AnomalyProficiency
		}
		output = hitBase *
			damage.DamageMultiplier *
			(damage.CriticalDamage*damage.CriticalRate + 1) *
			(1 - damage.DamageResistance) *
			(1 + damage.CommonDamageBonus) *
			damage.DefenseReduction
	}

	if agentInGameAttribute.VeilVulnerabilityCap > 0 {
		output *= min(damage.StunDamageMultiplier, 1+agentInGameAttribute.VeilVulnerabilityCap)
	} else if param.Stun {
		output = output * damage.StunDamageMultiplier
	} else {
		output *= 1 + agentInGameAttribute.UnstunnedStunBonus
	}
	output *= 1 + agentInGameAttribute.DamageTakenBonus
	output *= 1 + agentInGameAttribute.FinalDamageBonus
	return &models2.DamageCalcResult{
		CombatEffectInput: triggerPanel,
		RawCriticalRate:   rawCriticalRate,
		Output:            output,
		OutGameAttr:       agentOutGameAttribute,
		InGameAttr:        agentInGameAttribute,
		BaseAttr:          baseAttribute,
		Damage:            damage,
	}, nil
}

func DamageExpect(improve float64, damageBonus float64) (outDamageBonus float64) {
	outDamageBonus = damageBonus/improve - 1
	return
}
