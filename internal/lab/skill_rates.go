package lab

import (
	"fmt"
	"slices"

	"zzz_helper/modules/zzz/models"
)

type ActionUse struct {
	Technique string `json:"technique" jsonschema:"published technique name from training_preview"`
	Stage     string `json:"stage" jsonschema:"specific stage or variant, such as 合计 or 一段"`
	Count     int    `json:"count" jsonschema:"number of times this stage hits in the selected rotation"`
	Element   string `json:"element,omitempty" jsonschema:"actual damage element for a mixed-element or unclassified stage"`
}

type SkillRatePreview struct {
	ScaleStat string   `json:"scaleStat,omitempty"`
	Name      string   `json:"name"`
	Damage    *float64 `json:"damage,omitempty"`
	Daze      *float64 `json:"daze,omitempty"`
	Abloom    *float64 `json:"abloom,omitempty"`
	Flare     *float64 `json:"flare,omitempty"`
	Polarity  *float64 `json:"polarity,omitempty"`
	Summon    *float64 `json:"summon,omitempty"`
}

type TechniquePreview struct {
	Condition        string             `json:"condition,omitempty"`
	AdditionalSource string             `json:"additionalSource,omitempty"`
	Name             string             `json:"name"`
	Skill            string             `json:"skill"`
	Level            int                `json:"level"`
	Move             string             `json:"move"`
	Element          string             `json:"element,omitempty"`
	Rows             []SkillRatePreview `json:"rows"`
}

type RotationStep struct {
	ActionUse
	ScaleStat string  `json:"scaleStat,omitempty" jsonschema:"when present, this hit uses a different scaling stat from the ordinary attack for this agent"`
	Move      string  `json:"move"`
	Level     int     `json:"level"`
	Damage    float64 `json:"damage" jsonschema:"base damage multiplier percent of one use"`
	Share     float64 `json:"share" jsonschema:"base damage contribution as a fraction of the sequence"`
}

type RotationSequence struct {
	Steps      []RotationStep     `json:"steps"`
	Total      float64            `json:"total" jsonschema:"sum of damage coefficients in percent, including repetitions"`
	MoveShares map[string]float64 `json:"moveShares"`
}

func activeSkillLevels(a Agent) map[string]int {
	levels := make(map[string]int, len(a.Skills))
	for _, skill := range a.Skills {
		levels[skill.Kind] = skill.Level
	}
	return levels
}

func agentPotential(a Agent) int {
	if a.Potential != nil {
		return *a.Potential
	}
	return 0
}

func techniquePreview(info models.AgentInfo, levels map[string]int, rank, potential int) []TechniquePreview {
	var out []TechniquePreview
	for _, t := range info.Techniques {
		if t.MinRank > rank || t.MinPotential > potential {
			continue
		}
		level := levels[t.Skill]
		preview := TechniquePreview{Name: t.Name, Move: t.Move, Skill: t.Skill, Element: t.Element, Level: level, AdditionalSource: t.AdditionalSource, Condition: t.Condition}
		for _, r := range t.Rows {
			r = r.AtPotential(potential)
			preview.Rows = append(preview.Rows, SkillRatePreview{Name: r.Name, ScaleStat: r.ScaleStat, Damage: t.DamageAt(&r, level, rank), Daze: models.SkillRateAt(r.Daze, level), Abloom: models.SkillRateAt(r.Abloom, level), Flare: models.SkillRateAt(r.Flare, level), Polarity: models.SkillRateAt(r.Polarity, level), Summon: models.SkillRateAt(r.Summon, level)})
		}
		out = append(out, preview)
	}
	return out
}

func resolveSequence(info models.AgentInfo, levels map[string]int, rank, potential int, uses []ActionUse) (*RotationSequence, error) {
	if len(uses) == 0 {
		return nil, nil
	}
	seq := RotationSequence{MoveShares: map[string]float64{}}
	for _, use := range uses {
		t, r := info.TechniqueRow(use.Technique, use.Stage)
		if r == nil || use.Count < 1 {
			return nil, fmt.Errorf("%s · %s 须选择已收录的招式分段并填写正次数", use.Technique, use.Stage)
		}
		lv := levels[t.Skill]
		if rank < t.MinRank {
			return nil, fmt.Errorf("%s 须至少解锁影画 %d", t.Name, t.MinRank)
		}
		if potential < t.MinPotential {
			return nil, fmt.Errorf("%s 须至少解锁潜能 %d", t.Name, t.MinPotential)
		}
		row := r.AtPotential(potential)
		damage := t.DamageAt(&row, lv, rank)
		if damage == nil || *damage <= 0 {
			return nil, fmt.Errorf("%s · %s 缺少 Lv.%d 的直接伤害倍率，请核对本次有效技能等级和所选分段", t.Name, r.Name, lv)
		}
		if use.Element == "" {
			use.Element = t.Element
		}
		if use.Element == "" || !slices.Contains([]string{"physical", "fire", "electric", "ice", "ether", "wind", "lumiflux"}, use.Element) || t.Element != "" && t.Element != use.Element {
			return nil, fmt.Errorf("%s · %s 须按该分段的实际伤害指定属性", t.Name, r.Name)
		}
		seq.add(use, t.Move, lv, *damage, row.ScaleStat)
	}
	seq.normalize()
	return &seq, nil
}

func (seq *RotationSequence) add(use ActionUse, move string, level int, damage float64, scaleStat string) {
	weight := damage * float64(use.Count)
	seq.Steps = append(seq.Steps, RotationStep{ActionUse: use, Move: move, Level: level, Damage: damage, Share: weight, ScaleStat: scaleStat})
	seq.Total += weight
}

func (seq *RotationSequence) normalize() {
	for i := range seq.Steps {
		step := &seq.Steps[i]
		step.Share /= seq.Total
		seq.MoveShares[step.Move] += step.Share
	}
}

type rotationGroup struct {
	stepIndex        int
	element          string
	technique, stage string
	weight           float64
	shares           map[string]float64
	eval             *evaluator
}

func (g rotationGroup) includes(index int, step RotationStep) bool {
	return (g.stepIndex == 0 || g.stepIndex == index+1) && (g.element == "" || g.element == step.Element) && (g.technique == "" || g.technique == step.Technique && g.stage == step.Stage)
}

func groupSequence(seq *RotationSequence, wearerElement string, byTechnique, byStep bool) []rotationGroup {
	var groups []rotationGroup
	for index, step := range seq.Steps {
		i := slices.IndexFunc(groups, func(g rotationGroup) bool { return g.includes(index, step) })
		if i < 0 {
			i = len(groups)
			g := rotationGroup{element: step.Element, shares: map[string]float64{}}
			if byStep {
				g.stepIndex = index + 1
			}
			if byTechnique || byStep {
				g.technique, g.stage = step.Technique, step.Stage
			}
			groups = append(groups, g)
		}
		groups[i].weight += step.Share
		groups[i].shares[step.Move] += step.Share
	}
	if !byTechnique && !byStep && len(groups) == 1 && (groups[0].element == "" || groups[0].element == wearerElement) {
		return nil
	}
	for _, g := range groups {
		for move := range g.shares {
			g.shares[move] /= g.weight
		}
	}
	return groups
}

func sequenceContributions(damage []float64, seq *RotationSequence, group rotationGroup, base, final map[string]float64, score float64) {
	for i, step := range seq.Steps {
		if group.includes(i, step) {
			damage[i] = seq.Total / 100 * score * final[step.Move] * step.Share / base[step.Move]
		}
	}
}

func (e evaluator) withoutSetTriggers() evaluator {
	e.triggers, e.triggerAttrs, e.triggerThresholds = nil, nil, nil
	e.hitGroups = slices.Clone(e.hitGroups)
	for i := range e.hitGroups {
		child := e.hitGroups[i].eval.withoutSetTriggers()
		e.hitGroups[i].eval = &child
	}
	return e
}
