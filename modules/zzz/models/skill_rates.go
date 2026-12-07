package models

// Percent multipliers are indexed by effective skill level. A nil entry means
// the public table omitted that level or contains conflicting values for it.
type SkillRateRow struct {
	ScaleStat      string          `json:"scaleStat,omitempty" yaml:"scale_stat,omitempty"`
	RankMultiplier map[int]float64 `json:"rankMultiplier,omitempty" yaml:"rank_multiplier,omitempty"`
	AwakenedDamage []*float64      `json:"awakenedDamage,omitempty"`
	AwakenedDaze   []*float64      `json:"awakenedDaze,omitempty"`
	Name           string          `json:"name"`
	Damage         []*float64      `json:"damage,omitempty"`
	Daze           []*float64      `json:"daze,omitempty"`
	Abloom         []*float64      `json:"abloom,omitempty"`
	Flare          []*float64      `json:"flare,omitempty"`
	Polarity       []*float64      `json:"polarity,omitempty"`
	Summon         []*float64      `json:"summon,omitempty"`
}

type SkillTechnique struct {
	MinPotential     int             `json:"minPotential,omitempty" yaml:"min_potential,omitempty"`
	MinRank          int             `json:"minRank,omitempty" yaml:"min_rank,omitempty"`
	RankDamage       map[int]float64 `json:"rankDamage,omitempty" yaml:"rank_damage,omitempty"`
	Condition        string          `json:"condition,omitempty" yaml:"condition,omitempty"`
	AdditionalSource string          `json:"additionalSource,omitempty"`
	Name             string          `json:"name"`
	Skill            string          `json:"skill"`
	Move             string          `json:"move"`
	Element          string          `json:"element,omitempty"`
	Rows             []SkillRateRow  `json:"rows"`
}

func (r SkillRateRow) AtPotential(level int) SkillRateRow {
	if level > 0 {
		if len(r.AwakenedDamage) > 0 {
			r.Damage = r.AwakenedDamage
		}
		if len(r.AwakenedDaze) > 0 {
			r.Daze = r.AwakenedDaze
		}
	}
	return r
}

func (t *SkillTechnique) DamageAt(row *SkillRateRow, level, rank int) *float64 {
	base := SkillRateAt(row.Damage, level)
	if base == nil || rank < t.MinRank {
		return nil
	}
	if len(t.RankDamage) == 0 && len(row.RankMultiplier) == 0 {
		return base
	}
	total := *base
	for i := 1; i <= rank; i++ {
		total += t.RankDamage[i]
	}
	for i := rank; i >= 1; i-- {
		if factor, ok := row.RankMultiplier[i]; ok {
			total *= factor
			break
		}
	}
	return &total
}

func (a AgentInfo) TechniqueRow(name, stage string) (*SkillTechnique, *SkillRateRow) {
	for i := range a.Techniques {
		t := &a.Techniques[i]
		if t.Name == name {
			for j := range t.Rows {
				if t.Rows[j].Name == stage {
					return t, &t.Rows[j]
				}
			}
			break
		}
	}
	return nil, nil
}

func SkillRateAt(values []*float64, level int) *float64 {
	if level < 1 || level > len(values) {
		return nil
	}
	return values[level-1]
}
