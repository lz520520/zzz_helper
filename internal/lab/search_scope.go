package lab

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"zzz_helper/modules/zzz/calc"
	"zzz_helper/modules/zzz/models"
)

func (in AnalysisInput) validateScope(search bool) error {
	if search {
		if _, err := in.setChoices(); err != nil {
			return err
		}
	}
	if in.MinLevel < 0 || in.MinLevel > 15 || !slices.Contains([]string{"", "S", "A", "B"}, in.Rarity) {
		return fmt.Errorf("请核对等级范围 0–15 和驱动盘稀有度")
	}
	seen := map[int]bool{}
	for _, slot := range in.Slots {
		if slot < 1 || slot > 6 || seen[slot] {
			return fmt.Errorf("可替换槽位须为互不重复的 1–6")
		}
		seen[slot] = true
	}
	return nil
}

type setPair struct{ four, two string }

func pairFromCounts(counts map[string]int) (pair setPair) {
	for name, n := range counts {
		switch n {
		case 4:
			pair.four = name
		case 2:
			pair.two = name
		}
	}
	return pair
}

type setLayout struct {
	four, two []string
	equipped  map[string]int // exact counts when keeping the worn composition
	limits    map[string]int // maximum attainable count per set for fully constrained layouts
	pairs     []setPair
}

func roleSets(names []string, single string) []string {
	unique := map[string]bool{}
	for _, name := range append(slices.Clone(names), single) {
		if name = strings.TrimSpace(name); name != "" {
			unique[name] = true
		}
	}
	return slices.Sorted(maps.Keys(unique))
}

func (in AnalysisInput) setChoices() (setLayout, error) {
	l := setLayout{four: roleSets(in.FourPieceSets, in.FourPiece), two: roleSets(in.TwoPieceSets, in.TwoPiece)}
	if len(l.four) == 1 && len(l.two) == 1 && l.four[0] == l.two[0] {
		return l, fmt.Errorf("四件套与两件套至少需要一种不同套装的组合")
	}
	return l, nil
}

func (in AnalysisInput) setLayout(discs []Disc) (setLayout, error) {
	l, err := in.setChoices()
	if err != nil {
		return l, err
	}
	if in.MatchEquippedSets {
		equipped := map[string]int{}
		count := 0
		for _, d := range discs {
			if d.Owner == in.Agent {
				equipped[strings.TrimSpace(d.Set)]++
				count++
			}
		}
		if count != 6 {
			return l, fmt.Errorf("保持当前套装件数需要先装备六张盘")
		}
		if !l.possible(equipped, 0) {
			return l, fmt.Errorf("当前装备与指定的套装候选冲突，请取消保持当前套装或调整候选")
		}
		l.equipped, l.limits = equipped, equipped
		if len(l.four) > 0 && len(l.two) > 0 {
			l.pairs = []setPair{pairFromCounts(equipped)}
		}
	} else if len(l.four) > 0 && len(l.two) > 0 {
		l.limits = map[string]int{}
		for _, four := range l.four {
			for _, two := range l.two {
				if four != two {
					l.pairs = append(l.pairs, setPair{four, two})
					l.limits[four] = 4
					l.limits[two] = max(2, l.limits[two])
				}
			}
		}
	}
	return l, nil
}

// Can the remaining slots still complete at least one permitted layout?
// Choosing the two closest two-piece sets lets every four-piece option use
// its best distinct partner without enumerating the Cartesian product here.
func (l setLayout) possible(counts map[string]int, remaining int) bool {
	if l.equipped != nil {
		missing := 0
		for name, n := range l.equipped {
			missing += max(0, n-counts[name])
		}
		return missing <= remaining
	}
	best, second, bestName := 0, 0, ""
	if len(l.two) > 0 {
		best, second = 7, 7
		for _, name := range l.two {
			gap := max(0, 2-counts[name])
			if gap < best {
				best, second, bestName = gap, best, name
			} else if gap < second {
				second = gap
			}
		}
	}
	if len(l.four) == 0 {
		return best <= remaining
	}
	for _, name := range l.four {
		twoNeeded := best
		if name == bestName {
			twoNeeded = second
		}
		if max(0, 4-counts[name])+twoNeeded <= remaining {
			return true
		}
	}
	return false
}

func (l setLayout) canPrune(e *evaluator) bool {
	if l.equipped != nil {
		return e.canPruneSharp(l.equipped)
	}
	for _, pair := range l.pairs {
		if !e.canPruneSharp(map[string]int{pair.four: 4, pair.two: 2}) {
			return false
		}
	}
	return len(l.pairs) > 0
}

type PoolDisc struct {
	Disc
	Decision string `json:"decision"`
}

type PoolSetCounts struct {
	Candidates int `json:"candidates"`
	Fixed      int `json:"fixed"`
	Occupied   int `json:"occupied"`
	Unverified int `json:"unverified"`
}

// Filtered counts partition the source by the first reason for exclusion.
// Fixed discs complete locked slots independently of the candidate source.
type SearchPool struct {
	SourceCount int                      `json:"sourceCount"`
	Filtered    map[string]int           `json:"filtered"`
	BySet       map[string]PoolSetCounts `json:"bySet"`
	Discs       []PoolDisc               `json:"discs"`
}

// Summarize the solver's immutable decisions so web, MCP and historical
// reports all count the same physical discs, including pruned candidates.
func (p *SearchPool) summarizeSets(in AnalysisInput, worn map[string]int) {
	p.BySet = map[string]PoolSetCounts{}
	for _, names := range [][]string{in.Sets, roleSets(in.FourPieceSets, in.FourPiece), roleSets(in.TwoPieceSets, in.TwoPiece)} {
		for _, name := range names {
			p.BySet[name] = PoolSetCounts{}
		}
	}
	if in.MatchEquippedSets {
		for name := range worn {
			p.BySet[name] = PoolSetCounts{}
		}
	}
	for _, d := range p.Discs {
		n := p.BySet[d.Set]
		switch d.Decision {
		case "candidate", "pruned":
			n.Candidates++
		case "fixed":
			n.Fixed++
		case "occupied", "team":
			n.Occupied++
		case "unverified":
			n.Unverified++
		}
		p.BySet[d.Set] = n
	}
}

type poolFilter struct {
	reserved map[string]string
	in       AnalysisInput
	ids      map[string]bool
	exact    map[string]int
	snapshot SearchPool
}

func newPoolFilter(in AnalysisInput, inventorySize int, exact map[string]int) *poolFilter {
	f := &poolFilter{in: in, exact: exact, ids: map[string]bool{}, snapshot: SearchPool{SourceCount: inventorySize, Filtered: map[string]int{}}}
	for _, id := range in.IDs {
		f.ids[id] = true
	}
	if len(f.ids) > 0 {
		f.snapshot.SourceCount = len(f.ids)
		f.snapshot.Filtered["missing"] = len(f.ids)
	}
	return f
}

func (f *poolFilter) decision(d Disc) string {
	in := f.in
	switch {
	case len(in.Sets) > 0 && !slices.Contains(in.Sets, d.Set) || len(f.exact) > 0 && f.exact[d.Set] == 0:
		return "set"
	case d.Level < in.MinLevel:
		return "level"
	case in.Rarity != "" && d.Rarity != in.Rarity && !(in.Rarity == "S" && d.Rarity == "" && d.Level > 12):
		return "rarity"
	case len(d.Unknown) > 0:
		return "unknown"
	case f.reserved[d.ID] != "":
		return "team"
	case !in.IncludeOccupied && d.Unverified:
		return "unverified"
	case !in.IncludeOccupied && d.Owner != "" && d.Owner != in.Agent:
		return "occupied"
	default:
		return "candidate"
	}
}

// The same decision admits a disc to the solver and describes it in the report.
func (f *poolFilter) admit(d Disc) bool {
	d.Set = strings.TrimSpace(d.Set)
	inSource := len(f.ids) == 0 || f.ids[d.ID]
	if f.ids[d.ID] {
		f.snapshot.Filtered["missing"]--
	}
	var decision string
	if len(f.in.Slots) > 0 && !slices.Contains(f.in.Slots, d.Slot) {
		if inSource {
			f.snapshot.Filtered["slot"]++
		}
		if d.Owner != f.in.Agent || len(d.Unknown) > 0 || d.Unverified && !f.in.IncludeOccupied {
			return false
		}
		decision = "fixed"
	} else {
		if !inSource {
			return false
		}
		decision = f.decision(d)
		if decision != "candidate" {
			f.snapshot.Filtered[decision]++
		}
	}
	switch decision {
	case "candidate", "fixed", "occupied", "team", "unverified", "unknown":
		// The physical ID and displayed rolls distinguish identical-looking
		// discs. Artwork is shared per set and isn't part of a filter decision.
		d.Image, d.Icon, d.LastOwner = "", "", ""
		f.snapshot.Discs = append(f.snapshot.Discs, PoolDisc{Disc: d, Decision: decision})
	}
	return decision == "candidate" || decision == "fixed"
}

func (p *SearchPool) markRepresentatives(pools [6][]preparedDisc) {
	kept := map[string]bool{}
	for _, pool := range pools {
		for _, d := range pool {
			kept[d.id] = true
		}
	}
	for i, d := range p.Discs {
		if d.Decision == "candidate" && !kept[d.ID] {
			p.Discs[i].Decision = "pruned"
		}
	}
}

// With fixed set counts, equipment-independent multipliers are constant. Verify
// their signs on that set configuration before using monotonicity for sharp damage.
func (e *evaluator) canPruneSharp(counts map[string]int) bool {
	if e.param.AgentInfo.Specialty != models.SpecialtyArmorer {
		return false
	}
	var slots [6]preparedDisc
	i := 0
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		for range counts[name] {
			slots[i] = preparedDisc{id: name, stat: models.DriverDiskStat{Name: name, Position: i + 1}}
			i++
		}
	}
	b, err := e.run(slots, models.DriverDiskStat{})
	return err == nil && b.Combat.Defense > 0 && b.Combat.DefenseBonus >= -1 && b.Combat.SharpCritDamage >= 0 &&
		b.Combat.DamageResistance < 1 && b.Combat.CommonDamageBonus+elementBonus(b.Combat, e.param.Attribute) > -1 &&
		(e.param.Attribute != models.AttrFire || b.Combat.FireSharpBonus > -1) && (!e.param.Stun || b.Combat.StunDamageMultiplier > -1.5)
}

func elementBonus(a models.AgentAttribute, element string) float64 {
	switch element {
	case models.AttrFire:
		return a.FireDamageBonus
	case models.AttrIce:
		return a.IceDamageBonus
	case models.AttrPhysical:
		return a.PhysicalDamageBonus
	case models.AttrElectric:
		return a.ElectricDamageBonus
	case models.AttrEther:
		return a.EtherDamageBonus
	case models.AttrWind:
		return a.WindDamageBonus
	case models.AttrLumiflux:
		return a.LumifluxDamageBonus
	}
	return 0
}

// Only compare discs in the same slot and set. An equipped representative stays
// available even when another piece could tie it at the crit or penetration cap.
func (e *evaluator) representatives(pool []preparedDisc, equipped string, sharp bool) []preparedDisc {
	type vector [6]float64
	vectors := make([]vector, len(pool))
	if sharp {
		white, _ := calc.OutGamePanel(e.param)
		for i, d := range pool {
			var a models.AgentAttribute
			a.AddDisk(d.stat)
			vectors[i] = vector{a.Defense + white.Defense*a.DefenseBonus, a.CriticalRate + e.param.AgentInfo.Features.CritDamageToRate*a.CriticalDamage,
				elementBonus(a, e.param.Attribute) + a.CommonDamageBonus, a.Penetration, a.PenetrationRadio, a.AnomalyMastery + white.AnomalyMastery*a.AnomalyMasteryBonus}
		}
	}
	out := make([]preparedDisc, 0, len(pool))
	for i, p := range pool {
		dominated := false
		if p.id != equipped {
			for j, q := range pool {
				if i == j || p.stat.Name != q.stat.Name {
					continue
				}
				if !sharp {
					if j < i && q.stat == p.stat {
						dominated = true
						break
					}
					continue
				}
				a, b := vectors[j], vectors[i]
				if a[5] != b[5] || a == b && j > i {
					continue
				} // preserve conditional mastery thresholds
				if a[0] >= b[0] && a[1] >= b[1] && a[2] >= b[2] && a[3] >= b[3] && a[4] >= b[4] {
					dominated = true
					break
				}
			}
		}
		if !dominated {
			out = append(out, p)
		}
	}
	return out
}
