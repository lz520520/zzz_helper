package lab

import (
	"fmt"
	"math"
	"reflect"
	"strings"

	"zzz_helper/modules/zzz/data"
	"zzz_helper/modules/zzz/models"
)

type MainStatOptions struct {
	Slot      int    `json:"slot" jsonschema:"equipped slot 4, 5 or 6"`
	Reference string `json:"reference,omitempty" jsonschema:"main stat key used as the denominator, defaults to the equipped main stat"`
}

type MainStatComparison struct {
	Slot      int           `json:"slot"`
	Set       string        `json:"set,omitempty"`
	Rarity    string        `json:"rarity,omitempty"`
	Level     int           `json:"level"`
	Equipped  string        `json:"equipped,omitempty"`
	Reference string        `json:"reference,omitempty"`
	Rows      []MainStatRow `json:"rows,omitempty"`
	Note      string        `json:"note,omitempty"`
}

type MainStatRow struct {
	Key              string                `json:"key"`
	Value            float64               `json:"value"`
	ConflictsWithSub bool                  `json:"conflictsWithSub,omitempty" jsonschema:"theoretical comparison only, the same stat is present as a substat"`
	Score            float64               `json:"score"`
	RelativeGain     float64               `json:"relativeGain" jsonschema:"expected damage change in percent relative to the selected main stat"`
	Panel            models.AgentAttribute `json:"panel"`
	Combat           models.AgentAttribute `json:"combat"`
}

// Read the same field names as fillStat. StatDefs and mainAllowed restrict
// these model fields to main stats that can actually roll on this slot.
var maxMainStats = func() Stats {
	v := reflect.ValueOf(data.BaseDriverDiskMainStat)
	out := Stats{}
	for i := 0; i < v.NumField(); i++ {
		key, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("yaml"), ",")
		out[key] = v.Field(i).Float()
	}
	return out
}()

// Variable main stats start at a quarter of the maximum. Percentage caps
// scale by rarity, while anomaly proficiency has its own integer caps.
// https://wiki.biligame.com/zzz/驱动盘 and https://www.prydwen.gg/zenless/guides/disk-drives-stats
func mainStatValues(slot int, rarity string, level int) (Stats, bool) {
	var capLevel int
	var scale, proficiency float64
	switch rarity {
	case "S":
		capLevel, scale, proficiency = 15, 1, maxMainStats["anomaly_proficiency"]
	case "A":
		capLevel, scale, proficiency = 12, 2.0/3, 60
	case "B":
		capLevel, scale, proficiency = 9, 1.0/3, 32
	default:
		return nil, false
	}
	if level < 0 || level > capLevel || slot < 4 || slot > 6 {
		return nil, false
	}
	factor := .25 + .75*float64(level)/float64(capLevel)
	values := Stats{}
	for _, def := range StatDefs {
		if mainAllowed(slot, def.Key) {
			limit := maxMainStats[def.Key] * scale
			if def.Key == "anomaly_proficiency" {
				limit = proficiency
			}
			values[def.Key] = math.Round(limit*factor*1e8) / 1e8
		}
	}
	return values, level > 0 && level < capLevel
}

func (e *evaluator) compareMainStats(opts MainStatOptions, current [6]preparedDisc, disc *Disc) *MainStatComparison {
	c := &MainStatComparison{Slot: opts.Slot}
	if disc == nil {
		c.Note = fmt.Sprintf("当前方案的 %d 号位未装备驱动盘，请选择其他槽位。", opts.Slot)
		return c
	}
	c.Set, c.Rarity, c.Level = disc.Set, disc.Rarity, disc.Level
	if c.Rarity == "" && c.Level > 12 {
		c.Rarity = "S"
	}
	values, estimated := mainStatValues(c.Slot, c.Rarity, c.Level)
	if values == nil {
		c.Note = "请先在驱动盘库确认这张盘的稀有度和等级。"
		return c
	}
	for key, value := range disc.Main {
		if values[key] > 0 {
			c.Equipped = key
			// Preserve the recorded roll, including any rounding in the source.
			values[key] = value
		}
	}
	if c.Equipped == "" {
		c.Note = "请先在驱动盘库核对当前主属性。"
		return c
	}
	c.Reference = c.Equipped
	if values[opts.Reference] > 0 {
		c.Reference = opts.Reference
	}
	var referenceScore float64
	for _, def := range StatDefs {
		value := values[def.Key]
		if value <= 0 {
			continue
		}
		// current is a value copy. Replace the entire main field before
		// recalculating thresholds and per-action damage on the worn sets.
		main := &current[c.Slot-1].stat.Main
		*main = models.DriverDiskMainStat{}
		fillStat(main, Stats{def.Key: value})
		build, err := e.run(current, models.DriverDiskStat{})
		if err != nil {
			c.Rows = nil
			c.Note = err.Error()
			return c
		}
		if def.Key == c.Reference {
			referenceScore = build.Score
		}
		c.Rows = append(c.Rows, MainStatRow{
			Key: def.Key, Value: value, ConflictsWithSub: disc.Sub[def.Key] > 0,
			Score: build.Score, Panel: build.Panel, Combat: build.Combat,
		})
	}
	for i := range c.Rows {
		c.Rows[i].RelativeGain = gain(referenceScore, c.Rows[i].Score)
	}
	if estimated {
		c.Note = "替换值按同等级成长估算，游戏面板可能有取整差异。"
	}
	return c
}
