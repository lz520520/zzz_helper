package lab

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"zzz_helper/modules/zzz/models"
)

func scenarioName(s string) string {
	if name := strings.TrimSpace(s); name != "" {
		return name
	}
	return "默认"
}

func validateRotation(agent string, shares map[string]float64, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("请填写招式占比的依据")
	}
	total := 0.0
	for move, share := range shares {
		if (!slices.Contains(Moves, move) && !slices.Contains(moveVariants[agent], move)) || !(share >= 0 && share <= 1) {
			return fmt.Errorf("无效的招式占比 %s", move)
		}
		total += share
	}
	if total < .999999 || total > 1.000001 {
		return fmt.Errorf("招式占比总和须为 100%%")
	}
	return nil
}

func validatePreset(agent string, p *models.RotationPreset) error {
	if p.Name == "" || p.Name == "none" || p.Source == "" || p.Reason == "" || len(p.Actions) == 0 {
		return fmt.Errorf("参考循环须有名称、来源、手法说明与逐级动作倍率")
	}
	if p.MinRank < 0 || p.MinRank > 6 || p.MaxRank != nil && (*p.MaxRank < p.MinRank || *p.MaxRank > 6) ||
		p.MinPotential < 0 || p.MaxPotential != nil && *p.MaxPotential < p.MinPotential || len(p.Teammates) > 2 || p.EnergyCost < 0 {
		return fmt.Errorf("参考循环的影画、潜能、队友或能量条件无效")
	}
	for _, a := range p.Actions {
		if a.Name == "" || a.Count < 1 || len(a.Multipliers) == 0 ||
			!slices.Contains([]string{"basic_attack", "special_attack", "chain_attack", "dodge", "assist", "core_skill"}, a.Skill) {
			return fmt.Errorf("参考循环动作 %q 缺少技能、次数或倍率", a.Name)
		}
		if err := validateRotation(agent, map[string]float64{a.Move: 1}, p.Reason); err != nil {
			return err
		}
		for _, v := range a.Multipliers {
			if !(v > 0) || math.IsInf(v, 0) {
				return fmt.Errorf("%s 存在无效伤害倍率", a.Name)
			}
		}
	}
	return nil
}

func referenceWeights(a Agent, p *models.RotationPreset) Weights {
	w := Weights{RotationConditions: p.RotationConditions, Agent: a.Name, Source: "preset", Reference: p.Name, AttackAlly: p.AttackAlly, OptIn: p.OptIn}
	if a.Rank < p.MinRank || p.MaxRank != nil && a.Rank > *p.MaxRank {
		w.Reason = fmt.Sprintf("当前影画 %d 不满足「%s」的影画条件。", a.Rank, p.Name)
		return w
	}
	potential := agentPotential(a)
	if potential < p.MinPotential || p.MaxPotential != nil && potential > *p.MaxPotential {
		w.Reason = fmt.Sprintf("当前潜能 %d 不满足「%s」的潜能条件。", potential, p.Name)
		return w
	}
	levels := map[string]int{}
	for _, s := range a.Skills {
		levels[s.Kind] = s.Level
	}
	seq := &RotationSequence{MoveShares: map[string]float64{}}
	var actions []string
	for _, action := range p.Actions {
		level := levels[action.Skill]
		if level < 1 || level > len(action.Multipliers) {
			w.Reason = fmt.Sprintf("%s 缺少%s的有效技能等级或对应倍率（当前等级 %d）", p.Name, action.Name, level)
			return w
		}
		coefficient := action.Multipliers[level-1]
		var scaleStat string
		if t := action.TechniqueRule; t != nil {
			row := action.RateRow.AtPotential(potential)
			value := t.DamageAt(&row, level, a.Rank)
			if potential < t.MinPotential || value == nil {
				w.Reason = fmt.Sprintf("%s 的%s未满足解锁条件（影画 %d、潜能 %d）", p.Name, action.Name, a.Rank, potential)
				return w
			}
			coefficient = *value
			scaleStat = row.ScaleStat
		}
		use := ActionUse{Technique: action.Technique, Stage: action.Stage, Count: action.Count, Element: action.Element}
		if use.Technique == "" {
			use.Technique = action.Name
			use.Element = a.Element
		}
		seq.add(use, action.Move, level, coefficient, scaleStat)
		actions = append(actions, fmt.Sprintf("%s Lv.%d ×%d（每次 %g%%）", action.Name, level, action.Count, coefficient))
	}
	seq.normalize()
	w.Shares, w.Sequence = seq.MoveShares, seq
	w.WindowSteps = p.WindowSteps
	w.Reason = p.Reason + " " + strings.Join(actions, "、") + "。倍率来源：" + p.Source
	return w
}

// Presets describe the current agent's training. Team and scenario eligibility
// can only be decided after resolving the requested party for an analysis.
func (c *Catalog) weightProfiles(ctx context.Context, q queryer, roster []Agent) ([]Weights, error) {
	profiles, err := listRecords[Weights](ctx, q, "weights")
	if err != nil {
		return nil, err
	}
	sort.SliceStable(profiles, func(i, j int) bool {
		return profiles[i].Source == "user" && profiles[j].Source != "user"
	})
	for _, a := range roster {
		model, err := c.Agents.GetInfo(a.Name)
		if err == nil {
			for _, preset := range model.Rotation.Presets() {
				w := referenceWeights(a, preset)
				w.Contextual = preset != &model.Rotation.RotationPreset
				profiles = append(profiles, w)
			}
		}
	}
	return profiles, nil
}

func (w Weights) unavailable(in AnalysisInput, attackAlly bool) string {
	if len(w.Shares) == 0 {
		return w.Reason
	}
	if w.AttackAlly && !attackAlly {
		return w.Reference + " 需要另一位强攻代理人"
	}
	for _, name := range w.Teammates {
		if !slices.ContainsFunc(in.Team, func(t Support) bool { return t.Name == name }) {
			return w.Reference + " 需要队友 " + name
		}
	}
	if w.Stun != nil && *w.Stun != in.Stun {
		return w.Reference + " 与当前敌人失衡状态不符"
	}
	if in.RotationEnergy != nil && w.EnergyCost > *in.RotationEnergy {
		return fmt.Sprintf("%s 需要 %d 点能量，本段可用 %d 点", w.Reference, w.EnergyCost, *in.RotationEnergy)
	}
	return ""
}

func selectReference(profiles []Weights, in AnalysisInput, attackAlly bool) (Weights, error) {
	scenario := scenarioName(in.Scenario)
	fallback := Weights{Agent: in.Agent, Scenario: scenario, Source: "default", Shares: map[string]float64{"other": 1}, Reason: "尚未估算，仅计通用收益"}
	if in.ReferenceRotation == "none" {
		return fallback, nil
	}
	requested := in.ReferenceRotation
	if requested == "" && slices.ContainsFunc(profiles, func(w Weights) bool {
		return w.Agent == in.Agent && w.Source == "preset" && w.Reference == scenario
	}) {
		requested = scenario
	}
	for _, w := range profiles {
		if w.Agent != in.Agent || w.Source != "preset" {
			continue
		}
		named := requested == w.Reference
		if !named && (requested != "" || w.OptIn || scenario != "默认" && !w.Contextual) {
			continue
		}
		if reason := w.unavailable(in, attackAlly); reason != "" {
			fallback.Reason = reason
			if named {
				return fallback, nil
			}
			continue
		}
		w.Scenario = scenario
		return w, nil
	}
	if in.ReferenceRotation != "" {
		return Weights{}, fmt.Errorf("%s 没有名为 %q 的参考循环", in.Agent, in.ReferenceRotation)
	}
	return fallback, nil
}

func resolveWeights(profiles []Weights, in AnalysisInput, attackAlly bool) (Weights, error) {
	if in.RotationEnergy != nil && *in.RotationEnergy < 0 {
		return Weights{}, fmt.Errorf("本段可用能量须为非负整数")
	}
	scene := scenarioName(in.Scenario)
	if in.MoveShares != nil {
		const reason = "本次计算指定的招式占比"
		if err := validateRotation(in.Agent, in.MoveShares, reason); err != nil {
			return Weights{}, err
		}
		return Weights{Agent: in.Agent, Scenario: scene, Source: "input", Shares: in.MoveShares, Reason: reason}, nil
	}
	selected, err := selectReference(profiles, in, attackAlly)
	if err != nil {
		return Weights{}, err
	}
	// Within each source prefer the setting for this hand; a user's general
	// setting still takes precedence over an agent estimate.
	for _, source := range []string{"user", "agent"} {
		var general *Weights
		for j := range profiles {
			w := &profiles[j]
			if w.Agent != in.Agent || w.Scenario != scene || w.Source != source {
				continue
			}
			if w.ForReference == "" {
				general = w
			} else if w.ForReference == selected.Reference {
				return *w, nil
			}
		}
		if general != nil {
			w := *general
			w.MatchedReference = selected.Reference
			return w, nil
		}
	}
	return selected, nil
}

func weightKey(agent, scenario, source, reference string) string {
	parts := []string{agent, scenario, source}
	if reference != "" {
		parts = append(parts, reference)
	}
	b, _ := json.Marshal(parts)
	return string(b)
}

func (s *Service) SaveWeights(ctx context.Context, w Weights) (Weights, error) {
	w.WindowSteps = nil
	w.Reference, w.AttackAlly, w.OptIn, w.Contextual, w.Sequence = "", false, false, false, nil
	w.MatchedReference = ""
	w.RotationConditions = models.RotationConditions{}
	w.ForReference = strings.TrimSpace(w.ForReference)
	w.Scenario = scenarioName(w.Scenario)
	if w.ForReference != "" {
		info, err := s.Catalog.Agents.GetInfo(w.Agent)
		if err != nil || !slices.ContainsFunc(info.Rotation.Presets(), func(p *models.RotationPreset) bool { return p.Name == w.ForReference }) {
			return w, fmt.Errorf("%s 没有名为 %q 的参考手法", w.Agent, w.ForReference)
		}
	}
	if (w.Source != "user" && w.Source != "agent") || len(w.Scenario) > 140 {
		return w, fmt.Errorf("占比来源须为 user 或 agent，场景名最多 140 字节")
	}
	if err := validateRotation(w.Agent, w.Shares, w.Reason); err != nil {
		return w, err
	}
	w.Updated = now()
	err := s.Store.transaction(ctx, func(tx *sql.Tx) error {
		if err := agentExists(ctx, tx, w.Agent); err != nil {
			return err
		}
		return putRecord(ctx, tx, "weights", weightKey(w.Agent, w.Scenario, w.Source, w.ForReference), w)
	})
	return w, err
}

func (s *Store) ResetWeights(ctx context.Context, agent, scenario, source, reference string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM lab_record WHERE kind='weights' AND key=?", weightKey(agent, scenarioName(scenario), source, reference))
	return err
}
