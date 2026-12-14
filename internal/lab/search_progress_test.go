package lab

import (
	"context"
	"errors"
	"testing"
)

func TestProgressTotalMatchesScoredLeaves(t *testing.T) {
	var pools [6][]preparedDisc
	names := [][]string{{"A", "A", "B", "D"}, {"A", "B", "C"}, {"A", "B", "D"}, {"A", "B", "C", "C"}, {"A", "B", "C"}, {"D"}}
	for slot, sets := range names {
		for _, set := range sets {
			var disc preparedDisc
			disc.stat.Name = set
			pools[slot] = append(pools[slot], disc)
		}
	}
	for _, layout := range []setLayout{
		{}, {two: []string{"A", "B", "C"}}, {four: []string{"A", "B"}},
		{two: []string{"A", "C", "D"}, four: []string{"A", "B", "D"}},
		{equipped: map[string]int{"A": 4, "D": 2}}, {equipped: map[string]int{"missing": 6}},
		{two: []string{"A"}, four: []string{"B"}, equipped: map[string]int{"A": 2, "B": 4}},
	} {
		want := 0
		counts := map[string]int{}
		var visit func(int)
		visit = func(slot int) {
			if slot == len(pools) {
				if layout.possible(counts, 0) {
					want++
				}
				return
			}
			for _, d := range pools[slot] {
				counts[d.stat.Name]++
				visit(slot + 1)
				counts[d.stat.Name]--
			}
		}
		visit(0)
		if got := layout.combinationCount(pools); got != int64(want) {
			t.Errorf("layout %+v: total %d, solver scores %d", layout, got, want)
		}
	}
}

func TestSearchProgressAndCancellation(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	saveAgent(t, s, "甲")
	for slot := 1; slot <= 6; slot++ {
		for range 2 {
			if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: makeDisc(slot, ""), Distinct: true}); err != nil {
				t.Fatal(err)
			}
		}
	}
	input := AnalysisInput{Agent: "甲"}
	cancelCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	_, err := s.Optimize(cancelCtx, input, func(p SearchProgress) {
		if p.Stage == "searching" {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled solver returned", err)
	}
	var reports int
	if err = s.Store.db.QueryRow(`SELECT COUNT(*) FROM lab_record WHERE kind='report'`).Scan(&reports); err != nil || reports != 0 {
		t.Fatal("cancelled search created a report", reports, err)
	}
	var events []SearchProgress
	r, err := s.Optimize(ctx, input, func(p SearchProgress) { events = append(events, p) })
	if err != nil {
		t.Fatal(err)
	}
	if len(events) < 4 || events[0].Stage != "preparing" || events[1].Stage != "searching" ||
		events[len(events)-2].Stage != "finalizing" || events[len(events)-1].Stage != "complete" {
		t.Fatal("incomplete stage sequence", events)
	}
	for i, p := range events[1:] {
		if p.Total != r.Evaluated || p.Evaluated < events[i].Evaluated || p.Evaluated > r.Evaluated {
			t.Fatal("inaccurate counts", p, r.Evaluated)
		}
	}
	if events[len(events)-1].Evaluated != r.Evaluated || r.Evaluated == 0 {
		t.Fatal("end of search does not match report", events, r.Evaluated)
	}
}
