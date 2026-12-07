package lab

import (
	"fmt"
	"slices"

	"zzz_helper/modules/zzz/models"
)

type SetComparisonOptions struct {
	Pieces       int     `json:"pieces,omitempty" jsonschema:"tier to compare, 2 or 4; omitted chooses the group with alternatives"`
	FixedSet     *string `json:"fixedSet,omitempty" jsonschema:"opposite tier to keep active; omit to follow selection or equipment, empty string to compare this tier alone"`
	ReferenceSet string  `json:"referenceSet,omitempty" jsonschema:"candidate used as the denominator; defaults to the worn set when available"`
}

type SetEffectComparison struct {
	Pieces       int                `json:"pieces"`
	FixedSet     string             `json:"fixedSet"`
	FixedChoices []string           `json:"fixedChoices"`
	ReferenceSet string             `json:"referenceSet"`
	Rows         []SetComparisonRow `json:"rows"`
}

type SetComparisonRow struct {
	Name         string                 `json:"name"`
	Equipped     bool                   `json:"equipped,omitempty" jsonschema:"currently worn at the compared tier"`
	Score        *float64               `json:"score,omitempty" jsonschema:"expected damage with both set effects on the same physical stat rolls"`
	RelativeGain *float64               `json:"relativeGain,omitempty" jsonschema:"percent change of this combination relative to the reference combination"`
	Panel        *models.AgentAttribute `json:"panel,omitempty"`
	Combat       *models.AgentAttribute `json:"combat,omitempty"`
	Note         string                 `json:"note,omitempty"`
}

func selectSetComparison(in AnalysisInput, options SetComparisonOptions, general []string, worn map[string]int) (SetEffectComparison, error) {
	two, four := roleSets(in.TwoPieceSets, in.TwoPiece), roleSets(in.FourPieceSets, in.FourPiece)
	wearing := map[int][]string{}
	for name, n := range worn {
		if n >= 2 {
			tier := min(n/2*2, 4)
			wearing[tier] = append(wearing[tier], name)
		}
	}
	pieces := options.Pieces
	if pieces == 0 {
		pieces = 2
		if len(four) > 0 && (len(two) == 0 || len(four) > 1 && len(two) == 1) ||
			len(two)+len(four)+len(general) == 0 && len(wearing[2]) == 0 && len(wearing[4]) > 0 {
			pieces = 4
		}
	}
	if pieces != 2 && pieces != 4 {
		return SetEffectComparison{}, fmt.Errorf("请选择比较两件套或四件套")
	}
	names, fixedChoices := two, four
	if pieces == 4 {
		names, fixedChoices = fixedChoices, names
	}
	if len(names) == 0 {
		names = general
	}
	// A worn alternative can serve as the reference even when it was left
	// out of the search filter. This only adds a row to the preview.
	names = roleSets(append(slices.Clone(names), wearing[pieces]...), "")
	if len(fixedChoices) == 0 {
		fixedChoices = roleSets(wearing[6-pieces], "")
	}
	c := SetEffectComparison{Pieces: pieces, FixedChoices: append([]string{}, fixedChoices...), Rows: []SetComparisonRow{}}
	if options.FixedSet != nil && (*options.FixedSet == "" || slices.Contains(fixedChoices, *options.FixedSet)) {
		c.FixedSet = *options.FixedSet
	} else {
		if len(fixedChoices) > 0 {
			c.FixedSet = fixedChoices[0]
		}
		for _, name := range fixedChoices {
			if len(names) == 1 && names[0] == name {
				continue
			}
			if len(names) == 1 && c.FixedSet == names[0] {
				c.FixedSet = name
			}
			if slices.Contains(wearing[6-pieces], name) {
				c.FixedSet = name
				break
			}
		}
	}
	for _, name := range names {
		row := SetComparisonRow{Name: name, Equipped: slices.Contains(wearing[pieces], name)}
		if name == c.FixedSet {
			row.Note = "与固定套装同名，六件同套只激活一组四件效果"
		} else if c.ReferenceSet == "" || row.Equipped {
			c.ReferenceSet = name
		}
		c.Rows = append(c.Rows, row)
	}
	if options.ReferenceSet != "" && options.ReferenceSet != c.FixedSet && slices.Contains(names, options.ReferenceSet) {
		c.ReferenceSet = options.ReferenceSet
	}
	return c, nil
}

func (c *SetEffectComparison) evaluate(e *evaluator, rolls models.AgentAttribute, estimates []SetEstimate) error {
	byName := make(map[string]SetEstimate, len(estimates))
	for _, row := range estimates {
		byName[row.Name] = row
	}
	missing := func(name string, pieces int) string {
		row := byName[name]
		if pieces == 2 && row.TwoGain != nil || pieces == 4 && row.FourGain != nil {
			return ""
		}
		return name + " · " + row.Note
	}
	var fixedNote string
	if c.FixedSet != "" {
		fixedNote = missing(c.FixedSet, 6-c.Pieces)
	}
	var reference *float64
	for i := range c.Rows {
		row := &c.Rows[i]
		if row.Note != "" {
			continue
		}
		row.Note = fixedNote
		if row.Note == "" {
			row.Note = missing(row.Name, c.Pieces)
		}
		if row.Note != "" {
			continue
		}
		counts := map[string]int{row.Name: c.Pieces}
		if c.FixedSet != "" {
			counts[c.FixedSet] = 6 - c.Pieces
		}
		build, err := e.buildSets(counts, rolls, models.DriverDiskStat{}, nil)
		if err != nil {
			return err
		}
		row.Score, row.Panel, row.Combat = &build.Score, &build.Panel, &build.Combat
		if row.Name == c.ReferenceSet {
			reference = row.Score
		}
	}
	if reference != nil {
		for i := range c.Rows {
			row := &c.Rows[i]
			if row.Score != nil {
				g := gain(*reference, *row.Score)
				row.RelativeGain = &g
			}
		}
	}
	return nil
}
