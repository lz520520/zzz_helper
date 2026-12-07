package lab

import (
	"slices"
	"testing"

	"zzz_helper/modules/zzz/data"
	"zzz_helper/modules/zzz/models"
)

func TestModelCatalogReportsRuleGaps(t *testing.T) {
	c := &Catalog{
		Agents: data.SAgentInfo{{Name: "样例代理人", Aliases: []string{"简称"}, Source: "游戏说明",
			RankNotes: map[int]string{6: "效果尚未公开"}, UnrevealedRanks: []int{6},
			CombatEffects: []models.CombatEffect{{}},
		}},
		Sets: models.SDriversInfo{
			{Name: "仅登记名称"},
			{Name: "仅四件", Source: "游戏说明", Scoped: []models.ScopedBonus{{Pieces: 4, Moves: []string{"basic"}, Bonus: .2}}},
		},
		Engines: data.SEngineInfo{{Name: "单档音擎", Specialty: "attack", Source: "游戏说明",
			Stars: []models.WeaponEngine{{Level: 1, InGame: models.AgentAttribute{AttackBonus: .1}}},
		}},
	}
	rows := map[string]ModelEntry{}
	for _, row := range c.ModelEntries() {
		rows[row.Name] = row
	}
	if a := rows["样例代理人"]; a.Status != "partial" || !slices.Contains(a.Gaps, "影画 6 · 效果尚未公开") || !slices.Contains(a.Aliases, "简称") {
		t.Fatal(a)
	}
	if s := rows["仅登记名称"]; s.Status != "unmodeled" || len(s.Covered) != 0 {
		t.Fatal(s)
	}
	if s := rows["仅四件"]; s.Status != "partial" || !slices.Contains(s.Covered, "四件套效果") || !slices.Contains(s.Gaps, "两件套效果") {
		t.Fatal(s)
	}
	if w := rows["单档音擎"]; w.Status != "partial" || !slices.Contains(w.Gaps, "精炼 1–5 阶被动") {
		t.Fatal(w)
	}
}
