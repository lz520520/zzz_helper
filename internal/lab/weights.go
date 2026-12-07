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
	if p.MaxRank != nil && (*p.MaxRank < 0 || *p.MaxRank > 6) {
		return fmt.Errorf("参考循环影画范围无效")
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
	w := Weights{Agent: a.Name, Source: "preset", Reference: p.Name, AttackAlly: p.AttackAlly, OptIn: p.OptIn}
	if p.MaxRank != nil && a.Rank > *p.MaxRank {
		w.Reason = fmt.Sprintf("%s 已验证的动作序列适用于影画 0–%d，当前影画 %d。%s", p.Name, *p.MaxRank, a.Rank, p.Reason)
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
			potential := agentPotential(a)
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
		if err == nil && model.Rotation != nil {
			profiles = append(profiles, referenceWeights(a, model.Rotation))
		}
	}
	return profiles, nil
}

func resolveWeights(profiles []Weights, in AnalysisInput, attackAlly bool) (Weights, error) {
	scenario := scenarioName(in.Scenario)
	fallback := Weights{Agent: in.Agent, Scenario: scenario, Source: "default", Shares: map[string]float64{"other": 1}, Reason: "尚未估算，仅计通用收益"}
	if in.MoveShares != nil {
		const reason = "本次计算指定的招式占比"
		if err := validateRotation(in.Agent, in.MoveShares, reason); err != nil {
			return Weights{}, err
		}
		return Weights{Agent: in.Agent, Scenario: scenario, Source: "input", Shares: in.MoveShares, Reason: reason}, nil
	}
	for _, w := range profiles {
		if w.Agent != in.Agent {
			continue
		}
		if w.Source != "preset" {
			if w.Scenario == scenario {
				return w, nil
			}
			continue
		}
		if in.ReferenceRotation == "none" || (in.ReferenceRotation == "" && scenario != w.Reference && (scenario != "默认" || w.OptIn)) {
			fallback.Reason = "当前手法尚未设置招式占比，仅计通用收益"
			return fallback, nil
		}
		if in.ReferenceRotation != "" && in.ReferenceRotation != w.Reference {
			return Weights{}, fmt.Errorf("%s 没有名为 %q 的参考循环", in.Agent, in.ReferenceRotation)
		}
		if w.AttackAlly && !attackAlly {
			fallback.Reason = w.Reference + " 需要另一位强攻代理人，当前队伍尚无适用的招式占比"
			return fallback, nil
		}
		if len(w.Shares) == 0 {
			fallback.Reason = w.Reason
			return fallback, nil
		}
		w.Scenario = scenario
		return w, nil
	}
	if in.ReferenceRotation != "" && in.ReferenceRotation != "none" {
		return Weights{}, fmt.Errorf("%s 没有名为 %q 的参考循环", in.Agent, in.ReferenceRotation)
	}
	return fallback, nil
}

func weightKey(agent, scenario, source string) string {
	b, _ := json.Marshal([]string{agent, scenario, source})
	return string(b)
}

func (s *Store) SaveWeights(ctx context.Context, w Weights) (Weights, error) {
	w.Reference, w.AttackAlly, w.OptIn, w.Sequence = "", false, false, nil
	w.Scenario = scenarioName(w.Scenario)
	if (w.Source != "user" && w.Source != "agent") || len(w.Scenario) > 140 {
		return w, fmt.Errorf("占比来源须为 user 或 agent，场景名最多 140 字节")
	}
	if err := validateRotation(w.Agent, w.Shares, w.Reason); err != nil {
		return w, err
	}
	w.Updated = now()
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		if err := agentExists(ctx, tx, w.Agent); err != nil {
			return err
		}
		return putRecord(ctx, tx, "weights", weightKey(w.Agent, w.Scenario, w.Source), w)
	})
	return w, err
}

func (s *Store) ResetWeights(ctx context.Context, agent, scenario, source string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM lab_record WHERE kind='weights' AND key=?", weightKey(agent, scenarioName(scenario), source))
	return err
}
