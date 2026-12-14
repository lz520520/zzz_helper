package lab

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"zzz_helper/modules/zzz/models"
)

type TrainingPreviewInput struct {
	ActionSequence []ActionUse      `json:"actionSequence,omitempty"`
	Agent          string           `json:"agent"`
	Training       TrainingOverride `json:"training,omitempty"`
}

type TrainingPreview struct {
	RankNotes      map[int]string        `json:"rankNotes,omitempty"`
	Potential      *int                  `json:"potential,omitempty"`
	MaxPotential   int                   `json:"maxPotential,omitempty"`
	CombatWindows  []WindowState         `json:"combatWindows,omitempty"`
	Techniques     []TechniquePreview    `json:"techniques,omitempty"`
	Sequence       *RotationSequence     `json:"sequence,omitempty"`
	Name           string                `json:"name"`
	Source         string                `json:"source"`
	Level          int                   `json:"level"`
	Promotion      int                   `json:"promotion"`
	Rank           int                   `json:"rank"`
	Core           int                   `json:"core"`
	CoreWindow     *models.CoreWindow    `json:"coreWindow,omitempty"`
	Skills         map[string]int        `json:"skills"`
	Character      models.AgentAttribute `json:"character" jsonschema:"character's own stats at this training before adding weapon or discs"`
	Engine         EngineView            `json:"engine"`
	EngineEligible bool                  `json:"engineEligible"`
	Basis          DiscFreeBasis         `json:"discFree"`
	Warnings       []string              `json:"warnings,omitempty"`
}

func (s *Service) PreviewTraining(ctx context.Context, in TrainingPreviewInput) (TrainingPreview, error) {
	var result TrainingPreview
	err := s.Store.transaction(ctx, func(tx *sql.Tx) error {
		c, err := s.catalogFor(ctx, tx)
		if err != nil {
			return err
		}
		info, err := c.Agents.GetInfo(in.Agent)
		if err != nil || info.Growth == nil {
			return fmt.Errorf("「%s」尚无公开成长规则", in.Agent)
		}
		a, err := readStoredAgent(ctx, tx, info.Name)
		if errors.Is(err, sql.ErrNoRows) {
			a = Agent{Name: info.Name, Level: 1, Element: info.SelfAttribute, Specialty: info.Specialty}
		} else if err != nil {
			return err
		}
		a, err = c.trainedAgent(a, in.Training)
		if err != nil {
			return err
		}
		level, err := models.TrainingStage(a.Level, a.Promotion)
		if err != nil {
			return err
		}
		core := coreEnhancement(a)
		own, err := info.Growth.At(a.Level, a.Promotion, core)
		if err != nil {
			return err
		}
		if a.Potential != nil && *a.Potential >= 0 && *a.Potential < len(info.PotentialPanel) {
			own.Add(info.PotentialPanel[*a.Potential])
		}
		w, err := c.supportEngine(a, Support{Mode: "imported"}, nil)
		if err != nil {
			return err
		}
		p, warnings := c.loadout(a)
		result = TrainingPreview{Name: a.Name, Source: info.Source, Level: a.Level, Promotion: level, Rank: a.Rank, Core: core, Skills: map[string]int{}, Character: own, Engine: w, EngineEligible: w.Specialty != "" && w.Specialty == p.AgentInfo.Specialty, Basis: c.discFree(a, p), Warnings: warnings}
		result.Skills = activeSkillLevels(a)
		result.Techniques = techniquePreview(info, result.Skills, a.Rank, agentPotential(a))
		result.Sequence, err = resolveSequence(info, result.Skills, a.Rank, agentPotential(a), in.ActionSequence)
		result.CoreWindow = info.CoreWindow
		result.RankNotes = info.RankNotes
		result.Potential, result.MaxPotential = a.Potential, info.MaxPotential
		_, result.CombatWindows, _ = combatWindows(info, a.Rank, nil, nil)
		return err
	})
	return result, err
}

// Overrides apply to a single simulation. Nil follows the imported training.
type TrainingOverride struct {
	Potential *int            `json:"potential,omitempty" jsonschema:"simulate an unlocked potential stage independently of the mindscape. Zero simulates the original form."`
	Level     *int            `json:"level,omitempty" jsonschema:"agent level 1 to 60"`
	Promotion *int            `json:"promotion,omitempty" jsonschema:"promotion stage 0 to 5; choose pre- or post-promotion at a level boundary"`
	Rank      *int            `json:"rank,omitempty" jsonschema:"mindscape 0 to 6"`
	Core      *int            `json:"core,omitempty" jsonschema:"core enhancement, 0 for initial and 1 through 6 for A through F"`
	Skills    map[string]int  `json:"skills,omitempty" jsonschema:"effective active skill levels including mindscape bonuses"`
	Engine    *EngineTraining `json:"engine,omitempty" jsonschema:"changes to the primary agent's simulated W-engine"`
}

type EngineTraining struct {
	Name      *string `json:"name,omitempty" jsonschema:"omit to follow the equipped engine; empty explicitly unequips"`
	Level     *int    `json:"level,omitempty" jsonschema:"0 to 60; explicit zero means the initial W-engine"`
	Promotion *int    `json:"promotion,omitempty"`
	Rank      *int    `json:"rank,omitempty" jsonschema:"refinement 1 to 5"`
}

func coreEnhancement(a Agent) int {
	for _, skill := range a.Skills {
		if skill.Kind == "core_skill" {
			return min(6, max(0, skill.Level-1))
		}
	}
	return 0
}

func skillRankBonus(rank int) int {
	switch {
	case rank >= 5:
		return 4
	case rank >= 3:
		return 2
	default:
		return 0
	}
}

func teammateTraining(a Agent, s Support) TrainingOverride {
	t := TrainingOverride{Rank: s.RankOverride, Potential: s.Potential}
	if s.Mode == "max" {
		level, core := 60, 6
		t.Level, t.Core = &level, &core
		rank := a.Rank
		if t.Rank != nil {
			rank = *t.Rank
		}
		t.Skills = map[string]int{}
		for _, kind := range []string{"basic_attack", "dodge", "assist", "special_attack", "chain_attack"} {
			t.Skills[kind] = 12 + skillRankBonus(rank)
		}
	}
	return t
}

func setEffectiveSkill(a *Agent, kind string, level int) {
	for i := range a.Skills {
		if a.Skills[i].Kind == kind {
			if a.Skills[i].Level != level {
				a.Skills[i].Items, a.Skills[i].Details = nil, nil
			}
			a.Skills[i].Level = level
			return
		}
	}
	a.Skills = append(a.Skills, Skill{Kind: kind, Level: level})
}

func (c *Catalog) trainedAgent(a Agent, t TrainingOverride) (Agent, error) {
	prior := a
	if t.Potential != nil {
		info, _ := c.Agents.GetInfo(a.Name)
		if info.MaxPotential == 0 || *t.Potential < 0 || *t.Potential > info.MaxPotential {
			return a, fmt.Errorf("%s 的潜能模拟档位无效", a.Name)
		}
		a.Potential = t.Potential
	}
	a.Skills = slices.Clone(a.Skills)
	if t.Level != nil && a.Level != *t.Level {
		a.Level = *t.Level
		a.Promotion = nil
	}
	if t.Promotion != nil {
		a.Promotion = t.Promotion
	}
	if t.Rank != nil {
		if *t.Rank < 0 || *t.Rank > 6 {
			return a, fmt.Errorf("影画须为 0 至 6")
		}
		a.Rank = *t.Rank
		change := skillRankBonus(a.Rank) - skillRankBonus(prior.Rank)
		for i := range a.Skills {
			skill := &a.Skills[i]
			if skill.Kind != "core_skill" && skill.Level > 0 {
				setEffectiveSkill(&a, skill.Kind, max(1, min(16, skill.Level+change)))
			}
		}
	}
	if t.Core != nil {
		if *t.Core < 0 || *t.Core > 6 {
			return a, fmt.Errorf("核心技须为初始至 F")
		}
		setEffectiveSkill(&a, "core_skill", *t.Core+1)
	}
	for kind, level := range t.Skills {
		if !slices.Contains([]string{"basic_attack", "dodge", "assist", "special_attack", "chain_attack"}, kind) || level < 1 || level > 16 {
			return a, fmt.Errorf("无效的有效技能等级 %s %d", kind, level)
		}
		setEffectiveSkill(&a, kind, level)
	}
	stageChanged := func(p, q *int) bool { return (p == nil) != (q == nil) || p != nil && *p != *q }
	if e := t.Engine; e != nil {
		if e.Name != nil && *e.Name != a.Engine {
			a.Engine = *e.Name
			a.EngineLevel, a.EngineRank = 0, 0
			a.EnginePromotion, a.EngineDetail = nil, nil
			a.EngineLevelKnown = false
			a.EngineIcon, a.EngineRarity = "", ""
			if a.Engine != "" {
				a.EngineRank = 1
			}
		}
		if a.Engine == "" && (e.Rank != nil || e.Level != nil || e.Promotion != nil) {
			return a, fmt.Errorf("请先选定音擎再调整养成")
		}
		if e.Rank != nil {
			if *e.Rank < 1 || *e.Rank > 5 {
				return a, fmt.Errorf("音擎阶段须为 1 至 5")
			}
			a.EngineRank = *e.Rank
		}
		if e.Level != nil {
			if a.EngineLevel != *e.Level {
				a.EnginePromotion = nil
			}
			a.EngineLevel = *e.Level
			a.EngineLevelKnown = true
		}
		if e.Promotion != nil {
			a.EnginePromotion = e.Promotion
		}
		if a.Engine != "" {
			if !a.EngineLevelKnown && a.EngineLevel == 0 {
				return a, fmt.Errorf("请指定此音擎的实际或模拟等级")
			}
			rule := c.Engines.Find(a.Engine)
			if rule == nil || rule.Growth == nil {
				return a, fmt.Errorf("音擎「%s」缺少等级成长数据", a.Engine)
			}
			if _, err := rule.Growth.At(a.EngineLevel, a.EnginePromotion); err != nil {
				return a, err
			}
		}
	}
	engineChanged := a.Engine != prior.Engine || a.EngineLevel != prior.EngineLevel || a.EngineRank != prior.EngineRank || stageChanged(a.EnginePromotion, prior.EnginePromotion) || (a.EngineLevel == 0 && a.EngineLevelKnown != prior.EngineLevelKnown)
	if engineChanged {
		a.EngineDetail = nil
	}
	if t.Level != nil || t.Promotion != nil {
		if _, err := models.TrainingStage(a.Level, a.Promotion); err != nil {
			return a, err
		}
	}
	panelChanged := engineChanged || a.Level != prior.Level || coreEnhancement(a) != coreEnhancement(prior) || stageChanged(a.Promotion, prior.Promotion) || stageChanged(a.Potential, prior.Potential)
	if a.Rank != prior.Rank {
		// A combat-only mindscape keeps the measured initial panel for HP and other scaling buffs.
		info, _ := c.Agents.GetInfo(a.Name)
		panelChanged = panelChanged || slices.ContainsFunc(info.Stars, func(star models.AgentStar) bool {
			return (a.Rank >= star.Level) != (prior.Rank >= star.Level) && star.OutGame != (models.AgentAttribute{})
		})
	}
	if panelChanged {
		rule, err := c.Agents.GetInfo(a.Name)
		if err != nil || rule.Growth == nil {
			return a, fmt.Errorf("「%s」缺少重建局外面板所需的角色成长数据", a.Name)
		}
		if _, err = rule.Growth.At(a.Level, a.Promotion, coreEnhancement(a)); err != nil {
			return a, err
		}
		a.Recorded, a.Base, a.Panel, a.PanelStats = nil, nil, nil, nil
	}
	return a, nil
}
