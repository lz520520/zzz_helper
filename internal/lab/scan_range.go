package lab

import (
	"context"
	"fmt"
	"slices"
)

// Numbering follows the filtered inventory starting at the current screen.
type ScanRangeInput struct {
	Rarity     string `json:"rarity,omitempty"`
	strict     bool
	progress   func(int, int)
	readingKey string
	Sets       []string `json:"sets" jsonschema:"allowlisted disc set names from the in-game filter"`
	Slot       int      `json:"slot,omitempty" jsonschema:"optional expected slot from 1 to 6"`
	MinLevel   int      `json:"minLevel,omitempty"`
	MaxLevel   *int     `json:"maxLevel,omitempty"`
	First      int      `json:"first,omitempty" jsonschema:"first sleeve, inclusive, starting at 1"`
	Last       int      `json:"last,omitempty" jsonschema:"last sleeve, inclusive; omit to read to the end of the requested range"`
	AllPages   bool     `json:"allPages,omitempty" jsonschema:"continue paging the game's filtered list without rereading overlapping rows"`
	Mode       string   `json:"mode,omitempty" jsonschema:"foreground or background; selection is verified visually before OCR"`
}

func (in ScanRangeInput) matches(d *Disc) bool {
	return d != nil && d.Level == 15 && slices.Contains(in.Sets, d.Set) && (in.Slot == 0 || in.Slot == d.Slot) && (in.Rarity == "" || d.Rarity == in.Rarity)
}

type RangeItem struct {
	Index int `json:"index"`
	Scan
}
type RangeResult struct {
	OCRReads  int         `json:"ocrReads"`
	CacheHits int         `json:"cacheHits"`
	Opened    int         `json:"opened"`
	Available int         `json:"available"`
	Pages     int         `json:"pages"`
	Items     []RangeItem `json:"items"`
	Stopped   string      `json:"stopped,omitempty"`
}

func (s *Service) ScanRange(ctx context.Context, in ScanRangeInput) (RangeResult, error) {
	s.gameMu.Lock()
	defer s.gameMu.Unlock()
	b := visionBatch{service: s}
	defer b.close()
	return s.scanRange(ctx, in, b.call)
}

func (s *Service) scanRange(ctx context.Context, in ScanRangeInput, call visionCall) (RangeResult, error) {
	out := RangeResult{Items: []RangeItem{}}
	if in.First == 0 {
		in.First = 1
	}
	if len(in.Sets) == 0 || len(in.Sets) > 50 || in.First < 1 || in.Last < 0 || !in.AllPages && (in.First > 24 || in.Last > 24) || in.Last > 0 && in.Last < in.First || in.Slot < 0 || in.Slot > 6 || in.MinLevel < 0 || in.MinLevel > 15 || in.MaxLevel != nil && (*in.MaxLevel < in.MinLevel || *in.MaxLevel > 15) {
		return out, fmt.Errorf("请指定目标套装及有效的可见盘序号、槽位和等级范围")
	}
	if in.MaxLevel != nil && *in.MaxLevel < 15 || in.Rarity != "" && in.Rarity != "S" {
		return out, fmt.Errorf("游戏采集仅打开 15 级 S 盘，请核对范围")
	}
	if in.Mode == "" {
		in.Mode = "background"
	}
	if in.Mode != "foreground" && in.Mode != "background" {
		return out, fmt.Errorf("窗口输入模式无效")
	}
	var levels []int
	var stamps []string
	type cell struct {
		Count         int
		Data          []byte
		Levels        []int
		Stamps        []string
		PinnedOutside bool
		ReadingKey    string
	}
	read := func(i, expected int, firstInSlot bool) (cell, error) {
		var r cell
		args := map[string]any{"mode": in.Mode, "index": i, "levels": i == 0, "slot": in.Slot}
		if firstInSlot && in.strict {
			args["pinnedScope"] = map[string]any{"slot": in.Slot, "sets": in.Sets}
		}
		if i > 0 {
			args["expectedCount"] = expected
			if i <= len(stamps) {
				args["labelStamp"] = stamps[i-1]
			}
		}
		err := call(ctx, "inventory_cell", args, &r)
		if i == 0 {
			levels = r.Levels
			stamps = r.Stamps
		}
		return r, err
	}
	first, err := read(0, 0, false)
	if err != nil {
		return out, err
	}
	count, offset, next := first.Count, 0, in.First
	seen := map[string]bool{}
	for {
		out.Pages++
		out.Available = offset + count
		last := out.Available
		if in.Last > 0 {
			last = min(in.Last, last)
		}
		for ; next <= last; next++ {
			if in.progress != nil {
				in.progress(next, out.Available)
			}
			index := next - offset - 1
			if index >= len(levels) || levels[index] < 0 {
				out.Stopped = fmt.Sprintf("第 %d 张盘的等级标签仍无法确认，已停在当前页", next)
				return out, nil
			}
			if levels[index] != 15 {
				out.Items = append(out.Items, RangeItem{Index: next, Scan: Scan{Status: "skipped", Reason: "盘面等级不在采集范围"}})
				continue
			}
			selected, err := read(next-offset, count, next == 1)
			if err != nil {
				out.Stopped = err.Error()
				return out, nil
			}
			if selected.Count != count || len(selected.Data) == 0 && !selected.PinnedOutside {
				out.Stopped = "游戏列表已变化，请核对筛选后继续"
				return out, nil
			}
			out.Opened++
			if selected.PinnedOutside {
				out.Items = append(out.Items, RangeItem{Index: next, Scan: Scan{Status: "skipped", Reason: "当前佩戴的置顶盘不在筛选套装内"}})
				continue
			}
			img, err := imageInfo(selected.Data)
			if err != nil {
				return out, err
			}
			in.readingKey = selected.ReadingKey
			r, err := s.scanImage(ctx, call, img, "", false, nil, &in, seen)
			if err != nil {
				out.Stopped = err.Error()
				return out, nil
			}
			if r.cached {
				out.CacheHits++
			} else {
				out.OCRReads++
			}
			out.Items = append(out.Items, RangeItem{Index: next, Scan: r})
		}
		if !in.AllPages || in.Last > 0 && next > in.Last || ctx.Err() != nil {
			break
		}
		var page struct {
			Moved          bool
			Advance, Count int
		}
		if err := call(ctx, "inventory_page", map[string]string{"mode": in.Mode}, &page); err != nil {
			out.Stopped = err.Error()
			break
		}
		if !page.Moved {
			break
		}
		if page.Advance <= 0 || page.Advance >= count || page.Advance+page.Count <= count {
			out.Stopped = "未能确认连续页的位置，请核对游戏列表"
			break
		}
		offset, count = offset+page.Advance, page.Count
		pageStart, err := read(0, 0, false)
		if err != nil {
			return out, err
		}
		if pageStart.Count != count {
			out.Stopped = "游戏列表已变化"
			break
		}
	}
	return out, ctx.Err()
}
