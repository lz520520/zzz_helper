package lab

import (
	"context"
	"slices"
	"strings"

	"zzz_helper/modules/zzz/calc"
	"zzz_helper/modules/zzz/models"
)

type DiscFreeBasis struct {
	Source   string                `json:"source"`
	Panel    models.AgentAttribute `json:"panel"`
	Removed  int                   `json:"removed"`
	Warnings []string              `json:"warnings,omitempty"`
}

func (c *Catalog) discFree(a Agent, param models.DamageParam) DiscFreeBasis {
	_, panel := calc.OutGamePanel(param)
	b := DiscFreeBasis{Source: "catalog", Panel: panel}
	switch {
	case a.Base != nil:
		b.Source = "manual"
	case a.Recorded != nil:
		b.Source = "record"
		counts := map[string]int{}
		b.Removed = len(a.Recorded.Discs)
		for _, d := range a.Recorded.Discs {
			counts[d.Set]++
			if len(d.Unknown) > 0 {
				b.Warnings = append(b.Warnings, d.Set+"含未识别词条，扣盘结果为估算")
			}
		}
		for name, count := range counts {
			if count >= 2 {
				rule, err := c.Sets.GetInfo(name)
				isTwoPiece := func(b models.ScopedBonus) bool { return b.Pieces == 2 }
				if err != nil || rule.Piece2 == (models.CommonAttribute{}) && !slices.ContainsFunc(rule.Scoped, isTwoPiece) && !slices.ContainsFunc(rule.Daze, isTwoPiece) {
					b.Warnings = append(b.Warnings, "「"+name+"」的二件效果未建模，可能残留在无盘面板中")
				}
			}
			four := c.SetDescriptions[name].Four
			if count >= 4 && c.unconfiguredFour(name) && (strings.HasPrefix(four, "装备者的") || strings.HasPrefix(four, "装备者为") || strings.Contains(four, "初始防御力")) {
				b.Warnings = append(b.Warnings, "「"+name+"」的四件常驻条件尚未建模，无盘推算可能有偏差")
			}
		}
		slices.Sort(b.Warnings)
		b.Warnings = slices.Compact(b.Warnings)
	case param.AgentInfo.Specialty == models.SpecialtyArmorer && param.AgentInfo.Attribute.Defense <= 0,
		param.AgentInfo.Specialty != models.SpecialtyArmorer && param.AgentInfo.Attribute.Attack <= 0:
		b.Source = "missing"
	}
	return b
}

func (s *Service) DiscFree(ctx context.Context, name string) (DiscFreeBasis, error) {
	a, err := s.Store.Agent(ctx, name)
	if err != nil {
		return DiscFreeBasis{}, err
	}
	c, err := s.catalogFor(ctx, s.Store.db)
	if err != nil {
		return DiscFreeBasis{}, err
	}
	p, _ := c.loadout(a)
	return c.discFree(a, p), nil
}
