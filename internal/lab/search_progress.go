package lab

import (
	"math/bits"
	"slices"
)

type SearchProgress struct {
	Stage     string `json:"stage"`
	Evaluated int64  `json:"evaluated"`
	Total     int64  `json:"total,omitempty"`
}

// Count the leaves the solver will score after representative pruning and set
// constraints. Crit qualification is checked after scoring each such leaf.
func (l setLayout) combinationCount(pools [6][]preparedDisc) int64 {
	if l.equipped == nil && len(l.four) == 0 && len(l.two) == 0 {
		total := 1.0
		for _, pool := range pools {
			total *= float64(len(pool))
		}
		return exactProgressTotal(total)
	}

	bySet := map[string][6]int{}
	for slot, pool := range pools {
		for _, disc := range pool {
			counts := bySet[disc.stat.Name]
			counts[slot]++
			bySet[disc.stat.Name] = counts
		}
	}
	const allSlots = 1<<6 - 1
	const two, four = 1, 2
	const both = two | four
	required := 0
	if len(l.two) > 0 {
		required |= two
	}
	if len(l.four) > 0 {
		required |= four
	}
	// Assign one set at a time. Each occupied-slot mask records how many
	// assignments have met neither, either or both piece-count requirements.
	var ways [1 << 6][4]float64
	ways[0][0] = 1
	for name, counts := range bySet {
		isTwo, isFour := slices.Contains(l.two, name), slices.Contains(l.four, name)
		var next [1 << 6][4]float64
		for subset := 0; subset <= allSlots; subset++ {
			pieces := bits.OnesCount(uint(subset))
			if l.equipped != nil && pieces != l.equipped[name] {
				continue
			}
			mult := 1.0
			for mask := uint(subset); mask != 0; mask &= mask - 1 {
				mult *= float64(counts[bits.TrailingZeros(mask)])
			}
			if mult == 0 {
				continue
			}
			met := 0
			// With both roles requested the two-piece and four-piece sets must differ.
			if isTwo && pieces >= 2 && (required != both || pieces == 2) {
				met |= two
			}
			if isFour && pieces >= 4 {
				met |= four
			}
			free := allSlots ^ subset
			for occupied := free; ; occupied = (occupied - 1) & free {
				for flags, n := range ways[occupied] {
					next[occupied|subset][flags|met] += n * mult
				}
				if occupied == 0 {
					break
				}
			}
		}
		ways = next
	}
	return exactProgressTotal(ways[allSlots][required])
}

func exactProgressTotal(total float64) int64 {
	// Above the largest exact JSON integer in a browser, show the running count alone.
	if total > 1<<53-1 {
		return 0
	}
	return int64(total)
}
