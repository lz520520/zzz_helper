package lab

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"zzz_helper/modules/zzz/models"
)

// ModelEntry describes loaded calculation rules independently of inventory and personal overrides.
type ModelEntry struct {
	Kind         string         `json:"kind"`
	Name         string         `json:"name"`
	Aliases      []string       `json:"aliases,omitempty"`
	Status       string         `json:"status"`
	Covered      []string       `json:"covered,omitempty"`
	Gaps         []string       `json:"gaps,omitempty"`
	Reference    string         `json:"reference,omitempty"`
	References   []string       `json:"references,omitempty"`
	SetLinks     []string       `json:"setLinks,omitempty"`
	EngineLinks  []string       `json:"engineLinks,omitempty"`
	SupportLinks []string       `json:"supportLinks,omitempty"`
	RankNotes    map[int]string `json:"rankNotes,omitempty"`
	Source       string         `json:"source,omitempty"`
}

func (e *ModelEntry) check(present bool, label string) {
	if present {
		e.Covered = append(e.Covered, label)
	} else {
		e.Gaps = append(e.Gaps, label)
	}
}

func (c *Catalog) ModelEntries() []ModelEntry {
	rows := make([]ModelEntry, 0, len(c.Agents)+len(c.Sets)+len(c.Engines))
	for _, a := range c.Agents {
		e := ModelEntry{Kind: "agent", Name: a.Name, Aliases: a.Aliases, Source: a.Source}
		e.RankNotes = a.RankNotes
		e.SupportLinks = slices.AppendSeq(e.SupportLinks, maps.Keys(a.SupportSetTriggers))
		e.SupportLinks = slices.AppendSeq(e.SupportLinks, maps.Keys(a.SupportEngineTriggers))
		slices.Sort(e.SupportLinks)
		e.check(a.Growth != nil && len(a.Growth.Promotion) == 6 && len(a.Growth.Core) == 7, "等级、突破与核心技成长")
		e.check(len(a.Techniques) > 0, "招式倍率")
		e.check(len(a.CombatEffects) > 0 || a.CoreWindow != nil || a.CorePassive != (models.CommonAttribute{}) ||
			len(a.MoveEffects) > 0 || len(a.AttackAllyCore) > 0, "战斗被动")
		e.check(a.Rotation != nil && len(a.Rotation.Actions) > 0, "参考循环")
		if a.Rotation != nil {
			e.Reference = a.Rotation.Name
			for _, p := range a.Rotation.Presets() {
				if len(a.Rotation.Variants) > 0 {
					e.References = append(e.References, p.Name)
				}
				e.SetLinks = slices.AppendSeq(e.SetLinks, maps.Keys(p.SetTriggers))
				e.EngineLinks = slices.AppendSeq(e.EngineLinks, maps.Keys(p.EngineStacks))
			}
			slices.Sort(e.SetLinks)
			slices.Sort(e.EngineLinks)
			e.SetLinks, e.EngineLinks = slices.Compact(e.SetLinks), slices.Compact(e.EngineLinks)
		}
		for _, rank := range a.UnrevealedRanks {
			e.Gaps = append(e.Gaps, fmt.Sprintf("影画 %d · %s", rank, a.RankNotes[rank]))
		}
		rows = append(rows, e)
	}
	for _, set := range c.Sets {
		e := ModelEntry{Kind: "set", Name: set.Name, Source: set.Source}
		e.check(modeledTier(set, 2), "两件套效果")
		e.check(modeledTier(set, 4), "四件套效果")
		if set.FourTrigger != nil {
			e.Reference = set.FourTrigger.Label
		}
		rows = append(rows, e)
	}
	for _, w := range c.Engines {
		e := ModelEntry{Kind: "engine", Name: w.Name, Aliases: w.Aliases, Source: w.Source}
		e.check(w.Growth != nil, "等级与突破成长")
		passiveRanks := 0
		for rank := 1; rank <= 5; rank++ {
			passive, err := c.Engines.GetInfo(w.Name, rank)
			if err == nil && (len(w.Conditions) > 0 || passive.Stacks != nil || passive.PassiveOutGame != (models.AgentAttribute{}) ||
				passive.InGame != (models.AgentAttribute{}) || passive.Buff != (models.AgentAttribute{}) || passive.TriggeredBuff != (models.AgentAttribute{})) {
				passiveRanks++
			}
		}
		e.check(passiveRanks == 5, "精炼 1–5 阶被动")
		if passiveRanks > 0 && passiveRanks < 5 {
			e.Covered = append(e.Covered, fmt.Sprintf("已有 %d 档精炼被动", passiveRanks))
		}
		if w.Specialty != "" && passiveRanks > 0 {
			e.Covered = append(e.Covered, "佩戴特性")
		} else if w.Specialty == "" {
			e.Gaps = append(e.Gaps, "佩戴特性")
		}
		rows = append(rows, e)
	}
	for i := range rows {
		e := &rows[i]
		if e.Source == "" {
			e.Gaps = append(e.Gaps, "规则出处")
		}
		switch {
		case len(e.Covered) == 0:
			e.Status = "unmodeled"
		case len(e.Gaps) > 0:
			e.Status = "partial"
		default:
			e.Status = "modeled"
		}
	}
	slices.SortFunc(rows, func(a, b ModelEntry) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name))
	})
	return rows
}
