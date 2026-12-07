package lab

import (
	"slices"

	"zzz_helper/modules/zzz/models"
)

type storedShare struct {
	release  int
	fraction float64
}

// Precompute where deposits pay out. Inventory candidates change the damage
// dealt by each hit, but share the same ordered actions and discharge dates.
func storedShares(rule *models.StoredDamageRule, seq *RotationSequence, rank int, windows []WindowState) []storedShare {
	if rule == nil || seq == nil {
		return nil
	}
	on := func(key string) bool {
		return slices.ContainsFunc(windows, func(w WindowState) bool { return w.Name == key && w.Active })
	}
	if !on(rule.Window) {
		return nil
	}
	plan := make([]storedShare, len(seq.Steps))
	next := -1
	for i := len(plan) - 1; i >= 0; i-- {
		if slices.Contains(rule.Discharge, seq.Steps[i].Technique) {
			next = i
		}
		plan[i].release = next
	}
	if next < 0 {
		return nil
	}
	usedFirst, prepared := false, false
	for i, step := range seq.Steps {
		if step.Technique == rule.Prepare {
			prepared = true
		}
		if plan[i].release < 0 {
			continue
		}
		rate := 0.0
		switch {
		case step.Stage == rule.RuinStage:
			rate = rule.RuinRate
		case slices.Contains(rule.Marking, step.Technique):
			rate = rule.MarkedRate
		case rank >= rule.ExpansionRank:
			rate = rule.OtherRate
		}
		strength := 1.0
		if rank >= rule.ExpansionRank {
			strength += rule.AccumulationBuff
		}
		if rank >= rule.FirstRank && !usedFirst && prepared && plan[i].release == i && on(rule.FirstWindow) {
			// Only the first use receives this bonus when a step is repeated.
			strength += rule.FirstBoost / float64(step.Count)
			usedFirst = true
		}
		plan[i].fraction = rate * strength
		if rank >= rule.EchoRank && step.Technique == rule.EchoTechnique {
			plan[i].fraction *= 1 + rule.EchoRate
		}
	}
	return plan
}
