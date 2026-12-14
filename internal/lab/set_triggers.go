package lab

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"

	"zzz_helper/modules/zzz/models"
)

type EquipmentTriggerKey struct {
	Agent    string `json:"agent"`
	Scenario string `json:"scenario,omitempty"`
	Set      string `json:"set,omitempty"`
	Engine   string `json:"engine,omitempty"`
}

type EquipmentTriggerSetting struct {
	EquipmentTriggerKey
	models.TriggerEstimate
	Source string `json:"source,omitempty"`
}

type TriggerBasis struct {
	Source string `json:"source"`
	Reason string `json:"reason,omitempty"`
}

func (k EquipmentTriggerKey) recordKey(source string) string {
	b, _ := json.Marshal([4]string{k.Agent, scenarioName(k.Scenario), k.Set + k.Engine, source})
	return string(b)
}

func (k EquipmentTriggerKey) kind() string {
	if k.Engine != "" {
		return "engine_trigger"
	}
	return "set_trigger"
}

func (c *Catalog) validateTriggerEstimate(k EquipmentTriggerKey, estimate models.TriggerEstimate) error {
	if (k.Set == "") == (k.Engine == "") {
		return fmt.Errorf("请选择一种套装或一件音擎")
	}
	name := k.Set + k.Engine
	var limit float64
	discrete := false
	if k.Set != "" {
		setName, _, _ := strings.Cut(k.Set, "/")
		set, _ := c.Sets.GetInfo(setName)
		for key, t := range set.Triggers() {
			if key == k.Set {
				limit = t.Max
				break
			}
		}
		if limit == 0 {
			return fmt.Errorf("套装「%s」没有可配置的触发条件", name)
		}
	} else {
		engineName, condition, specific := strings.Cut(k.Engine, "/")
		discrete = !specific
		if entry := c.Engines.Find(engineName); specific && entry != nil {
			for _, c := range entry.Conditions {
				if c.Key == condition {
					limit, discrete = c.Max, c.Discrete
					break
				}
			}
		} else if entry != nil {
			for _, rank := range entry.Stars {
				if rank.Stacks != nil && (limit == 0 || float64(rank.Stacks.Limit) < limit) {
					limit = float64(rank.Stacks.Limit)
				}
			}
		}
		if limit == 0 {
			return fmt.Errorf("音擎「%s」没有可配置的层数", name)
		}
	}
	if (estimate.Value == nil) == (len(estimate.ByAction) == 0) {
		return fmt.Errorf("%s 须提供一个触发值或逐招状态", name)
	}
	values := estimate.ByAction
	if estimate.Value != nil {
		values = []float64{*estimate.Value}
	}
	for _, v := range values {
		if !(v >= 0 && v <= limit) || discrete && v != math.Trunc(v) {
			return fmt.Errorf("%s 的触发值须在 0 和 %g 之间，并符合层数要求", name, limit)
		}
	}
	if strings.TrimSpace(estimate.Reason) == "" {
		return fmt.Errorf("请填写「%s」在该循环中的触发依据", name)
	}
	return nil
}

// Return settings in precedence order for workspace and calculation clients.
func (c *Catalog) triggerSettings(ctx context.Context, q queryer) ([]EquipmentTriggerSetting, error) {
	settings, err := listRecords[EquipmentTriggerSetting](ctx, q, "set_trigger")
	if err != nil {
		return nil, err
	}
	engines, err := listRecords[EquipmentTriggerSetting](ctx, q, "engine_trigger")
	if err != nil {
		return nil, err
	}
	settings = append(settings, engines...)
	sort.SliceStable(settings, func(i, j int) bool {
		return settings[i].Source == "user" && settings[j].Source != "user"
	})
	for _, a := range c.Agents {
		for _, preset := range a.Rotation.Presets() {
			for _, set := range slices.Sorted(maps.Keys(preset.SetTriggers)) {
				estimate := preset.SetTriggers[set]
				settings = append(settings, EquipmentTriggerSetting{EquipmentTriggerKey{Agent: a.Name, Scenario: preset.Name, Set: set}, estimate, "preset"})
			}
			for _, engine := range slices.Sorted(maps.Keys(preset.EngineStacks)) {
				settings = append(settings, EquipmentTriggerSetting{EquipmentTriggerKey{Agent: a.Name, Scenario: preset.Name, Engine: engine}, preset.EngineStacks[engine], "preset"})
			}
		}
	}
	return settings, nil
}

func (s *Service) SaveEquipmentTrigger(ctx context.Context, setting EquipmentTriggerSetting) (EquipmentTriggerSetting, error) {
	setting.Scenario = scenarioName(setting.Scenario)
	setting.Reason = strings.TrimSpace(setting.Reason)
	if len(setting.ByAction) > 0 {
		return setting, fmt.Errorf("逐招状态需要绑定发布的参考手法，个人场景请填写有效平均值")
	}
	if (setting.Source != "user" && setting.Source != "agent") || len(setting.Scenario) > 140 {
		return setting, fmt.Errorf("触发估算来源须为 user 或 agent，场景名最多 140 字节")
	}
	if err := s.Catalog.validateTriggerEstimate(setting.EquipmentTriggerKey, setting.TriggerEstimate); err != nil {
		return setting, err
	}
	err := s.Store.transaction(ctx, func(tx *sql.Tx) error {
		if err := agentExists(ctx, tx, setting.Agent); err != nil {
			return err
		}
		return putRecord(ctx, tx, setting.kind(), setting.recordKey(setting.Source), setting)
	})
	return setting, err
}

func (s *Service) ResetEquipmentTrigger(ctx context.Context, key EquipmentTriggerKey, source string) error {
	if (key.Set == "") == (key.Engine == "") {
		return fmt.Errorf("请选择一种套装或一件音擎")
	}
	_, err := s.Store.db.ExecContext(ctx, "DELETE FROM lab_record WHERE kind=? AND key=?", key.kind(), key.recordKey(source))
	return err
}

// An agent's catalog estimates describe their reference rotation. A custom
// rotation needs its own assumptions, even when it belongs to the same agent.
func resolveTrigger(key string, t *models.FourPieceTrigger, specialty, element string, w Weights, settings []EquipmentTriggerSetting, overrides map[string]float64) (float64, TriggerBasis) {
	if required := t.Specialty; required != "" && required != specialty {
		return 0, TriggerBasis{"ineligible", "佩戴者特性不满足触发条件"}
	}
	if t.Element != "" && t.Element != element {
		return 0, TriggerBasis{"ineligible", "佩戴者属性不满足触发条件"}
	}
	value, overridden := overrides[key]
	return resolveEquipmentTrigger(EquipmentTriggerKey{Set: key}, w, settings, t.Default, value, overridden)
}

func resolveEquipmentTrigger(k EquipmentTriggerKey, w Weights, settings []EquipmentTriggerSetting, fallback *models.TriggerEstimate, value float64, overridden bool) (float64, TriggerBasis) {
	if overridden {
		return value, TriggerBasis{Source: "input"}
	}
	for _, setting := range settings {
		if setting.Agent != w.Agent || setting.Set != k.Set || setting.Engine != k.Engine {
			continue
		}
		if setting.Source == "preset" && w.Source == "preset" && setting.Scenario == w.Reference || setting.Source != "preset" && setting.Scenario == w.Scenario {
			basis := TriggerBasis{setting.Source, setting.Reason}
			if setting.Value != nil {
				return *setting.Value, basis
			}
			if w.triggerStep > 0 && w.triggerStep <= len(setting.ByAction) {
				return setting.ByAction[w.triggerStep-1], basis
			}
			if w.Sequence != nil && len(w.Sequence.Steps) == len(setting.ByAction) {
				var mean float64
				for i, step := range w.Sequence.Steps {
					mean += step.Share * setting.ByAction[i]
				}
				return mean, basis
			}
		}
	}
	if fallback != nil && fallback.Value != nil {
		return *fallback.Value, TriggerBasis{"generic", fallback.Reason}
	}
	return 0, TriggerBasis{"unknown", "缺少角色关联估算和装备通用估算，条件部分暂按零计算"}
}
