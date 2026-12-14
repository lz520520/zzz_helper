package lab

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"zzz_helper/modules/zzz/models"
)

type SetPreviewInput struct {
	AnalysisInput
	Comparison         *SetComparisonOptions `json:"comparison,omitempty" jsonschema:"compare two-piece or four-piece alternatives with one companion set fixed on identical equipment rolls"`
	MainStatComparison *MainStatOptions      `json:"mainStatComparison,omitempty" jsonschema:"compare main stats on one worn disc at the same level and rarity, independent of set filters and the single-disc candidate"`
}

// The single-set gains use the no-set score. A comparison uses the selected
// reference combination, including the same fixed companion in both builds.
type SetPreview struct {
	Comparison         *SetEffectComparison  `json:"comparison,omitempty"`
	MainStatComparison *MainStatComparison   `json:"mainStatComparison,omitempty"`
	ReactionChoices    map[string]string     `json:"reactionChoices,omitempty" jsonschema:"selectable single events for same-element anomaly scoring, keyed by event name with value elemental or abloom"`
	Candidates         *models.SetCandidates `json:"candidates,omitempty"`
	CombatWindows      []WindowState         `json:"combatWindows,omitempty"`
	EngineConditions   []TriggerPreview      `json:"engineConditions,omitempty"`
	Weights            Weights               `json:"weights"`
	Agent              string                `json:"agent"`
	Rank               int                   `json:"rank" jsonschema:"effective mindscape after the current training override"`
	Teammates          []string              `json:"teammates,omitempty" jsonschema:"teammates used by this preview in party order, omitted when solo"`
	EquippedSlots      int                   `json:"equippedSlots"`
	ReferenceScore     float64               `json:"referenceScore"`
	Sets               []SetEstimate         `json:"sets"`
	Engine             *TriggerPreview       `json:"engine,omitempty"`
	Warnings           []string              `json:"warnings,omitempty"`
}

type TriggerPreview struct {
	Discrete bool `json:"discrete,omitempty"`
	TriggerBasis
	Name      string  `json:"name"`
	Label     string  `json:"label"`
	Value     float64 `json:"value"`
	Max       float64 `json:"max"`
	Specialty string  `json:"specialty,omitempty"`
}

type SetEstimate struct {
	Rule               *models.DriverSetAttribute `json:"rule,omitempty" jsonschema:"effective modeled effects for reading set attributes alongside a comparison"`
	Name               string                     `json:"name"`
	Pieces             int                        `json:"pieces"`
	TwoGain            *float64                   `json:"twoGain,omitempty"`
	FourGain           *float64                   `json:"fourGain,omitempty"`
	TriggerGain        *float64                   `json:"triggerGain,omitempty" jsonschema:"incremental damage percent relative to the identical four-piece set with only its adjustable trigger inactive"`
	Trigger            *TriggerPreview            `json:"trigger,omitempty"`
	AdditionalTriggers []TriggerPreview           `json:"additionalTriggers,omitempty"`
	MechanicNote       string                     `json:"mechanicNote,omitempty"`
	Source             string                     `json:"source,omitempty"`
	Daze               []models.ScopedBonus       `json:"daze,omitempty"`
	BuffSpecialty      string                     `json:"buffSpecialty,omitempty"`
	Description        *SetDescription            `json:"description,omitempty"`
	Note               string                     `json:"note,omitempty"`
}

func (s *Service) PreviewSets(ctx context.Context, req SetPreviewInput) (SetPreview, error) {
	in := req.AnalysisInput
	p := SetPreview{Agent: in.Agent, Sets: []SetEstimate{}}
	data, err := s.analysisData(ctx, in)
	if err != nil {
		return p, err
	}
	in.Team = slices.Clone(in.Team)
	e, warnings, err := data.catalog.evaluator(data.agent, in, data.weights, data.settings, data.roster, data.discs)
	if err != nil {
		return p, err
	}
	p.Warnings = warnings
	p.Rank = data.agent.Rank
	for _, member := range e.team.Members {
		p.Teammates = append(p.Teammates, member.Name)
	}
	p.Weights = e.weights
	p.EngineConditions = e.engineConditions
	p.CombatWindows = e.combatWindows
	p.Candidates = e.param.AgentInfo.SetCandidates
	for _, event := range e.reactionEvents {
		r := event.rule
		if r.Reaction != "" && (r.Rates[e.param.Attribute] != nil || r.Rates["original"] != nil) {
			if p.ReactionChoices == nil {
				p.ReactionChoices = map[string]string{}
			}
			p.ReactionChoices[r.Name] = r.Reaction
		}
	}
	if e.engineStacks != nil {
		rule := e.param.WeaponEngine.Stacks
		p.Engine = &TriggerPreview{TriggerBasis: *e.engineBasis, Name: data.agent.Engine, Value: float64(*e.engineStacks), Max: float64(rule.Limit), Label: "已触发层数", Discrete: true}
	}
	worn, selected := map[string]int{}, map[string]int{}
	for _, name := range roleSets(in.TwoPieceSets, in.TwoPiece) {
		selected[name] = 2
	}
	for _, name := range roleSets(in.FourPieceSets, in.FourPiece) {
		selected[name] = 4
	}
	addAllowed := func(name string) {
		if _, exists := selected[name]; !exists {
			selected[name] = 4
		}
	}
	general := roleSets(in.Sets, "")
	for _, name := range general {
		addAllowed(name)
	}
	explicitFilter := len(selected) > 0 || len(in.IDs) > 0
	var rolls models.AgentAttribute
	var current [6]preparedDisc
	var target *Disc
	for i, disc := range data.discs {
		if slices.Contains(in.IDs, disc.ID) || disc.ID == in.Candidate {
			addAllowed(disc.Set)
			general = append(general, disc.Set)
		}
		if e.team.owner(disc) == in.Agent {
			if len(disc.Unknown) > 0 {
				return p, fmt.Errorf("%s %d 号位有未收录的战绩属性，请先校对：%v", disc.Set, disc.Slot, disc.Unknown)
			}
			current[disc.Slot-1] = preparedDisc{disc.ID, disc.model()}
			rolls.AddDisk(current[disc.Slot-1].stat)
			if req.MainStatComparison != nil && req.MainStatComparison.Slot == disc.Slot {
				target = &data.discs[i]
			}
			worn[disc.Set]++
			p.EquippedSlots++
		}
	}
	if opts := req.MainStatComparison; opts != nil {
		if opts.Slot < 4 || opts.Slot > 6 {
			return p, fmt.Errorf("主属性对比请选择 4、5 或 6 号位")
		}
		p.MainStatComparison = e.compareMainStats(*opts, current, target)
	}
	if !explicitFilter || in.MatchEquippedSets {
		for name, count := range worn {
			if count >= 2 {
				selected[name] = max(selected[name], min(count/2*2, 4))
			}
		}
	}
	if req.Comparison != nil {
		comparison, err := selectSetComparison(in, *req.Comparison, general, worn)
		if err != nil {
			return p, err
		}
		p.Comparison = &comparison
		for _, row := range comparison.Rows {
			selected[row.Name] = max(selected[row.Name], comparison.Pieces)
		}
		if name := comparison.FixedSet; name != "" {
			selected[name] = max(selected[name], 6-comparison.Pieces)
		}
	}
	ref, err := e.buildSets(nil, rolls, models.DriverDiskStat{}, nil)
	if err != nil {
		return p, err
	}
	p.ReferenceScore = ref.Score
	inactive := e.withoutSetTriggers()
	for _, name := range slices.Sorted(maps.Keys(selected)) {
		rule, _ := e.sets.GetInfo(name)
		row := SetEstimate{Name: name, Pieces: selected[name], Source: rule.Source, MechanicNote: rule.Note}
		if p.Comparison != nil && rule.Name != "" {
			row.Rule = &rule
		}
		for _, effect := range rule.Daze {
			if effect.Pieces <= selected[name] {
				row.Daze = append(row.Daze, effect)
			}
		}
		if desc, ok := data.catalog.SetDescriptions[name]; ok {
			row.Description = &desc
		}
		if row.Pieces == 4 {
			row.BuffSpecialty = rule.BuffSpecialty
		}
		var unknown, needTriggerShares, active, eligible bool
		if row.Pieces == 4 {
			for key, t := range rule.Triggers() {
				v := TriggerPreview{TriggerBasis: e.triggerBasis[key], Name: key, Label: t.Label, Value: e.triggers[key], Max: t.Max, Specialty: t.Specialty}
				if key == name {
					row.Trigger = &v
				} else {
					row.AdditionalTriggers = append(row.AdditionalTriggers, v)
				}
				unknown = unknown || v.Source == "unknown"
				eligible = eligible || v.Source != "ineligible"
				needTriggerShares = needTriggerShares || (t.Bonus != 0 && v.Value > 0)
				active = active || v.Value > 0
			}
		}
		for _, pieces := range []int{2, 4} {
			if pieces > row.Pieces {
				break
			}
			if !modeledTier(rule, pieces) {
				row.Note = fmt.Sprintf("%d 件效果尚未建模", pieces)
				break
			}
			needsShares := slices.ContainsFunc(rule.Scoped, func(b models.ScopedBonus) bool { return b.Pieces == pieces }) ||
				pieces == 4 && needTriggerShares
			if needsShares && e.weights.Source == "default" {
				row.Note = "请先设置招式伤害占比，以计算限定招式的收益"
				break
			}
			if pieces == 4 && unknown {
				row.Note = "请补充触发估算，以计算四件合计收益"
				break
			}
			b, err := e.buildSets(map[string]int{name: pieces}, rolls, models.DriverDiskStat{}, nil)
			if err != nil {
				return p, err
			}
			g := gain(ref.Score, b.Score)
			if pieces == 2 {
				row.TwoGain = &g
			} else {
				row.FourGain = &g
				if eligible {
					var delta float64
					if active {
						off, err := inactive.buildSets(b.Sets, rolls, models.DriverDiskStat{}, nil)
						if err != nil {
							return p, err
						}
						delta = gain(off.Score, b.Score)
					}
					row.TriggerGain = &delta
				}
			}
		}
		p.Sets = append(p.Sets, row)
	}
	if p.Comparison != nil {
		if err := p.Comparison.evaluate(&e, rolls, p.Sets); err != nil {
			return p, err
		}
	}
	return p, nil
}
