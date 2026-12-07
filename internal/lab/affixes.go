package lab

import (
	"math"
	"slices"
	"strings"
)

// Each source can present the same physical disc in its own order.
type SubstatOrder struct {
	Game   []string `json:"game,omitempty" jsonschema:"observed in-game substat keys from top to bottom; omit if unknown"`
	Roster []string `json:"roster,omitempty" jsonschema:"observed MiYouShe substat keys in response order; omit if unknown"`
}

func completeSubOrder(order []string, stats Stats) bool {
	if len(order) == 0 || len(order) != len(stats) {
		return false
	}
	for i, key := range order {
		if _, ok := stats[key]; !ok || slices.Contains(order[:i], key) {
			return false
		}
	}
	return true
}

type copyMatch int

const (
	incompatibleCopy copyMatch = iota
	possibleCopy
	orderedCopy
)

// Call after grouping by numeric fingerprint. A missing or cross-source order
// leaves a candidate possible. Only comparable observations can exclude it.
func (d Disc) copyMatch(other Disc) copyMatch {
	if d.Rarity != "" && other.Rarity != "" && d.Rarity != other.Rarity {
		return incompatibleCopy
	}
	match := possibleCopy
	for _, pair := range [][2][]string{{d.SubOrder.Game, other.SubOrder.Game}, {d.SubOrder.Roster, other.SubOrder.Roster}} {
		if len(pair[0]) == 0 || len(pair[1]) == 0 {
			continue
		}
		if !slices.Equal(pair[0], pair[1]) {
			return incompatibleCopy
		}
		match = orderedCopy
	}
	return match
}

// Upgrades exclude the initial roll. Estimated counts come from an S-rank
// disc's displayed substat when the source did not provide a count.
type SubUpgrade struct {
	Count     int  `json:"count"`
	Estimated bool `json:"estimated,omitempty"`
}

type EffectivePlan struct {
	Properties   []string        `json:"properties"`
	Substats     map[string]bool `json:"substats"` // Missing keys have no known classification.
	ReportedHits *int            `json:"reportedHits,omitempty"`
	SpecialOnly  bool            `json:"specialOnly,omitempty"`
}

type AffixHits struct {
	Hits       int  `json:"hits"`
	Incomplete bool `json:"incomplete,omitempty"`
}

func inferSlotUpgrades(slots [6]*Disc) {
	for _, d := range slots {
		if d != nil {
			d.inferUpgrades()
		}
	}
}

// Keep observed orders and measured upgrades across sources and edits.
func (d *Disc) inheritAffixes(old Disc) {
	if d.Rarity != "" && old.Rarity != "" && d.Rarity != old.Rarity {
		return
	}
	if len(d.SubOrder.Game) == 0 && completeSubOrder(old.SubOrder.Game, d.Sub) {
		d.SubOrder.Game = old.SubOrder.Game
	}
	if len(d.SubOrder.Roster) == 0 && completeSubOrder(old.SubOrder.Roster, d.Sub) {
		d.SubOrder.Roster = old.SubOrder.Roster
	}
	for key, prior := range old.SubUpgrades {
		if old.Sub[key] != d.Sub[key] || prior.Estimated || prior.Count > d.Level/3 {
			continue
		}
		if existing, ok := d.SubUpgrades[key]; ok && !existing.Estimated {
			continue
		}
		d.setUpgrade(key, prior)
	}
}

func (d *Disc) setUpgrade(key string, v SubUpgrade) {
	if d.SubUpgrades == nil {
		d.SubUpgrades = make(map[string]SubUpgrade)
	}
	d.SubUpgrades[key] = v
}

func (d *Disc) inferUpgrades() {
	if d.Rarity != "S" {
		return
	}
	for _, stat := range StatDefs {
		value, present := d.Sub[stat.Key]
		if _, known := d.SubUpgrades[stat.Key]; known || !present || stat.Roll <= 0 {
			continue
		}
		ratio := value / stat.Roll
		rolls := math.Round(ratio)
		if rolls >= 1 && rolls <= float64(1+d.Level/3) && math.Abs(ratio-rolls) < .025 {
			d.setUpgrade(stat.Key, SubUpgrade{Count: int(rolls) - 1, Estimated: true})
		}
	}
}

func (p *EffectivePlan) countHits(slots [6]*Disc) *AffixHits {
	if p == nil || p.SpecialOnly {
		return nil
	}
	total := &AffixHits{}
	for _, d := range slots {
		if d == nil {
			continue
		}
		for key := range d.Sub {
			effective, classified := p.Substats[key]
			if !classified {
				total.Incomplete = true
			} else if effective {
				total.Hits++ // The initial affix also counts as one hit.
				if upgrade, ok := d.SubUpgrades[key]; ok {
					total.Hits += upgrade.Count
				} else {
					total.Incomplete = true
				}
			}
		}
		for _, text := range d.Unknown {
			if !strings.HasPrefix(text, "main ") {
				total.Incomplete = true
			}
		}
	}
	return total
}

func equippedSlots(discs []Disc) map[string][6]*Disc {
	worn := make(map[string][6]*Disc)
	for i := range discs {
		d := &discs[i]
		if d.Owner != "" {
			slots := worn[d.Owner]
			slots[d.Slot-1] = d
			worn[d.Owner] = slots
		}
	}
	return worn
}
