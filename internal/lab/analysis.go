package lab

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"zzz_helper/modules/zzz/calc"
	"zzz_helper/modules/zzz/models"
)

type Support struct {
	RankOverride      *int                   `json:"rankOverride,omitempty" jsonschema:"explicit teammate mindscape for this simulation, 0 to 6. Omit to follow the recorded rank in imported and max modes."`
	Position          int                    `json:"position,omitempty" jsonschema:"optional position in the two teammate slots, in lineup order; omission uses the next slot"`
	OutGameBuff       *models.AgentAttribute `json:"outGameBuff,omitempty" jsonschema:"optional extra initial stats on this teammate for this simulation, applied to the selected equipment before panel conversions; percentages as fractions"`
	Potential         *int                   `json:"potential,omitempty" jsonschema:"simulation-only potential override for this teammate, independent of mindscape"`
	CombatStacks      map[string]int         `json:"combatStacks,omitempty" jsonschema:"discrete layers for a teammate character's stackable windows"`
	CombatWindows     map[string]bool        `json:"combatWindows,omitempty" jsonschema:"character combat window states keyed by team_preview, false explicitly disables a window"`
	EngineConditions  map[string]float64     `json:"engineConditions,omitempty" jsonschema:"per-window conditional W-engine estimates for this teammate"`
	SetTriggers       map[string]float64     `json:"setTriggers,omitempty" jsonschema:"condition coverage or mean stacks for this teammate's teamwide four-piece effects"`
	WearerCritRate    *float64               `json:"wearerCritRate,omitempty" jsonschema:"optional measured combat critical rate of this teammate as a fraction, used for wearer-dependent team set thresholds"`
	Mode              string                 `json:"mode,omitempty" jsonschema:"imported uses recorded training; max simulates level 60, core F and maximum active skills at the selected mindscape. Both use this teammate's selected equipment and panel."`
	Name              string                 `json:"name,omitempty"`
	Rank              int                    `json:"rank,omitempty" jsonschema:"mindscape for manual configurations, or the resolved mindscape recorded in a report"`
	Engine            string                 `json:"engine,omitempty"`
	EngineRank        int                    `json:"engineRank,omitempty"`
	Set               string                 `json:"set,omitempty"`
	FollowEquippedSet bool                   `json:"followEquippedSet,omitempty" jsonschema:"derive the four-piece set from simulated slots on every run, including replay of a resolved report"`
	EngineOverride    *SupportEngine         `json:"engineOverride,omitempty" jsonschema:"override the teammate's W-engine for this simulation only; an empty name unequips it"`
	TriggerEngine     bool                   `json:"triggerEngine,omitempty" jsonschema:"the simulated wearer meets the selected engine's optional trigger condition"`
	DiscOverrides     []SupportSlot          `json:"discOverrides,omitempty" jsonschema:"override individual slots with physical inventory IDs; empty id unequips the slot"`
}
type AnalysisInput struct {
	ReactionEvent          string          `json:"reactionEvent,omitempty" jsonschema:"optional single anomaly event for a reaction generated entirely by the active agent with their own element and current panel; names and eligibility come from set_preview. Other historical anomaly origins are reported separately."`
	CombatWindows          map[string]bool `json:"combatWindows,omitempty" jsonschema:"states of the active character's combat effects, false explicitly disables a window"`
	CombatStacks           map[string]int  `json:"combatStacks,omitempty" jsonschema:"discrete layers for the active character's stackable windows"`
	ActionSequence         []ActionUse     `json:"actionSequence,omitempty" jsonschema:"ordered direct-damage stages, counts and any mixed damage elements. Mutually exclusive with moveShares."`
	hitElement             string
	hitTechnique, hitStage string
	groupWeights           *Weights
	AnomalyReaction        string             `json:"anomalyReaction,omitempty" jsonschema:"disorder, abloom, turbulence, weathering, shared wind bonuses, or default elemental anomaly"`
	ReactionCoefficient    *float64           `json:"reactionCoefficient,omitempty" jsonschema:"base reaction multiplier in units of 100 percent, before additive effects; omission evaluates one normalized unit without flat coefficient additions"`
	EngineConditions       map[string]float64 `json:"engineConditions,omitempty" jsonschema:"per-window W-engine assumptions keyed by the engine and condition name from set_preview; zero explicitly disables a window"`
	CoreActive             *bool              `json:"coreActive,omitempty" jsonschema:"toggle the primary agent's conditional core passive window; omission follows the documented reference state"`
	Training               *TrainingOverride  `json:"training,omitempty" jsonschema:"simulation-only effective skill levels, character and engine training; uses published growth rules when panel training changes"`
	capture                *CaptureSummary
	Agent                  string                `json:"agent"`
	Scenario               string                `json:"scenario,omitempty"`
	RotationEnergy         *int                  `json:"rotationEnergy,omitempty" jsonschema:"optional available energy for selecting a reference rotation; zero is an explicit budget"`
	ReferenceRotation      string                `json:"referenceRotation,omitempty" jsonschema:"named reference rotation, or none to disable it; automatic selects a reference for the default or matching scenario"`
	MoveShares             map[string]float64    `json:"moveShares,omitempty" jsonschema:"per-run fractions of base damage before move-specific effects; sum must equal one"`
	Candidate              string                `json:"candidate,omitempty" jsonschema:"disc instance ID for same-slot comparison"`
	IncludeOccupied        bool                  `json:"includeOccupied,omitempty" jsonschema:"allow discs worn by other agents; simulation never changes equipment"`
	Sets                   []string              `json:"sets,omitempty"`
	IDs                    []string              `json:"ids,omitempty"`
	Slots                  []int                 `json:"slots,omitzero" jsonschema:"slots allowed to change, 1 to 6; other slots keep their current disc"`
	MinLevel               int                   `json:"minLevel,omitempty"`
	Rarity                 string                `json:"rarity,omitempty" jsonschema:"optional S, A or B"`
	FullCrit               bool                  `json:"fullCrit,omitempty" jsonschema:"require capped combat crit on every modeled damaging step under the selected buffs"`
	FourPieceSets          []string              `json:"fourPieceSets,omitempty" jsonschema:"alternative four-piece sets; choose any one. With twoPieceSets require a 4+2 split between two distinct sets"`
	TwoPieceSets           []string              `json:"twoPieceSets,omitempty" jsonschema:"alternative two-piece sets; choose any one. Alone this is a minimum of two matching pieces"`
	FourPiece              string                `json:"fourPiece,omitempty" jsonschema:"single four-piece candidate from earlier plans"`
	TwoPiece               string                `json:"twoPiece,omitempty" jsonschema:"single two-piece candidate from earlier plans"`
	MatchEquippedSets      bool                  `json:"matchEquippedSets,omitempty" jsonschema:"require exactly the same count of every set as the six equipped discs, allowing slot swaps"`
	Model                  string                `json:"model,omitempty" jsonschema:"direct, anomaly, rupture or sharp; empty uses the agent specialty"`
	Team                   []Support             `json:"team,omitempty"`
	Buff                   models.AgentAttribute `json:"buff,omitempty" jsonschema:"extra in-combat stats for the analyzed agent only; percentages as fractions"`
	OutGameBuff            models.AgentAttribute `json:"outGameBuff,omitempty" jsonschema:"extra out-of-combat stats for the analyzed agent only, before conversions; percentages as fractions"`
	MonsterDefense         float64               `json:"monsterDefense,omitempty"`
	MonsterLevel           int                   `json:"monsterLevel,omitempty" jsonschema:"target level; defaults to 60, defense scaling caps at level 60"`
	Stun                   bool                  `json:"stun,omitempty"`
	SetTriggers            map[string]float64    `json:"setTriggers,omitempty" jsonschema:"per-run overrides by four-piece set; omitted sets use estimates for this agent and rotation. Use fractions of affected damage or effective stacks for Woodpecker Electro."`
	EngineStacks           *int                  `json:"engineStacks,omitempty" jsonschema:"active stacks on the wearer's stacking W-engine; omitted uses the agent and rotation estimate then the eligible engine default"`
}
type Build struct {
	Summon          *SummonPreview `json:"summon,omitempty"`
	StoredDamage    []float64      `json:"storedDamage,omitempty" jsonschema:"damage discharged at each rotation step from preceding final-damage deposits; included in actionDamage"`
	moveInputs      map[string]models.AgentAttribute
	moveCrit        map[string]float64
	ActionCritRates []float64                        `json:"actionCritRates,omitempty" jsonschema:"effective combat critical rate after capping each rotation step independently"`
	ReactionEvents  []ReactionEvent                  `json:"reactionEvents,omitempty"`
	ActionBonuses   []models.AgentAttribute          `json:"actionBonuses,omitempty" jsonschema:"move-specific bonuses for the actual stage and damage element of each rotation step"`
	ActionDamage    []float64                        `json:"actionDamage,omitempty" jsonschema:"damage expectation of each selected rotation step including repetitions"`
	MoveBonuses     map[string]models.AgentAttribute `json:"moveBonuses,omitempty" jsonschema:"move-specific bonuses for each move included in this rotation, before mixing its damage contribution"`
	DazeBonuses     map[string]float64               `json:"dazeBonuses,omitempty" jsonschema:"additional primary-target daze by move family beyond the combat panel's universal daze bonus"`
	MoveShares      map[string]float64               `json:"moveShares,omitempty" jsonschema:"fractions of this build's simulated direct damage after move-specific effects"`
	EffectiveHits   *AffixHits                       `json:"effectiveHits,omitempty"`
	FullCritPanel   float64                          `json:"fullCritPanel,omitempty" jsonschema:"out-of-combat critical rate needed to cap every modeled damaging step"`
	Discs           [6]*Disc                         `json:"discs"`
	Score           float64                          `json:"score"`
	Slots           [6]string                        `json:"slots"`
	Panel           models.AgentAttribute            `json:"panel"`
	Combat          models.AgentAttribute            `json:"combat"`
	Sets            map[string]int                   `json:"sets"`
}
type Gain struct {
	Key     string  `json:"key"`
	Roll    float64 `json:"roll"`
	GainPct float64 `json:"gainPct"`
}
type SetComparison struct {
	SameStatsScore *float64 `json:"sameStatsScore,omitempty" jsonschema:"hypothetical score with the original six main and substats held fixed and only the set names changed"`
	FourPiece      string   `json:"fourPiece"`
	TwoPiece       string   `json:"twoPiece"`
	Evaluated      int64    `json:"evaluated"`
	BestScore      *float64 `json:"bestScore,omitempty"`
}
type Result struct {
	EngineConditions   []TriggerPreview        `json:"engineConditions,omitempty"`
	AppliedSetTriggers map[string]float64      `json:"appliedSetTriggers,omitempty"`
	SetTriggerBasis    map[string]TriggerBasis `json:"setTriggerBasis,omitempty"`
	EngineStackBasis   *TriggerBasis           `json:"engineStackBasis,omitempty"`
	ReportID           string                  `json:"reportId,omitempty"`
	Agent              *Agent                  `json:"agent,omitempty"`
	Pool               *SearchPool             `json:"pool,omitempty"`
	Capture            *CaptureSummary         `json:"capture,omitempty"`
	Candidates         []int                   `json:"candidates,omitempty"`
	Representatives    []int                   `json:"representatives,omitempty"`
	SetComparisons     []SetComparison         `json:"setComparisons,omitempty"`
	CritCap            float64                 `json:"critCap,omitempty"`
	TeamEffects        []TeamEffect            `json:"teamEffects,omitempty"`
	TeamLoadouts       []SupportLoadout        `json:"teamLoadouts,omitempty"`
	DiscFree           *DiscFreeBasis          `json:"discFree,omitempty"`
	Input              AnalysisInput           `json:"input"`
	Baseline           Build                   `json:"baseline"`
	Alternative        *Build                  `json:"alternative,omitempty"`
	GainPct            float64                 `json:"gainPct"`
	Rolls              []Gain                  `json:"rolls" jsonschema:"next standard substat gains relative to the original build"`
	AlternativeRolls   []Gain                  `json:"alternativeRolls,omitempty" jsonschema:"next standard substat gains relative to the alternative build"`
	Weights            Weights                 `json:"weights"`
	Warnings           []string                `json:"warnings"`
	Evaluated          int64                   `json:"evaluated"`
	Excluded           int                     `json:"excluded"`
}
type Report struct {
	ID      string  `json:"id"`
	Agent   string  `json:"agent"`
	Kind    string  `json:"kind"`
	At      string  `json:"at"`
	GainPct float64 `json:"gainPct"`
}
type SavedReport struct {
	Report
	Result       *Result `json:"result,omitempty"`
	LegacyParams string  `json:"legacyParams,omitempty"`
	LegacyResult string  `json:"legacyResult,omitempty"`
}
type preparedDisc struct {
	id   string
	stat models.DriverDiskStat
}
type evaluator struct {
	stored            []storedShare
	reactionEvents    []reactionEvent
	scoredEvent       *reactionEvent
	combatWindows     []WindowState
	hitGroups         []rotationGroup
	engineConditions  []TriggerPreview
	moves             []weightedMove
	moveEffects       bool
	triggers          map[string]float64
	triggerAttrs      map[string]models.AgentAttribute
	triggerThresholds map[string][]models.PanelBonus
	triggerBasis      map[string]TriggerBasis
	engineStacks      *int
	engineBasis       *TriggerBasis
	wearerSpecialty   string
	teamSets          map[string]bool
	teamEffects       []TeamEffect
	team              TeamPreview
	param             models.DamageParam
	sets              models.SDriversInfo
	weights           Weights
}

func (e *evaluator) run(slots [6]preparedDisc, extra models.DriverDiskStat) (Build, error) {
	return e.build(slots, extra, nil)
}

func (e *evaluator) build(slots [6]preparedDisc, extra models.DriverDiskStat, shares map[string]float64) (Build, error) {
	var ids [6]string
	var rolls models.AgentAttribute
	counts := map[string]int{}
	for i, d := range slots {
		if d.id != "" {
			counts[d.stat.Name]++
			rolls.AddDisk(d.stat)
			ids[i] = d.id
		}
	}
	out, err := e.buildSets(counts, rolls, extra, shares)
	out.Slots = ids
	return out, err
}

func (e *evaluator) buildSets(counts map[string]int, rolls models.AgentAttribute, extra models.DriverDiskStat, shares map[string]float64) (Build, error) {
	var out Build
	set := models.DriverDiskSet{FullDriverInfos: e.sets, SetMap: counts, SetAttribute: models.CommonAttribute{OutGame: rolls}}
	if err := set.ParseOutGame(); err != nil {
		return out, err
	}
	for name, count := range counts {
		if count < 4 {
			continue
		}
		rule, _ := e.sets.GetInfo(name)
		if len(rule.Daze) > 0 {
			out.DazeBonuses = map[string]float64{}
			for _, effect := range rule.Daze {
				if effect.Pieces <= count {
					for _, move := range effect.Moves {
						out.DazeBonuses[move] += effect.Bonus
					}
				}
			}
		}
		if rule.BuffSpecialty != "" && !e.teamSets[name] && e.wearerSpecialty == rule.BuffSpecialty {
			set.SetAttribute.InGame.Add(rule.Piece4.Buff)
		}
		if attr, ok := e.triggerAttrs[name]; ok {
			set.SetAttribute.InGame.Add(attr)
		}
		set.TriggeredPanel = append(set.TriggeredPanel, e.triggerThresholds[name]...)
	}
	p := e.param
	p.DriverDisks = set
	p.TestData.Disk = extra
	if shares != nil {
		for _, effect := range p.CombatEffects {
			if effect.Rule.CombatInput && (len(effect.Rule.Moves) > 0 || len(effect.Rule.Techniques) > 0) {
				out.moveInputs = make(map[string]models.AgentAttribute, len(e.moves))
				break
			}
		}
	}
	r, minRawCrit, err := e.rotationDamage(p, shares, &out)
	if err != nil {
		return out, err
	}
	if r.Output <= 0 || math.IsInf(r.Output, 0) || math.IsNaN(r.Output) {
		return out, fmt.Errorf("当前基础面板不能生成正的伤害期望，请核对基础攻击、异常精通及模型")
	}
	out.Score = r.Output
	out.Panel = r.OutGameAttr
	out.Combat = r.InGameAttr
	if e.param.AgentInfo.Specialty != models.SpecialtyAnomaly && len(e.hitGroups) == 0 {
		out.FullCritPanel = max(0, models.CriticalRateCap(e.param.AgentInfo.Specialty)-(minRawCrit-r.OutGameAttr.CriticalRate))
	}
	out.Combat.Attack = r.Damage.Attack
	out.Combat.HP = r.Damage.HP
	out.Combat.AnomalyMastery = r.Damage.AnomalyMastery
	out.Combat.SheerForce = r.Damage.SheerForce
	out.Sets = set.SetMap
	if event := e.scoredEvent; event != nil {
		rates := event.rule.Rates[e.param.Attribute]
		if rates == nil {
			rates = event.rule.Rates["original"]
		}
		out.Score *= event.percent(rates, &out) / 100 * float64(event.count)
	}
	if len(e.hitGroups) > 0 {
		out.Score = 0
		out.Combat.CriticalRate = 0
		clear(shares)
		for _, group := range e.hitGroups {
			var partShares map[string]float64
			if shares != nil {
				partShares = make(map[string]float64, len(group.eval.moves))
			}
			part, err := group.eval.buildSets(counts, rolls, extra, partShares)
			if err != nil {
				return out, err
			}
			amount := group.weight * part.Score
			if e.stored != nil {
				amount *= 1 + e.stored[group.stepIndex-1].fraction
			}
			out.Score += amount
			// A high-crit step cannot compensate for an earlier uncapped one.
			out.FullCritPanel = max(out.FullCritPanel, part.FullCritPanel)
			out.Combat.CriticalRate += group.weight * part.Combat.CriticalRate
			for key, fraction := range partShares {
				shares[key] += fraction * amount
			}
		}
		for key := range shares {
			shares[key] /= out.Score
		}
	}
	return out, nil
}
func gain(base, next float64) float64 { return (next/base - 1) * 100 }

func (e *evaluator) rollGains(build *Build) ([]Gain, error) {
	build.Summon = e.summonPreview(build)
	for _, event := range e.reactionEvents {
		build.ReactionEvents = append(build.ReactionEvents, event.view(build))
	}
	var slots [6]preparedDisc
	for i, disc := range build.Discs {
		if disc != nil {
			slots[i] = preparedDisc{disc.ID, disc.model()}
		}
	}
	if e.weights.Source != "default" {
		build.MoveShares = make(map[string]float64, len(e.moves))
		detail, err := e.build(slots, models.DriverDiskStat{}, build.MoveShares)
		if err != nil {
			return nil, err
		}
		if len(e.hitGroups) == 0 {
			build.MoveBonuses = e.scopedMoveBonuses(&detail)
		}
		if seq := e.weights.Sequence; seq != nil {
			build.ActionDamage = make([]float64, len(seq.Steps))
			if e.param.AgentInfo.Specialty != models.SpecialtyAnomaly {
				build.ActionCritRates = make([]float64, len(seq.Steps))
			}
			if len(e.hitGroups) == 0 {
				sequenceContributions(build.ActionDamage, seq, rotationGroup{}, e.weights.Shares, build.MoveShares, build.Score)
				for i := range build.ActionCritRates {
					build.ActionCritRates[i] = detail.moveCrit[seq.Steps[i].Move]
				}
			} else {
				build.ActionBonuses = make([]models.AgentAttribute, len(seq.Steps))
				for _, group := range e.hitGroups {
					local := map[string]float64{}
					part, err := group.eval.build(slots, models.DriverDiskStat{}, local)
					if err != nil {
						return nil, err
					}
					sequenceContributions(build.ActionDamage, seq, group, group.eval.weights.Shares, local, part.Score)
					bonuses := group.eval.scopedMoveBonuses(&part)
					for i, step := range seq.Steps {
						if group.includes(i, step) {
							build.ActionBonuses[i] = bonuses[step.Move]
							if build.ActionCritRates != nil {
								build.ActionCritRates[i] = part.moveCrit[step.Move]
							}
						}
					}
				}
				if len(e.stored) > 0 {
					build.StoredDamage = make([]float64, len(seq.Steps))
					for i, mark := range e.stored {
						if mark.release >= 0 {
							build.StoredDamage[mark.release] += build.ActionDamage[i] * mark.fraction
						}
					}
					for i, stored := range build.StoredDamage {
						build.ActionDamage[i] += stored
					}
				}
			}
		}
	}
	var gains []Gain
	for _, def := range StatDefs {
		if def.Roll == 0 {
			continue
		}
		var delta models.DriverDiskStat
		fillStat(&delta.Sub, Stats{def.Key: def.Roll})
		after, err := e.run(slots, delta)
		if err != nil {
			return nil, err
		}
		gains = append(gains, Gain{def.Key, def.Roll, gain(build.Score, after.Score)})
	}
	sort.SliceStable(gains, func(i, j int) bool { return gains[i].GainPct > gains[j].GainPct })
	return gains, nil
}

func (e *evaluator) scopedMoveBonuses(build *Build) map[string]models.AgentAttribute {
	bonuses := map[string]models.AgentAttribute{}
	element := e.param.HitElement
	if element == "" {
		element = e.param.Attribute
	}
	for _, m := range e.moves {
		bonus := m.buff
		bonus.CommonDamageBonus += m.setBonus(build.Sets, e.triggers)
		for family, amount := range build.DazeBonuses {
			if matchesMove(m.name, []string{family}, e.param.Aftershock) {
				bonus.DazeBonus += amount
			}
		}
		for _, effect := range e.param.CombatEffects {
			stepWindow := e.weights.triggerStep > 0 && (e.weights.WindowSteps[effect.Rule.Window] != nil || e.weights.WindowSteps[effect.Rule.StackWindow] != nil)
			if (stepWindow || len(effect.Rule.Moves) > 0 || len(effect.Rule.Techniques) > 0) && effect.Applies(m.name, element, e.param.Aftershock) {
				panel := build.Panel
				if effect.Rule.CombatInput {
					panel = build.moveInputs[m.name]
				}
				bonus.Add(effect.Rule.Bonus.Scaled(effect.Amount(panel)))
			}
		}
		if bonus != (models.AgentAttribute{}) {
			bonuses[m.name] = bonus
		}
	}
	return bonuses
}

func (c *Catalog) loadout(a Agent) (models.DamageParam, []string) {
	warnings := []string{}
	info, lookupErr := c.Agents.GetInfo(a.Name)
	if lookupErr != nil {
		warnings = append(warnings, "角色目录缺少「"+a.Name+"」的战斗被动，结果使用当前基础面板与已配置加成")
	}
	if info.Growth != nil && len(info.CombatEffects) == 0 && len(info.MoveEffects) == 0 && len(info.Stars) == 0 && info.CorePassive == (models.CommonAttribute{}) && info.Buff == (models.AgentAttribute{}) && info.Rotation == nil {
		warnings = append(warnings, "「"+a.Name+"」已收录属性成长，核心技、影画的战斗效果和循环仍待核验")
	}
	if a.Element != "" {
		info.SelfAttribute = a.Element
	}
	if a.Specialty != "" {
		info.Specialty = a.Specialty
	}
	info.Name = a.Name
	info.Star = a.Rank
	info.Features.CritDamageToRate = info.InitialCritFromDamage
	if info.SheerFrom != nil {
		info.Features.Attribute2Sheer = info.SheerFrom.From
	}
	engine := models.WeaponEngine{}
	if a.Engine != "" {
		var err error
		engine, err = c.Engines.GetInfo(a.Engine, max(1, a.EngineRank))
		if err != nil {
			warnings = append(warnings, "音擎「"+a.Engine+"」缺少对应星级的战斗被动数据")
		}
		rule := c.Engines.Find(a.Engine)
		if rule != nil && rule.Specialty == info.Specialty {
			engine.PassiveOutGame.Add(rule.PassivePanel(a.Name, info.SelfAttribute, max(1, a.EngineRank)))
		}
		if rule != nil && rule.Growth != nil {
			engine.OutGame = models.AgentAttribute{}
			if a.EngineLevel > 0 || a.EngineLevelKnown {
				var growErr error
				engine.OutGame, growErr = rule.Growth.At(a.EngineLevel, a.EnginePromotion)
				if growErr != nil {
					warnings = append(warnings, growErr.Error())
				}
			} else if a.Recorded == nil {
				warnings = append(warnings, "音擎等级缺失，基础与进阶属性待确认")
			}
		}
		if rule != nil && rule.Specialty != "" && rule.Specialty != info.Specialty {
			engine = models.WeaponEngine{OutGame: engine.OutGame}
			warnings = append(warnings, "音擎特性与代理人不符，仅计基础与进阶属性")
		}
	}
	var fixed models.AgentAttribute
	if a.Base != nil {
		info.Attribute = *a.Base
		if info.Growth != nil && len(info.Growth.Core) == 7 {
			info.CorePassive.OutGame = info.Growth.Core[coreEnhancement(a)]
		}
	} else if a.Recorded != nil {
		info.Attribute, fixed = c.calibrate(a.Recorded)
		if info.Features.CritDamageToRate == 0 {
			info.Features.CritDamageToRate = initialCritConversion(a.Skills)
		}
		fixed.CriticalRate -= info.Features.CritDamageToRate * a.Recorded.Final["critical_damage"]
		if _, ok := a.Recorded.Final["sheer_force"]; ok && info.SheerFrom != nil {
			fixed.SheerForce -= info.SheerFrom.From(models.AgentAttribute{Attack: a.Recorded.Final["attack"], HP: a.Recorded.Final["hp"]})
		}
		info.CorePassive.OutGame = models.AgentAttribute{}
		engine.OutGame = models.AgentAttribute{}
		engine.PassiveOutGame = models.AgentAttribute{}
		info.Stars = slices.Clone(info.Stars)
		for i := range info.Stars {
			info.Stars[i].OutGame = models.AgentAttribute{}
		}
	} else if g := info.Growth; g != nil {
		info.CorePassive.OutGame = models.AgentAttribute{}
		info.Attribute = models.AgentAttribute{}
		attrs, err := g.At(a.Level, a.Promotion, coreEnhancement(a))
		if err != nil {
			warnings = append(warnings, err.Error())
		} else {
			info.Attribute = attrs
		}
	}
	if info.Growth != nil && a.Recorded == nil && a.Base == nil && a.Promotion == nil && a.Level >= 10 && a.Level <= 50 && a.Level%10 == 0 {
		warnings = append(warnings, "当前等级位于突破节点且未指定阶段，按本次突破前的面板计算")
	}
	if info.MaxPotential > 0 && a.Potential == nil {
		warnings = append(warnings, "战绩未记录已解锁的潜能档位，角色效果按未觉醒模拟")
	}
	if a.Recorded == nil && a.Potential != nil && *a.Potential >= 0 && *a.Potential < len(info.PotentialPanel) {
		info.CorePassive.OutGame.Add(info.PotentialPanel[*a.Potential])
	}
	if info.Specialty == models.SpecialtyArmorer && a.Recorded != nil && a.Recorded.Final["sharp_crit_damage"] == 0 {
		if value, err := strconv.ParseFloat(strings.TrimSuffix(a.Panel["锐暴伤害"], "%"), 64); err == nil {
			fixed.SharpCritDamage = value / 100
		}
	}
	p := models.DamageParam{AgentInfo: info, WeaponEngine: engine, Attribute: info.SelfAttribute}
	p.TestData.Attribute.OutGame = fixed
	return p, warnings
}

func (c *Catalog) evaluator(a Agent, in AnalysisInput, ws []Weights, settings []EquipmentTriggerSetting, roster []Agent, discs []Disc) (evaluator, []string, error) {
	e := evaluator{sets: c.Sets}
	p, warnings := c.loadout(a)
	info := p.AgentInfo
	seq, err := resolveSequence(info, activeSkillLevels(a), a.Rank, agentPotential(a), in.ActionSequence)
	if err != nil {
		return e, nil, err
	}
	if seq != nil {
		if in.MoveShares != nil || in.Model == "anomaly" {
			return e, nil, fmt.Errorf("所选动作按直接伤害倍率计算，须单独使用动作序列")
		}
		if in.Model == "" && info.Specialty == models.SpecialtyAnomaly {
			in.Model = "direct"
		}
		in.MoveShares = seq.MoveShares
	}
	if rule := info.CoreWindow; rule != nil {
		active := rule.DefaultActive
		if in.CoreActive != nil {
			active = *in.CoreActive
		}
		if active {
			info.CorePassive.InGame.Add(rule.Levels[coreEnhancement(a)])
			for rank := 1; rank <= a.Rank; rank++ {
				info.CorePassive.InGame.Add(rule.RankBonuses[rank])
			}
		}
	} else if in.CoreActive != nil {
		return e, nil, fmt.Errorf("当前代理人没有已建模的核心技触发窗口")
	}
	buff := in.Buff
	team, err := c.resolveTeam(a, in, roster, discs, settings)
	if err != nil {
		return e, nil, err
	}
	if team.incomplete != "" {
		return e, nil, fmt.Errorf("%s", team.incomplete)
	}
	if in.groupWeights != nil {
		e.weights = *in.groupWeights
	} else {
		e.weights, err = resolveWeights(ws, in, team.attackAlly)
		if err != nil {
			return e, nil, err
		}
		if seq != nil {
			e.weights.Sequence, e.weights.Reason = seq, "按本次手法、各段伤害属性、释放次数和有效技能等级复算。"+info.Source
		} else if e.weights.Sequence != nil {
			seq = e.weights.Sequence
			if in.Model == "anomaly" {
				return e, nil, fmt.Errorf("直接伤害参考循环不能用于异常结算，请选择本次异常模型或关闭参考循环")
			}
			if in.Model == "" && info.Specialty == models.SpecialtyAnomaly {
				in.Model = "direct"
			}
		}
	}
	reaction := activeReaction(info, in, e.weights)
	e.reactionEvents = resolveReactionEvents(info, team.party[0], team.party, in.Stun)
	if in.ReactionEvent != "" {
		for i := range e.reactionEvents {
			event := &e.reactionEvents[i]
			r := event.rule
			if r.Name == in.ReactionEvent && r.Reaction != "" && r.Reaction == reaction && (r.Rates[info.SelfAttribute] != nil || r.Rates["original"] != nil) {
				e.scoredEvent = event
				break
			}
		}
		if e.scoredEvent == nil {
			return e, nil, fmt.Errorf("所选异常事件与本次代理人、原异常属性、反应种类、影画或队伍条件不符")
		}
		warnings = append(warnings, "本次按本人独立施加的同属性异常计算单次事件。参考倍率随每组驱动盘的面板重新求值。")
	}
	team.selectReaction(reaction)
	e.team, e.teamSets, e.teamEffects = team, team.teamSets, team.Effects
	warnings = append(warnings, team.Warnings...)
	for _, effect := range team.Effects {
		if effect.AboveInitialAttack != nil {
			p.TeamThresholds = append(p.TeamThresholds, models.PanelBonus{Stat: "higher_initial_attack", Minimum: *effect.AboveInitialAttack, Bonus: effect.Buff})
		} else if len(effect.Moves) == 0 {
			buff.Add(effect.Buff)
		}
	}
	for i, m := range team.Members {
		t := &in.Team[i]
		t.FollowEquippedSet = t.Mode != "" && (t.Set == "" || t.FollowEquippedSet || len(t.DiscOverrides) > 0)
		in.Team[i].Rank, in.Team[i].Engine, in.Team[i].EngineRank, in.Team[i].Set = m.Rank, m.Engine.Name, m.Engine.Rank, m.Set
	}
	if in.MonsterLevel < 0 {
		return e, nil, fmt.Errorf("敌人等级不能为负数")
	}
	td := models.TestData{AgentLevel: a.Level, LevelBase: calc.DefenseLevelFactor(a.Level), MonsterLevel: in.MonsterLevel, MonsterBaseDefense: 60, DamageMultiplier: 1, Attribute: models.CommonAttribute{InGame: buff}}
	if !slices.Contains([]string{"", "elemental", "disorder", "abloom", "wind", "turbulence", "weathering"}, in.AnomalyReaction) {
		return e, nil, fmt.Errorf("未知的异常反应")
	}
	td.AnomalyReaction = in.AnomalyReaction
	if in.ReactionCoefficient != nil && *in.ReactionCoefficient < 0 {
		return e, nil, fmt.Errorf("异常基础倍率不能为负")
	}
	td.ReactionCoefficient = in.ReactionCoefficient
	if reaction == "disorder" && in.ReactionCoefficient == nil {
		warnings = append(warnings, "当前按单位紊乱倍率比较。输入本次反应的基础倍率后，才可计入月城柳等角色追加的固定倍率。")
	}
	if reaction == "turbulence" && in.ReactionCoefficient == nil {
		warnings = append(warnings, "当前按单位乱流倍率比较。输入本次乱流基础倍率可计入消耗风蚀追加的固定倍率。")
	}
	if in.MonsterDefense < 0 {
		return e, nil, fmt.Errorf("怪物基础防御不能为负")
	}
	if in.MonsterDefense > 0 {
		td.MonsterBaseDefense = in.MonsterDefense
	}
	td.Attribute.OutGame = p.TestData.Attribute.OutGame
	td.Attribute.OutGame.Add(in.OutGameBuff)
	if info.Specialty != models.SpecialtyArmorer && info.Attribute.Attack <= 0 {
		return e, nil, fmt.Errorf("缺少 %s 的基础攻击，请同步米游社面板或填写基础属性", a.Name)
	}
	model := in.Model
	if model == "" {
		model = info.DamageModel
	}
	switch model {
	case "sharp":
		if info.Specialty != models.SpecialtyArmorer {
			return e, nil, fmt.Errorf("锐化伤害模型需要锋御代理人")
		}
	case "direct":
		info.Specialty = models.SpecialtyAttack
	case "rupture", "anomaly":
		info.Specialty = model
	case "":
	default:
		return e, nil, fmt.Errorf("未知伤害模型")
	}
	if info.Specialty == models.SpecialtyArmorer {
		if info.Attribute.Defense <= 0 || info.Attribute.SharpCritDamage+p.TestData.Attribute.OutGame.SharpCritDamage <= 0 {
			return e, nil, fmt.Errorf("请同步锋御代理人的防御白值和锐暴伤害")
		}
	} else if info.Attribute.Attack <= 0 {
		return e, nil, fmt.Errorf("此模型需要基础攻击力")
	}
	if info.Specialty == models.SpecialtyRupture {
		if info.Features.Attribute2Sheer == nil {
			return e, nil, fmt.Errorf("尚无 %s 的贯穿力转换公式", a.Name)
		}
	}
	e.param = models.DamageParam{AgentInfo: info, WeaponEngine: p.WeaponEngine, TeamThresholds: p.TeamThresholds, Attribute: info.SelfAttribute, HitElement: in.hitElement, TestData: td, Stun: in.Stun}
	if _, row := info.TechniqueRow(in.hitTechnique, in.hitStage); row != nil {
		e.param.HitScaleStat = row.ScaleStat
	}
	e.param.Aftershock = slices.ContainsFunc(info.Aftershocks, func(r models.AftershockRule) bool {
		return agentPotential(a) >= r.MinPotential && slices.Contains(r.Techniques, in.hitTechnique) && (len(r.Stages) == 0 || slices.Contains(r.Stages, in.hitStage)) && partyEligible(team.party[0], team.party, r.Party)
	})
	e.param.CombatEffects, e.combatWindows, err = resolvedCombatEffects(team.party[0], team.party[0], team.party, info, in.CombatWindows, in.CombatStacks, in.Stun)
	if err != nil {
		return e, nil, err
	}
	byTechnique := len(info.Aftershocks) > 0 || slices.ContainsFunc(e.param.CombatEffects, func(f models.ActiveCombatEffect) bool { return len(f.Rule.Techniques) > 0 })
	e.param.CombatEffects = slices.DeleteFunc(e.param.CombatEffects, func(f models.ActiveCombatEffect) bool {
		return team.uniqueRoleEffects[f.Rule.Unique] || !models.MatchesReaction(f.Rule.Reactions, reaction) ||
			len(f.Rule.Techniques) > 0 && (!slices.Contains(f.Rule.Techniques, in.hitTechnique) || len(f.Rule.Stages) > 0 && !slices.Contains(f.Rule.Stages, in.hitStage))
	})
	for _, f := range e.param.CombatEffects {
		if len(f.Rule.Moves) > 0 {
			e.moveEffects = true
			break
		}
	}
	if e.weights.Source == "default" {
		warnings = append(warnings, e.weights.Reason)
	}
	e.wearerSpecialty = p.AgentInfo.Specialty
	err = e.prepareRotation(in, c.Engines.Find(a.Engine), settings)
	if err != nil {
		return e, nil, err
	}
	if seq != nil {
		byTechnique = byTechnique || slices.ContainsFunc(seq.Steps, func(step RotationStep) bool {
			_, row := info.TechniqueRow(step.Technique, step.Stage)
			return row != nil && row.ScaleStat != ""
		})
		e.stored = storedShares(info.StoredDamage, seq, a.Rank, e.combatWindows)
		e.weights.WindowSteps = e.weights.activeWindowSteps(in, e.combatWindows, info, team.party)
		byStep := len(e.weights.WindowSteps) > 0 || e.weights.Source == "preset" && slices.ContainsFunc(settings, func(s EquipmentTriggerSetting) bool {
			return s.Agent == a.Name && s.Source == "preset" && s.Scenario == e.weights.Reference && len(s.ByAction) > 0
		})
		for _, group := range groupSequence(seq, info.SelfAttribute, byTechnique, byStep || len(e.stored) > 0) {
			part := in
			part.ActionSequence, part.hitElement, part.MoveShares = nil, group.element, group.shares
			part.hitTechnique, part.hitStage = group.technique, group.stage
			part.applyWindowStep(e.weights.WindowSteps, e.combatWindows, group.stepIndex)
			weights := e.weights
			weights.Sequence, weights.Shares = nil, group.shares
			weights.triggerStep = group.stepIndex
			part.groupWeights = &weights
			part.Team = slices.Clone(in.Team)
			sub, _, err := c.evaluator(a, part, ws, settings, roster, discs)
			if err != nil {
				return e, nil, err
			}
			group.eval = &sub
			e.hitGroups = append(e.hitGroups, group)
		}
	}
	for _, condition := range e.engineConditions {
		if condition.Source == "unknown" {
			warnings = append(warnings, condition.Name+"的触发值待估算")
		}
	}
	return e, warnings, err
}

type analysisSnapshot struct {
	catalog  *Catalog
	agent    Agent
	roster   []Agent
	discs    []Disc
	weights  []Weights
	settings []EquipmentTriggerSetting
}

func (s *Service) analysisData(ctx context.Context, in AnalysisInput) (analysisSnapshot, error) {
	var data analysisSnapshot
	var agents []Agent
	var discs []Disc
	var weights []Weights
	var catalog *Catalog
	var i int
	err := s.Store.transaction(ctx, func(tx *sql.Tx) (err error) {
		if catalog, err = s.catalogFor(ctx, tx); err != nil {
			return err
		}
		if agents, err = listRecords[Agent](ctx, tx, "agent"); err != nil {
			return err
		}
		i = slices.IndexFunc(agents, func(a Agent) bool { return a.Name == in.Agent })
		if i < 0 {
			return fmt.Errorf("请先选择已入库的代理人")
		}
		if in.Training != nil {
			if agents[i], err = catalog.trainedAgent(agents[i], *in.Training); err != nil {
				return err
			}
		}
		if weights, err = catalog.weightProfiles(ctx, tx, agents); err != nil {
			return err
		}
		if data.settings, err = catalog.triggerSettings(ctx, tx); err != nil {
			return err
		}
		discs, err = scanDiscs(ctx, tx, "")
		if err != nil {
			return err
		}
		return fillDiscIcons(ctx, tx, discs)
	})
	if err != nil {
		return data, err
	}
	data.catalog, data.agent, data.roster, data.discs, data.weights = catalog, agents[i], agents, discs, weights
	return data, nil
}

func (s *Service) Analyze(ctx context.Context, in AnalysisInput, optimize bool) (Result, error) {
	return s.analyze(ctx, in, optimize, nil)
}

func (s *Service) Optimize(ctx context.Context, in AnalysisInput, progress func(SearchProgress)) (Result, error) {
	return s.analyze(ctx, in, true, progress)
}

func (s *Service) analyze(ctx context.Context, in AnalysisInput, optimize bool, progress func(SearchProgress)) (Result, error) {
	var r Result
	var total int64
	emit := func(stage string) {
		if progress != nil {
			progress(SearchProgress{Stage: stage, Evaluated: r.Evaluated, Total: total})
		}
	}
	emit("preparing")
	if err := in.validateScope(optimize); err != nil {
		return r, err
	}
	data, err := s.analysisData(ctx, in)
	if err != nil {
		return r, err
	}
	catalog, agent, discs := data.catalog, data.agent, data.discs
	in.Team = slices.Clone(in.Team)
	e, warnings, err := catalog.evaluator(agent, in, data.weights, data.settings, data.roster, discs)
	if err != nil {
		return r, err
	}
	baseParam, _ := catalog.loadout(agent)
	basis := catalog.discFree(agent, baseParam)
	r.DiscFree = &basis
	warnings = append(warnings, basis.Warnings...)
	r.Input = in
	if optimize && len(in.Slots) == 0 {
		// An empty search scope means all six slots. A single-disc evaluation can keep an empty checkbox selection.
		r.Input.Slots = nil
	}
	r.Input.EngineStacks = e.engineStacks
	r.EngineStackBasis = e.engineBasis
	r.EngineConditions = e.engineConditions
	// Keep the displayed properties, including specialty resources outside the
	// damage model, as they were when this report was calculated.
	agent.Skills, agent.Base, agent.Recorded = nil, nil, nil
	agent.PotentialStages = nil
	r.Agent, r.Capture = &agent, in.capture
	r.CritCap = models.CriticalRateCap(e.param.AgentInfo.Specialty)
	if optimize && in.FullCrit && e.param.AgentInfo.Specialty == models.SpecialtyAnomaly {
		return r, fmt.Errorf("异常伤害模型不使用暴击判定")
	}
	r.TeamEffects = e.teamEffects
	r.TeamLoadouts = e.team.Members
	r.Weights = e.weights
	r.Warnings = warnings
	var current [6]preparedDisc
	var pools [6][]preparedDisc
	var replacement preparedDisc
	var replacementSlot int
	unknown := map[string]bool{}
	var layout setLayout
	var filter *poolFilter
	candidateID := in.Candidate
	if optimize {
		// Keep the editor's single-disc selection in the report. Only evaluate it in single-disc mode.
		candidateID = ""
		layout, err = in.setLayout(discs)
		if err != nil {
			return r, err
		}
		filter = newPoolFilter(in, len(discs), layout.limits)
		filter.reserved = e.team.reserved
		r.Pool = &filter.snapshot
	}
	for _, d := range discs {
		d.Owner = e.team.owner(d)
		eligible := optimize && filter.admit(d)
		if len(d.Unknown) > 0 {
			if d.Owner == in.Agent || d.ID == candidateID {
				return r, fmt.Errorf("%s %d 号位有未收录的战绩属性，请在库存中校对：%v", d.Set, d.Slot, d.Unknown)
			}
			continue
		}
		p := preparedDisc{d.ID, d.model()}
		if d.Owner == in.Agent {
			current[d.Slot-1] = p
		}
		if candidateID == d.ID {
			if owner := e.team.reserved[d.ID]; owner != "" {
				return r, fmt.Errorf("该盘已分配给本方案队友 %s", owner)
			}
			if !in.IncludeOccupied {
				if d.Unverified {
					return r, fmt.Errorf("该盘的佩戴者待确认")
				}
				if d.Owner != "" && d.Owner != in.Agent {
					return r, fmt.Errorf("该盘已由 %s 佩戴", d.Owner)
				}
			}
			replacement = p
			replacementSlot = d.Slot - 1
		}
		if eligible {
			pools[d.Slot-1] = append(pools[d.Slot-1], p)
		}
		if d.Owner == in.Agent || candidateID == d.ID || eligible {
			if _, err := catalog.Sets.GetInfo(d.Set); err != nil {
				unknown[d.Set] = true
			}
		}
	}
	names := []string{}
	for name := range unknown {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		r.Warnings = append(r.Warnings, "未配置「"+name+"」的套装加成，已计盘面词条")
	}
	if r.Baseline, err = e.run(current, models.DriverDiskStat{}); err != nil {
		return r, err
	}
	if optimize {
		r.Excluded = r.Pool.Filtered["occupied"] + r.Pool.Filtered["unverified"] + r.Pool.Filtered["team"]
		r.Candidates, r.Representatives = make([]int, 6), make([]int, 6)
		dominance := layout.canPrune(&e)
		for i, pool := range pools {
			if err := ctx.Err(); err != nil {
				return r, err
			}
			if len(pool) == 0 {
				return r, fmt.Errorf("%d 号位没有符合占用和过滤条件的驱动盘", i+1)
			}
			// Prefer keeping the current piece when two options produce the same score.
			for j, p := range pool {
				if p.id == current[i].id {
					pool[0], pool[j] = pool[j], pool[0]
					break
				}
			}
			r.Candidates[i] = len(pool)
			pools[i] = e.representatives(pool, current[i].id, dominance)
			r.Representatives[i] = len(pools[i])
		}
		r.Pool.markRepresentatives(pools)
		r.Pool.summarizeSets(in, r.Baseline.Sets)
		var selected [6]preparedDisc
		counts := make(map[string]int, 6)
		pairIndex := map[setPair]int{}
		for _, pair := range layout.pairs {
			pairIndex[pair] = len(r.SetComparisons)
			comparison := SetComparison{FourPiece: pair.four, TwoPiece: pair.two}
			if comparison.SameStatsScore, err = e.sameStatsScore(current, pair); err != nil {
				return r, err
			}
			r.SetComparisons = append(r.SetComparisons, comparison)
		}
		bestChanges := 7
		if progress != nil {
			total = layout.combinationCount(pools)
			emit("searching")
		}
		lastUpdate := time.Now()
		var visit func(int) error
		visit = func(slot int) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if slot == 6 {
				b, err := e.run(selected, models.DriverDiskStat{})
				if err != nil {
					return err
				}
				r.Evaluated++
				if progress != nil && r.Evaluated%64 == 0 && time.Since(lastUpdate) >= 200*time.Millisecond {
					emit("searching")
					lastUpdate = time.Now()
				}
				qualified := !in.FullCrit || b.Panel.CriticalRate+1e-10 >= b.FullCritPanel
				if len(pairIndex) > 0 {
					index, ok := pairIndex[pairFromCounts(b.Sets)]
					if !ok {
						return fmt.Errorf("求解结果不符合指定的四件与两件组合")
					}
					entry := &r.SetComparisons[index]
					entry.Evaluated++
					if qualified && (entry.BestScore == nil || b.Score > *entry.BestScore) {
						score := b.Score
						entry.BestScore = &score
					}
				}
				if !qualified {
					return nil
				}
				changes := 0
				for i, p := range selected {
					if p.id != current[i].id {
						changes++
					}
				}
				if r.Alternative == nil || b.Score > r.Alternative.Score+1e-8 || math.Abs(b.Score-r.Alternative.Score) <= 1e-8 && changes < bestChanges {
					r.Alternative = &b
					bestChanges = changes
				}
				return nil
			}
			for _, d := range pools[slot] {
				name := d.stat.Name
				counts[name]++
				if layout.possible(counts, len(selected)-slot-1) {
					selected[slot] = d
					if err := visit(slot + 1); err != nil {
						return err
					}
				}
				counts[name]--
			}
			return nil
		}
		if err = visit(0); err != nil {
			return r, err
		}
		if r.Alternative == nil {
			if in.FullCrit {
				return r, fmt.Errorf("当前范围没有同时满足套装和局内 %.0f%% 满暴的配装", r.CritCap*100)
			}
			return r, fmt.Errorf("没有满足套装件数及筛选条件的组合")
		}
	} else if candidateID != "" {
		if replacement.id == "" {
			return r, fmt.Errorf("未找到候选盘")
		}
		selected := current
		selected[replacementSlot] = replacement
		b, err := e.run(selected, models.DriverDiskStat{})
		if err != nil {
			return r, err
		}
		r.Alternative = &b
		r.Evaluated = 1
	}
	emit("finalizing")
	if r.Alternative != nil {
		r.GainPct = gain(r.Baseline.Score, r.Alternative.Score)
	}
	// An unknown four-piece effect can change the search winner even if it did
	// not win under the configured rules. Count distinct eligible slots.
	unmodeled := map[string]int{}
	if optimize {
		for _, pool := range pools {
			seen := map[string]bool{}
			for _, d := range pool {
				seen[d.stat.Name] = true
			}
			for name := range seen {
				unmodeled[name]++
			}
		}
		for name, count := range unmodeled {
			if layout.limits != nil {
				unmodeled[name] = min(count, layout.limits[name])
			}
		}
	}
	for _, build := range []*Build{&r.Baseline, r.Alternative} {
		if build != nil {
			for name, count := range build.Sets {
				unmodeled[name] = max(unmodeled[name], count)
			}
		}
	}
	r.AppliedSetTriggers = map[string]float64{}
	r.SetTriggerBasis = map[string]TriggerBasis{}
	var missingTriggers []string
	for name, value := range e.triggers {
		setName, _, _ := strings.Cut(name, "/")
		if unmodeled[setName] >= 4 || slices.Contains(layout.four, setName) {
			r.AppliedSetTriggers[name] = value
			r.SetTriggerBasis[name] = e.triggerBasis[name]
			if e.triggerBasis[name].Source == "unknown" {
				missingTriggers = append(missingTriggers, name)
			}
		}
	}
	if len(missingTriggers) > 0 {
		slices.Sort(missingTriggers)
		r.Warnings = append(r.Warnings, strings.Join(missingTriggers, "、")+"在该角色和循环下的触发效果尚未估算，配装排名仅计入这些套装的常驻效果")
	}
	var missingFour []string
	for name, count := range unmodeled {
		if count >= 4 && catalog.unconfiguredFour(name) {
			missingFour = append(missingFour, name)
		}
	}
	slices.Sort(missingFour)
	for _, name := range missingFour {
		r.Warnings = append(r.Warnings, "「"+name+"」的四件效果尚未计入伤害比较")
	}
	for i := range discs {
		d := &discs[i]
		slot := d.Slot - 1
		if r.Baseline.Slots[slot] == d.ID {
			r.Baseline.Discs[slot] = d
		}
		if r.Alternative != nil && r.Alternative.Slots[slot] == d.ID {
			r.Alternative.Discs[slot] = d
		}
	}
	r.Baseline.EffectiveHits = agent.EffectivePlan.countHits(r.Baseline.Discs)
	if r.Rolls, err = e.rollGains(&r.Baseline); err != nil {
		return r, err
	}
	if r.Alternative != nil {
		r.Alternative.EffectiveHits = agent.EffectivePlan.countHits(r.Alternative.Discs)
		if r.AlternativeRolls, err = e.rollGains(r.Alternative); err != nil {
			return r, err
		}
	}
	kind := "评估"
	if optimize {
		kind = "配装搜索"
	}
	stamp := now()
	r.ReportID = uuid.NewString()
	report := SavedReport{Report: Report{ID: r.ReportID, Agent: in.Agent, Kind: kind, At: stamp, GainPct: r.GainPct}, Result: &r}
	err = s.Store.transaction(ctx, func(tx *sql.Tx) error { return putRecord(ctx, tx, "report", report.ID, report) })
	if err == nil {
		emit("complete")
	}
	return r, err
}
