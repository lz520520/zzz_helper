package lab

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"zzz_helper/modules/zzz/calc"
	"zzz_helper/modules/zzz/models"
)

type SupportEngine struct {
	Name       string `json:"name"`
	Rank       int    `json:"rank,omitempty"`
	Level      int    `json:"level,omitempty"`
	LevelKnown bool   `json:"levelKnown,omitempty"`
	Promotion  *int   `json:"promotion,omitempty"`
}

type SupportSlot struct {
	Slot int    `json:"slot"`
	ID   string `json:"id"`
}

type EngineView struct {
	SupportEngine
	Attributes *models.AgentAttribute `json:"attributes,omitempty"`
	Icon       string                 `json:"icon,omitempty"`
	Rarity     string                 `json:"rarity,omitempty"`
	Specialty  string                 `json:"specialty,omitempty"`
	Detail     *EngineDetail          `json:"detail,omitempty"`
}

type SupportLoadout struct {
	PanelInputs      []SupportPanelInput    `json:"panelInputs,omitempty"`
	OutGameBuff      *models.AgentAttribute `json:"outGameBuff,omitempty"`
	Potential        *int                   `json:"potential,omitempty"`
	MaxPotential     int                    `json:"maxPotential,omitempty"`
	CombatWindows    []WindowState          `json:"combatWindows,omitempty"`
	EngineConditions []TriggerPreview       `json:"engineConditions,omitempty"`
	SetTriggerRules  []TriggerPreview       `json:"setTriggerRules,omitempty"`
	SetWearerCrit    *float64               `json:"setWearerCrit,omitempty"`
	EffectivePlan    *EffectivePlan         `json:"effectivePlan,omitempty"`
	EffectiveHits    *AffixHits             `json:"effectiveHits,omitempty"`
	Name             string                 `json:"name"`
	Mode             string                 `json:"mode,omitempty"`
	Rank             int                    `json:"rank"`
	Engine           EngineView             `json:"engine"`
	Discs            [6]*Disc               `json:"discs"`
	Sets             map[string]int         `json:"sets"`
	Set              string                 `json:"set,omitempty"`
	Effects          []TeamEffect           `json:"effects,omitempty"`
	Warnings         []string               `json:"warnings,omitempty"`
}

type TeamPreview struct {
	party              []Agent
	engineEffects      map[string]TeamEffect
	attackAlly         bool
	Members            []SupportLoadout `json:"members"`
	Effects            []TeamEffect     `json:"effects,omitempty"`
	Warnings           []string         `json:"warnings,omitempty"`
	incomplete         string
	teamSets           map[string]bool
	uniqueRoleEffects  map[string]bool
	setTriggerStrength map[string]float64
	reserved           map[string]string
	imported           map[string]bool
}

func wornEngine(a Agent) EngineView {
	w := EngineView{SupportEngine: SupportEngine{Name: a.Engine, Rank: a.EngineRank, Level: a.EngineLevel, LevelKnown: a.EngineLevelKnown, Promotion: a.EnginePromotion}, Icon: a.EngineIcon, Rarity: a.EngineRarity, Detail: a.EngineDetail}
	if a.EngineDetail != nil {
		w.Specialty = a.EngineDetail.Specialty
	}
	return w
}

// Use properties measured at the requested level. Refinement changes the passive text.
func (c *Catalog) supportEngine(a Agent, t Support, roster []Agent) (EngineView, error) {
	w := wornEngine(a)
	choice := t.EngineOverride
	if t.Mode == "" && choice == nil {
		choice = &SupportEngine{Name: t.Engine, Rank: t.EngineRank}
	}
	if choice != nil {
		if choice.Rank < 0 || choice.Rank > 5 || choice.Level < 0 || choice.Level > 60 {
			return w, fmt.Errorf("音擎等级或阶段超出范围")
		}
		w = EngineView{SupportEngine: *choice}
		if w.Name == "" {
			return EngineView{}, nil
		}
		w.Rank = max(1, w.Rank)
		best := -1
		for _, owner := range roster {
			if owner.Engine != choice.Name || (choice.LevelKnown || choice.Level != 0) && owner.EngineLevel != choice.Level {
				continue
			}
			score := owner.EngineLevel
			if owner.EngineRank == w.Rank {
				score += 100
			}
			if owner.EngineDetail != nil {
				score += 200
			}
			if score <= best {
				continue
			}
			best = score
			w = wornEngine(owner)
			if choice.Promotion != nil {
				if owner.EnginePromotion == nil || *choice.Promotion != *owner.EnginePromotion {
					w.Detail = nil
				}
				w.Promotion = choice.Promotion
			}
			w.LevelKnown = w.LevelKnown || choice.LevelKnown
			w.Rank = max(1, choice.Rank)
			if owner.EngineRank != w.Rank && w.Detail != nil {
				d := *w.Detail
				d.Title, d.Description = "", ""
				w.Detail = &d
			}
		}
	}
	if w.Name != "" {
		w.Rank = max(1, w.Rank)
		if rule := c.Engines.Find(w.Name); rule != nil {
			w.Specialty = rule.Specialty
			if rule.Growth != nil && (w.Level > 0 || w.LevelKnown) {
				attrs, err := rule.Growth.At(w.Level, w.Promotion)
				if err != nil {
					return w, err
				}
				w.Attributes = &attrs
			}
		}
	}
	return w, nil
}

func (p TeamPreview) owner(d Disc) string {
	if owner := p.reserved[d.ID]; owner != "" {
		return owner
	}
	if p.imported[d.Owner] {
		return ""
	}
	return d.Owner
}

func (c *Catalog) enginePanel(a Agent, w EngineView) (models.AgentAttribute, error) {
	var result models.AgentAttribute
	if w.Name == "" {
		return result, nil
	}
	rule := c.Engines.Find(w.Name)
	if rule != nil && rule.Growth != nil && (w.Level > 0 || w.LevelKnown) {
		value, err := rule.Growth.At(w.Level, w.Promotion)
		if err != nil {
			return result, err
		}
		result = value
	} else if w.Detail != nil && len(w.Detail.Main) > 0 && len(w.Detail.Advanced) > 0 {
		values := Stats{}
		for _, group := range [][]EngineStat{w.Detail.Main, w.Detail.Advanced} {
			for _, stat := range group {
				name := strings.TrimPrefix(stat.Name, "基础")
				raw := strings.NewReplacer(",", "", "％", "%").Replace(strings.TrimSpace(stat.Value))
				percent := strings.HasSuffix(raw, "%")
				n, err := strconv.ParseFloat(strings.TrimSuffix(raw, "%"), 64)
				if err != nil {
					return result, fmt.Errorf("音擎%s的%s数值缺失", w.Name, name)
				}
				if percent {
					n /= 100
				}
				key := ""
				for _, d := range StatDefs {
					if d.Label == name && d.Percent == percent {
						key = d.Key
						break
					}
				}
				switch key {
				case "impact":
					key = "impact_bonus"
				case "energy_regen":
					key = "energy_regen_bonus"
				case "":
					return result, fmt.Errorf("音擎%s的进阶属性%s待核实", w.Name, name)
				}
				values[key] += n
			}
		}
		fillStat(&result, values)
	} else {
		return result, fmt.Errorf("缺少音擎「%s」在所选等级的基础与进阶属性", w.Name)
	}
	if rule != nil && rule.Specialty == a.Specialty {
		result.Add(rule.PassivePanel(a.Name, a.Element, max(1, w.Rank)))
	}
	return result, nil
}

func (c *Catalog) supportParameters(a Agent, m SupportLoadout) (models.DamageParam, error) {
	p, _ := c.loadout(a)
	if m.OutGameBuff != nil {
		p.TestData.Attribute.OutGame.Add(*m.OutGameBuff)
	}
	p.DriverDisks.FullDriverInfos = c.Sets
	for _, d := range m.Discs {
		if d == nil {
			continue
		}
		if len(d.Unknown) > 0 {
			return p, fmt.Errorf("%s %d 号位含未识别属性，请先复核该盘", a.Name, d.Slot)
		}
		p.DriverDisks.Disks = append(p.DriverDisks.Disks, d.model())
	}
	if len(p.DriverDisks.Disks) > 0 {
		if _, err := p.DriverDisks.Parse(""); err != nil {
			return p, err
		}
	}
	w := m.Engine
	promotionChanged := (a.EnginePromotion == nil) != (w.Promotion == nil) || a.EnginePromotion != nil && *a.EnginePromotion != *w.Promotion
	if a.Engine != w.Name || a.EngineLevel != w.Level || a.EngineRank != w.Rank || promotionChanged {
		oldStats, err := c.enginePanel(a, wornEngine(a))
		if err != nil {
			return p, err
		}
		newStats, err := c.enginePanel(a, w)
		if err != nil {
			return p, err
		}
		// Calibrated panels already include the equipped engine's white ATK and
		// advanced stat. Apply their difference before yellow stats multiply it.
		outside := p.WeaponEngine.OutGame
		outside.Add(p.WeaponEngine.PassiveOutGame)
		outside.Add(oldStats.Scaled(-1))
		outside.Add(newStats)
		p.WeaponEngine = models.WeaponEngine{}
		if w.Name != "" && w.Specialty == a.Specialty {
			p.WeaponEngine, _ = c.Engines.GetInfo(w.Name, max(1, w.Rank))
		}
		p.WeaponEngine.OutGame, p.WeaponEngine.PassiveOutGame = outside, models.AgentAttribute{}
	}
	return p, nil
}

func (m *SupportLoadout) add(name, condition string, attr models.AgentAttribute) {
	if attr != (models.AgentAttribute{}) {
		m.Effects = append(m.Effects, TeamEffect{Name: name, Condition: condition, Buff: attr})
	}
}

func (m *SupportLoadout) engineBuff(rule models.WeaponEngine, condition, group string, attr models.AgentAttribute) {
	if attr == (models.AgentAttribute{}) {
		return
	}
	e := TeamEffect{Name: m.Engine.Name, Condition: condition, Buff: attr, strength: float64(m.Engine.Rank)}
	if rule.UniqueBuff {
		e.uniqueKey = m.Engine.Name + "/" + group
	}
	m.Effects = append(m.Effects, e)
}

func (p *TeamPreview) combineEffects() {
	highest := map[string]float64{}
	for _, m := range p.Members {
		for _, e := range m.Effects {
			if e.uniqueKey != "" {
				highest[e.uniqueKey] = max(highest[e.uniqueKey], e.strength)
			}
		}
	}
	for i := range p.Members {
		m := &p.Members[i]
		m.Effects = slices.DeleteFunc(m.Effects, func(e TeamEffect) bool {
			if e.uniqueKey == "" {
				return false
			}
			best, exists := highest[e.uniqueKey]
			if !exists || e.strength != best {
				m.Warnings = append(m.Warnings, e.Name+"的同名全队效果已由另一位队友提供")
				return true
			}
			delete(highest, e.uniqueKey)
			return false
		})
		m.Warnings = slices.Compact(m.Warnings)
		for j := range m.Effects {
			if key, ok := strings.CutPrefix(m.Effects[j].uniqueKey, "role/"); ok {
				p.uniqueRoleEffects[key] = true
			}
			if _, ok := strings.CutPrefix(m.Effects[j].uniqueKey, "engine/"); ok {
				p.engineEffects[strings.TrimPrefix(m.Effects[j].uniqueKey, "engine/")] = m.Effects[j]
			}
			if key, ok := strings.CutPrefix(m.Effects[j].uniqueKey, "set/"); ok {
				p.setTriggerStrength[key] = m.Effects[j].strength
			}
			m.Effects[j].uniqueKey = ""
			m.Effects[j].strength = 0
		}
		p.Effects = append(p.Effects, m.Effects...)
		p.Warnings = append(p.Warnings, m.Warnings...)
	}
}

func (c *Catalog) addVanguardBuff(p *TeamPreview, i int, config Support, levels []models.AgentAttribute) error {
	if on, set := config.CombatWindows["花链协议"]; set && !on || p.party[0].Specialty != models.SpecialtyAttack {
		return nil
	}
	m := &p.Members[i]
	level := activeSkillLevels(p.party[i+1])["core_skill"]
	if level < 1 || level > len(levels) {
		m.Warnings = append(m.Warnings, "缺少席德核心技等级，明攻与围杀待核对")
		return nil
	}
	effect := TeamEffect{Name: "花链协议", Condition: "本次受益强攻为正兵，明攻与围杀生效", Buff: levels[level-1]}
	if p.party[i+1].Rank >= 2 {
		effect.Buff.DefenseReduction += .2
	}
	for j, other := range p.Members {
		if i == j || p.party[j+1].Specialty != models.SpecialtyAttack {
			continue
		}
		if other.Mode == "" {
			m.Warnings = append(m.Warnings, "第三位为强攻，请选择其战绩配装以比较两人的初始攻击力")
			return nil
		}
		params, err := c.supportParameters(p.party[j+1], other)
		if err != nil {
			return err
		}
		_, panel := calc.OutGamePanel(params)
		effect.AboveInitialAttack = &panel.Attack
		effect.Condition = fmt.Sprintf("本次配装的初始攻击力须高于%s的 %.2f；同值时正兵归属待确认", other.Name, panel.Attack)
	}
	m.Effects = append(m.Effects, effect)
	return nil
}

// A support's gear follows their own active windows, never their personal
// damage rotation. Keep account estimates ahead of the catalog assumptions.
func (m *SupportLoadout) equipmentEstimates(ally models.AgentInfo, scenario string, settings []EquipmentTriggerSetting) (Weights, []EquipmentTriggerSetting) {
	w := Weights{Agent: m.Name, Scenario: scenarioName(scenario)}
	if m.Mode == "" || len(ally.SupportEngineTriggers)+len(ally.SupportSetTriggers) == 0 {
		return w, settings
	}
	w.Source = "preset"
	resolved := slices.DeleteFunc(slices.Clone(settings), func(s EquipmentTriggerSetting) bool { return s.Source == "preset" })
	add := func(key EquipmentTriggerKey, trigger models.SupportEstimate) {
		if trigger.Window == "" && w.Scenario != "默认" {
			return
		}
		est := trigger.TriggerEstimate
		if trigger.Window != "" && !slices.ContainsFunc(m.CombatWindows, func(state WindowState) bool {
			return state.Name == trigger.Window && state.Active && state.Stacks > 0
		}) {
			est = models.TriggerEstimate{Value: new(float64), Reason: "「" + trigger.Window + "」未生效，本段按未触发计算。"}
		}
		resolved = append(resolved, EquipmentTriggerSetting{key, est, "preset"})
	}
	for key, trigger := range ally.SupportEngineTriggers {
		add(EquipmentTriggerKey{Agent: m.Name, Engine: key}, trigger)
	}
	for key, trigger := range ally.SupportSetTriggers {
		add(EquipmentTriggerKey{Agent: m.Name, Set: key}, trigger)
	}
	return w, resolved
}

func (c *Catalog) resolveTeam(main Agent, in AnalysisInput, roster []Agent, discs []Disc, settings []EquipmentTriggerSetting) (TeamPreview, error) {
	p := TeamPreview{Members: []SupportLoadout{}, teamSets: map[string]bool{}, uniqueRoleEffects: map[string]bool{}, setTriggerStrength: map[string]float64{}, engineEffects: map[string]TeamEffect{}, reserved: map[string]string{}, imported: map[string]bool{}}
	if len(in.Team) > 2 {
		return p, fmt.Errorf("最多选择两位队友")
	}
	byName := map[string]Agent{}
	for _, a := range roster {
		byName[a.Name] = a
	}
	byID := map[string]*Disc{}
	worn := equippedSlots(discs)
	for i := range discs {
		d := &discs[i]
		byID[d.ID] = d
	}
	claims := map[string]string{}
	released := map[string]bool{}
	seen := map[string]bool{main.Name: true}
	position := 0
	for _, t := range in.Team {
		next := t.Position
		if next == 0 {
			next = position + 1
		}
		if next <= position || next > 2 {
			return p, fmt.Errorf("队友位置须按队伍顺序使用 1、2 号位")
		}
		position = next
		if seen[t.Name] && t.Name != "" {
			return p, fmt.Errorf("队伍中重复选择了 %s", t.Name)
		}
		seen[t.Name] = true
		a, ok := byName[t.Name]
		m := SupportLoadout{Name: t.Name, Mode: t.Mode, Rank: t.Rank, Sets: map[string]int{}, OutGameBuff: t.OutGameBuff}
		if t.Mode == "" && t.OutGameBuff != nil {
			return p, fmt.Errorf("队友局外补充需要选择已导入的队友及练度")
		}
		if t.Mode != "" {
			if !ok || t.Mode != "max" && t.Mode != "imported" {
				return p, fmt.Errorf("请选择已导入的队友及练度方案")
			}
			p.imported[t.Name] = true
			m.Rank, m.Discs = a.Rank, worn[t.Name]
			m.EffectivePlan = a.EffectivePlan
		}
		if len(t.DiscOverrides) > 0 && !p.imported[t.Name] {
			return p, fmt.Errorf("队友换盘需要选择战绩或毕业练度")
		}
		edited := [6]bool{}
		for _, swap := range t.DiscOverrides {
			if swap.Slot < 1 || swap.Slot > 6 || edited[swap.Slot-1] {
				return p, fmt.Errorf("%s 的换盘槽位无效或重复", t.Name)
			}
			edited[swap.Slot-1] = true
			d := byID[swap.ID]
			if old := m.Discs[swap.Slot-1]; old != nil && old != d {
				released[old.ID] = true
			}
			if swap.ID != "" {
				if d == nil || d.Slot != swap.Slot || len(d.Unknown) > 0 {
					return p, fmt.Errorf("%s %d 号位的盘不存在、槽位不符或词条待核对", t.Name, swap.Slot)
				}
				if other, ok := claims[d.ID]; ok {
					return p, fmt.Errorf("同一张盘同时分给了 %s 和 %s", other, t.Name)
				}
				claims[d.ID] = t.Name
			}
			m.Discs[swap.Slot-1] = d
		}
		var err error
		if m.Engine, err = c.supportEngine(a, t, roster); err != nil {
			return p, err
		}
		p.Members = append(p.Members, m)
	}
	// Work with physical copies. A teammate can release a disc for another slot owner.
	for i := range p.Members {
		m := &p.Members[i]
		for slot, d := range m.Discs {
			if d == nil {
				continue
			}
			if d.Owner != m.Name && !in.IncludeOccupied {
				if d.Unverified || d.Owner != "" && !released[d.ID] {
					return p, fmt.Errorf("%s %d 号位选择了占用或待确认的盘，请先卸下或开启借用", m.Name, slot+1)
				}
			}
			if claim, ok := claims[d.ID]; ok && claim != m.Name {
				m.Discs[slot] = nil
				continue
			}
			p.reserved[d.ID] = m.Name
			if d.Owner == main.Name {
				m.Warnings = append(m.Warnings, fmt.Sprintf("%s 模拟借用%s的 %d 号盘，原始配装按该槽空缺计算", m.Name, main.Name, d.Slot))
			}
			name := strings.TrimSpace(d.Set)
			m.Sets[name]++
			if m.Sets[name] == 4 {
				m.Set = name
			}
		}
		m.EffectiveHits = m.EffectivePlan.countHits(m.Discs)
		if in.Team[i].Set != "" && !in.Team[i].FollowEquippedSet && len(in.Team[i].DiscOverrides) == 0 {
			// An explicitly saved team-set scenario remains a valid external input.
			// As soon as its discs change use the actual simulated count.
			displaced := false
			if p.imported[m.Name] {
				for slot, old := range worn[m.Name] {
					if old != nil && m.Discs[slot] != old {
						displaced = true
					}
				}
			}
			if !displaced {
				m.Set = strings.TrimSpace(in.Team[i].Set)
			}
		}
	}
	party := []Agent{main}
	for _, m := range p.Members {
		ally := byName[m.Name]
		ally.Name = m.Name
		ally.Rank = m.Rank
		party = append(party, ally)
	}
	for i := range party {
		info, _ := c.Agents.GetInfo(party[i].Name)
		if i > 0 {
			config := in.Team[i-1]
			if config.Mode == "max" || config.Potential != nil || config.RankOverride != nil {
				trained, err := c.trainedAgent(party[i], teammateTraining(party[i], config))
				if err != nil {
					return p, err
				}
				party[i] = trained
				p.Members[i-1].Rank = trained.Rank
			}
			p.Members[i-1].Potential, p.Members[i-1].MaxPotential = party[i].Potential, info.MaxPotential
			if info.MaxPotential > 0 && party[i].Potential == nil {
				p.Members[i-1].Warnings = append(p.Members[i-1].Warnings, "战绩未记录已解锁的潜能档位，本次按未觉醒模拟")
			}
		}
		if info.Faction != "" {
			party[i].Faction = info.Faction
		}
		if party[i].Specialty == "" {
			party[i].Specialty = info.Specialty
		}
		if party[i].Element == "" {
			party[i].Element = info.SelfAttribute
		}
	}
	p.party = party
	for i := range p.Members {
		m := &p.Members[i]
		a, imported := byName[m.Name]
		ally, lookupErr := c.Agents.GetInfo(m.Name)
		if lookupErr != nil && a.ShortName != "" {
			ally, lookupErr = c.Agents.GetInfo(a.ShortName)
		}
		specialty := a.Specialty
		if specialty == "" {
			specialty = ally.Specialty
		}
		p.attackAlly = p.attackAlly || specialty == models.SpecialtyAttack
		if m.Name != "" {
			if lookupErr != nil {
				if !imported {
					return p, fmt.Errorf("未找到队友 %s", m.Name)
				}
				m.Warnings = append(m.Warnings, "队友「"+m.Name+"」的角色被动尚未建模")
			}
			if m.Mode != "" {
				if len(ally.AttackAllyCore) > 0 {
					if err := c.addVanguardBuff(&p, i, in.Team[i], ally.AttackAllyCore); err != nil {
						return p, err
					}
				}
				recipientElement := in.hitElement
				if recipientElement == "" {
					recipientElement = party[0].Element
				}
				if err := c.supportRoleEffects(party[i+1], party[0], party, in.Team[i], m, ally, recipientElement, in, settings); err != nil {
					p.incomplete = err.Error()
					m.Warnings = append(m.Warnings, err.Error())
				}
			}
			m.add(m.Name, "角色被动", ally.Buff)
			for _, star := range ally.Stars {
				if star.Level <= m.Rank {
					m.add(m.Name, fmt.Sprintf("影画 %d", star.Level), star.Buff)
				}
			}
		}
		hands, supportSettings := m.equipmentEstimates(ally, in.Scenario, settings)
		if w := m.Engine; w.Name != "" {
			entry := c.Engines.Find(w.Name)
			wearerElement := a.Element
			if wearerElement == "" {
				wearerElement = ally.SelfAttribute
			}
			targetElement := main.Element
			if targetElement == "" {
				target, _ := c.Agents.GetInfo(main.Name)
				targetElement = target.SelfAttribute
			}
			if in.hitElement != "" {
				targetElement = in.hitElement
			}
			usesWearerPanel := slices.ContainsFunc(ally.CombatEffects, func(e models.CombatEffect) bool { return e.Target != "self" && e.CombatInput })
			bonuses, conds, err := engineBonuses(entry, w.Rank, m.Name, specialty, wearerElement, targetElement, hands, supportSettings, in.Team[i].EngineConditions, in.Team[i].TriggerEngine, !usesWearerPanel)
			if err != nil {
				return p, err
			}
			m.EngineConditions = conds
			for _, cond := range conds {
				if cond.Source == "unknown" {
					m.Warnings = append(m.Warnings, m.Name+"的「"+cond.Name+"」缺少触发估算，本次按 0 计算。")
				}
			}
			for _, b := range bonuses {
				if !b.Team {
					continue
				}
				e := TeamEffect{Name: w.Name, Condition: b.label, Buff: b.attributes, strength: b.strength}
				if b.Unique {
					e.uniqueKey = "engine/" + b.key
				}
				m.Effects = append(m.Effects, e)
			}
			rule, err := c.Engines.GetInfo(w.Name, w.Rank)
			switch {
			case w.Specialty != "" && w.Specialty != specialty:
				m.Warnings = append(m.Warnings, "音擎「"+w.Name+"」与队友特性不符，未激活被动")
			case err != nil:
				m.Warnings = append(m.Warnings, fmt.Sprintf("队友音擎「%s」%d 阶缺少战斗规则", w.Name, w.Rank))
			default:
				condition := fmt.Sprintf("%d 阶 · 音擎被动", w.Rank)
				m.engineBuff(rule, condition, "passive", rule.Buff)
				if rule.Trigger != "" && in.Team[i].TriggerEngine {
					m.engineBuff(rule, rule.Trigger, "trigger", rule.TriggeredBuff)
				}
			}
		}
		if m.Set != "" && !p.teamSets[m.Set] {
			rule, err := c.Sets.GetInfo(m.Set)
			if err != nil {
				if m.Mode == "" {
					return p, err
				}
				m.Warnings = append(m.Warnings, "队友四件套「"+m.Set+"」尚未配置战斗效果")
			}
			if rule.Piece4.Buff != (models.AgentAttribute{}) && (rule.BuffSpecialty == "" || rule.BuffSpecialty == specialty) {
				p.teamSets[m.Set] = true
				condition := m.Name + " · 四件套触发"
				if m.Set == "雪兔梦游仙境" {
					condition += " · 3 层"
				}
				m.add(m.Set, condition, rule.Piece4.Buff)
			}
			for key, trigger := range rule.Triggers() {
				if !trigger.Team {
					continue
				}
				wearer := a.Element
				if wearer == "" {
					wearer = ally.SelfAttribute
				}
				target := main.Element
				if target == "" {
					actor, _ := c.Agents.GetInfo(main.Name)
					target = actor.SelfAttribute
				}
				if in.hitElement != "" {
					target = in.hitElement
				}
				t := in.Team[i]
				if n, ok := t.SetTriggers[key]; ok && !(n >= 0 && n <= trigger.Max) {
					return p, fmt.Errorf("%s 的%s触发值须在 0 和 %g 之间", m.Name, key, trigger.Max)
				}
				value, basis := resolveTrigger(key, trigger, specialty, wearer, hands, supportSettings, t.SetTriggers)
				if trigger.SameElement && (wearer == "" || target != wearer) {
					value, basis = 0, TriggerBasis{"ineligible", "目标只降低佩戴者对应属性的异常积蓄抗性"}
				}
				m.SetTriggerRules = append(m.SetTriggerRules, TriggerPreview{TriggerBasis: basis, Name: key, Label: trigger.Label, Max: trigger.Max, Specialty: trigger.Specialty, Value: value})
				if basis.Source == "ineligible" {
					continue
				}
				strength := value
				condition := fmt.Sprintf("%s · %s · %g / %g", m.Name, trigger.Label, value, trigger.Max)
				if trigger.WearerCritThreshold > 0 {
					crit := t.WearerCritRate
					if crit != nil && !(*crit >= 0 && *crit <= 2) {
						return p, fmt.Errorf("队友暴击率须在 0 至 200%% 之间")
					}
					if crit == nil && m.Mode != "" && (a.Base != nil || a.Recorded != nil || party[i+1].Level > 0 && ally.Growth != nil) {
						panel, err := c.supportCombatPanel(party[i+1], party, t, m, ally, in, settings)
						if err != nil {
							return p, err
						}
						crit = &panel.CriticalRate
					}
					m.SetWearerCrit = crit
					if crit == nil {
						m.Warnings = append(m.Warnings, "缺少佩戴者的战斗暴击率，山大王额外一档待确认，可填写战斗暴击率")
					} else {
						condition += fmt.Sprintf(" · 佩戴者暴击率 %.1f%%", *crit*100)
						if *crit >= trigger.WearerCritThreshold {
							strength *= 2
						}
					}
				}
				if strength > 0 {
					m.Effects = append(m.Effects, TeamEffect{Name: m.Set, Condition: condition, Buff: trigger.Attributes(strength, wearer), uniqueKey: "set/" + key, strength: strength})
				}
			}
		}
	}
	p.combineEffects()
	enabled, specified := in.CombatWindows["花链协议"]
	if model, err := c.Agents.GetInfo(main.Name); err == nil && p.attackAlly && len(model.AttackAllyCore) > 0 && (!specified || enabled) {
		level := 0
		for _, skill := range main.Skills {
			if skill.Kind == "core_skill" {
				level = skill.Level
			}
		}
		if level >= 1 && level <= len(model.AttackAllyCore) {
			p.Effects = append(p.Effects, TeamEffect{Name: "花链协议", Condition: "正兵在队，强袭与围杀生效，按席德的核心技等级计算", Buff: model.AttackAllyCore[level-1]})
		} else {
			p.Warnings = append(p.Warnings, "缺少席德核心技等级，强袭与围杀的面板增益未计入")
		}
	}
	return p, nil
}

func activeReaction(info models.AgentInfo, in AnalysisInput, weights Weights) string {
	model := in.Model
	if model == "" {
		model = info.DamageModel
	}
	if model == "" {
		model = info.Specialty
	}
	if model != models.SpecialtyAnomaly || len(in.ActionSequence) > 0 || weights.Sequence != nil {
		return ""
	}
	if in.AnomalyReaction == "" {
		return "elemental"
	}
	return in.AnomalyReaction
}

func (p *TeamPreview) selectReaction(reaction string) {
	excluded := func(e TeamEffect) bool { return !models.MatchesReaction(e.Reactions, reaction) }
	p.Effects = slices.DeleteFunc(p.Effects, excluded)
	for i := range p.Members {
		p.Members[i].Effects = slices.DeleteFunc(p.Members[i].Effects, excluded)
		p.Members[i].PanelInputs = slices.DeleteFunc(p.Members[i].PanelInputs, func(v SupportPanelInput) bool {
			return !models.MatchesReaction(v.reactions, reaction)
		})
	}
}

func (s *Service) PreviewTeam(ctx context.Context, in AnalysisInput) (TeamPreview, error) {
	data, err := s.analysisData(ctx, in)
	if err != nil {
		return TeamPreview{}, err
	}
	team, err := data.catalog.resolveTeam(data.agent, in, data.roster, data.discs, data.settings)
	if err != nil {
		return team, err
	}
	info, _ := data.catalog.Agents.GetInfo(in.Agent)
	if info.Specialty == "" {
		info.Specialty = data.agent.Specialty
	}
	weights, err := resolveWeights(data.weights, in, team.attackAlly)
	team.selectReaction(activeReaction(info, in, weights))
	return team, err
}
