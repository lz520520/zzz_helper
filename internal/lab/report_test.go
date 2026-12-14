package lab

import (
	"context"
	"database/sql"
	"reflect"
	"testing"

	"zzz_helper/modules/zzz/models"
)

func TestReportRestoresSelectionsAcrossAnalysisModes(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	saveAgent(t, s, "甲")
	for slot := 1; slot <= 6; slot++ {
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: makeDisc(slot, "甲")}); err != nil {
			t.Fatal(err)
		}
	}
	spare, err := s.Store.SaveDisc(ctx, DiscInput{Disc: makeDisc(1, ""), Distinct: true})
	if err != nil {
		t.Fatal(err)
	}
	input := AnalysisInput{Agent: "甲", Candidate: spare.ID, Slots: []int{}, MinLevel: 15,
		FourPieceSets: []string{spare.Set}, TwoPieceSets: []string{spare.Set}, IDs: []string{spare.ID}}
	single, err := s.Analyze(ctx, input, false)
	if err != nil || single.Alternative == nil || single.Alternative.Slots[0] != spare.ID {
		t.Fatal("single-disc evaluation applied its inactive search settings", err)
	}
	saved, err := s.Store.Report(ctx, single.ReportID)
	if err != nil || !reflect.DeepEqual(saved.Result.Input, input) {
		t.Fatal("single-disc report lost the editor selections", err)
	}
	if _, err := s.Analyze(ctx, saved.Result.Input, true); err == nil {
		t.Fatal("search accepted a four-piece and two-piece pair of the same set")
	}
	searchInput := AnalysisInput{Agent: "甲", Candidate: "no-longer-in-inventory", Slots: []int{}}
	search, err := s.Analyze(ctx, searchInput, true)
	if err != nil || search.Pool == nil || search.Alternative == nil {
		t.Fatal("six-disc search applied an inactive single-disc selection", err)
	}
	reopened, err := s.Store.Report(ctx, search.ReportID)
	if err != nil || reopened.Result.Input.Candidate != searchInput.Candidate || reopened.Result.Input.Slots != nil {
		t.Fatal("search report lost the candidate or the default all-slot scope", err)
	}
	if _, err := s.Analyze(ctx, reopened.Result.Input, false); err == nil {
		t.Fatal("a single-disc rerun must validate its selected candidate")
	}
	saveAgent(t, s, "乙")
	member := Support{Name: "乙", Mode: "imported", Position: 2}
	solo, err := s.Analyze(ctx, AnalysisInput{Agent: "甲", Team: []Support{member}}, false)
	if err != nil {
		t.Fatal(err)
	}
	saved, err = s.Store.Report(ctx, solo.ReportID)
	if err != nil || len(saved.Result.Input.Team) != 1 || saved.Result.Input.Team[0].Position != 2 {
		t.Fatal("a teammate in the second slot moved on reload", err)
	}
}

func TestNextRollsUseEachBuildAtTheCritCap(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	a, err := s.Store.SaveAgent(ctx, Agent{Name: "甲", Base: &models.AgentAttribute{Attack: 1000, CriticalRate: .97, CriticalDamage: 1}})
	if err != nil {
		t.Fatal(err)
	}
	for slot := 1; slot <= 6; slot++ {
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: makeDisc(slot, a.Name)}); err != nil {
			t.Fatal(err)
		}
	}
	in := AnalysisInput{Agent: a.Name, Buff: models.AgentAttribute{CriticalRate: .02}}
	initial, err := s.Analyze(ctx, in, false)
	if err != nil || len(initial.Rolls) == 0 || len(initial.AlternativeRolls) != 0 {
		t.Fatal("current build only", err)
	}
	unchanged, err := s.Analyze(ctx, in, true)
	if err != nil || unchanged.Alternative == nil || !reflect.DeepEqual(unchanged.Rolls, unchanged.AlternativeRolls) {
		t.Fatal("same six discs should have the same next rolls", err)
	}
	d := makeDisc(1, "")
	d.Sub = Stats{"critical_rate": .048}
	loose, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d})
	if err != nil {
		t.Fatal(err)
	}
	var changed Result
	for _, optimize := range []bool{false, true} {
		in.Candidate = loose.ID
		if optimize {
			in.Candidate = ""
		}
		changed, err = s.Analyze(ctx, in, optimize)
		if err != nil || changed.Alternative == nil || changed.Alternative.Slots[0] != loose.ID {
			t.Fatal("expected build with capped crit", optimize, err)
		}
		for side, rolls := range [][]Gain{changed.Rolls, changed.AlternativeRolls} {
			gains := map[string]float64{}
			for i, g := range rolls {
				if i > 0 && rolls[i-1].GainPct < g.GainPct {
					t.Fatal("rolls out of order", side, g)
				}
				gains[g.Key] = g.GainPct
			}
			for _, stat := range StatDefs {
				if _, ok := gains[stat.Key]; ok != (stat.Roll > 0) {
					t.Fatal("unexpected roll coverage", side, stat.Key)
				}
			}
			rate := []float64{.99, 1}[side]
			closeTo(t, gains["critical_rate"], (2/(1+rate)-1)*100)
			closeTo(t, gains["critical_damage"], .048*rate/(1+rate)*100)
		}
	}
	if err := s.Store.DeleteDisc(ctx, loose.ID); err != nil {
		t.Fatal(err)
	}
	saved, err := s.Store.Report(ctx, changed.ReportID)
	if err != nil || !reflect.DeepEqual(saved.Result.AlternativeRolls, changed.AlternativeRolls) {
		t.Fatal("saved replacement gains changed with inventory", err)
	}
	for _, r := range []Result{unchanged, changed} {
		if _, err := s.Store.db.Exec(`UPDATE lab_record SET body=json_remove(body,'$.result.alternativeRolls') WHERE kind='report' AND key=?`, r.ReportID); err != nil {
			t.Fatal(err)
		}
		old, err := s.Store.Report(ctx, r.ReportID)
		if err != nil {
			t.Fatal(err)
		}
		var want []Gain
		if r.ReportID == unchanged.ReportID {
			want = r.Rolls
		}
		if !reflect.DeepEqual(old.Result.AlternativeRolls, want) {
			t.Fatal("old report attributed gains to the wrong discs", r.ReportID)
		}
	}
}

func TestReportKeepsFullPanelAtRecordedRevision(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	rows := []PanelStat{{Name: "锐暴伤害", Final: "150.0%"}, {Name: "锐能自动累积", Final: "1.50"}, {Name: "穿透率", Final: "0.0%"}}
	a, err := s.Store.SaveAgent(ctx, Agent{Name: "甲", Specialty: "armorer", Element: "fire", PanelStats: rows,
		Base: &models.AgentAttribute{Defense: 1000, SharpCritDamage: 1.5}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.Analyze(ctx, AnalysisInput{Agent: a.Name}, false)
	if err != nil || !reflect.DeepEqual(result.Agent.PanelStats, rows) {
		t.Fatal("报告应包含零值与专属资源快照", err)
	}
	if err = s.Store.transaction(ctx, func(tx *sql.Tx) error {
		for _, rev := range []string{a.Updated, "older"} {
			r := SavedReport{Report: Report{ID: rev}, Result: &Result{Agent: &Agent{Name: a.Name, Updated: rev}}}
			if err := putRecord(ctx, tx, "report", rev, r); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(s.Store.path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	a.PanelStats = []PanelStat{{Name: "锐能自动累积", Final: "2.00"}}
	if _, err := reopened.SaveAgent(ctx, a); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{result.ReportID, a.Updated, "older"} {
		history, err := reopened.Report(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		want := rows
		if id == "older" {
			want = nil
		}
		if !reflect.DeepEqual(history.Result.Agent.PanelStats, want) {
			t.Fatalf("历史报告 %s 的面板来源不匹配", id)
		}
	}
}

func TestSearchReportUsesTheSolverPool(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	for _, name := range []string{"甲", "乙", "丙"} {
		saveAgent(t, s, name)
	}
	save := func(d Disc) Disc {
		t.Helper()
		saved, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d, Distinct: true})
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	var worn []Disc
	for n := 1; n <= 6; n++ {
		worn = append(worn, save(makeDisc(n, "甲")))
	}
	free := save(makeDisc(1, ""))
	taken := save(makeDisc(1, "乙"))
	save(makeDisc(1, "丙")) // Outside the requested IDs.
	d := makeDisc(1, "")
	d.Unverified = true
	pending := save(d)
	d = makeDisc(1, "")
	d.Unknown = []string{"未收录词条"}
	unknown := save(d)
	d = makeDisc(1, "")
	d.Level = 9
	low := save(d)
	d = makeDisc(1, "")
	d.Level, d.Rarity = 12, "A"
	lowerGrade := save(d)
	d = makeDisc(1, "")
	d.Set = "星之碑"
	otherSet := save(d)
	in := AnalysisInput{Agent: "甲", Sets: []string{free.Set}, MinLevel: 12, Rarity: "S", Slots: []int{1},
		IDs: []string{worn[0].ID, worn[1].ID, free.ID, free.ID, taken.ID, pending.ID, unknown.ID, low.ID, lowerGrade.ID, otherSet.ID, "missing"}}
	r, err := s.Analyze(ctx, in, true)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"missing": 1, "slot": 1, "level": 1, "rarity": 1, "set": 1, "unknown": 1, "occupied": 1, "unverified": 1}
	if r.Pool.SourceCount != 10 || !reflect.DeepEqual(r.Pool.Filtered, want) || r.Excluded != 2 || r.Candidates[0] != 2 || r.Representatives[0] != 1 {
		t.Fatal(r.Pool, r.Candidates, r.Representatives, r.Excluded)
	}
	if n := r.Pool.BySet[free.Set]; n != (PoolSetCounts{Candidates: 2, Fixed: 5, Occupied: 1, Unverified: 1}) {
		t.Fatal("套装级候选、固定盘与占用状态不符", n)
	}
	check := func(r Result, id, expected string) {
		t.Helper()
		for _, item := range r.Pool.Discs {
			if item.ID == id && item.Decision == expected {
				return
			}
		}
		t.Fatalf("missing %s decision for %s", expected, id)
	}
	check(r, free.ID, "pruned")
	check(r, worn[0].ID, "candidate")
	check(r, worn[5].ID, "fixed") // Locked equipment can be outside the source.
	check(r, taken.ID, "occupied")
	check(r, pending.ID, "unverified")
	in.IncludeOccupied = true
	withBorrowing, err := s.Analyze(ctx, in, true)
	if err != nil || withBorrowing.Excluded != 0 || withBorrowing.Candidates[0] != 4 {
		t.Fatal(err, withBorrowing.Excluded, withBorrowing.Candidates)
	}
	if _, err = s.Store.Equip(ctx, EquipInput{ID: taken.ID}); err != nil {
		t.Fatal(err)
	}
	history, err := s.Store.Report(ctx, r.ReportID)
	if err != nil || !reflect.DeepEqual(history.Result.Pool, r.Pool) || history.Result.Agent.Name != "甲" {
		t.Fatal("候选池应保留搜索时的佩戴状态", err)
	}
}

func TestHistoricalCaptureRemainsWithItsReport(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	r := SavedReport{Report: Report{ID: "original"}, Result: &Result{Input: AnalysisInput{IDs: []string{"a"}}}}
	run := PlanStatus{ID: "plan", ReportID: r.ID, State: "complete", Visited: 63, Skipped: 16, Opened: 49, Observed: 47}
	if err := s.Store.transaction(ctx, func(tx *sql.Tx) error {
		if err := putRecord(ctx, tx, "report", r.ID, r); err != nil {
			return err
		}
		return putRecord(ctx, tx, "plan_run", run.ID, run)
	}); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(s.Store.path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if err := reopened.transaction(ctx, func(tx *sql.Tx) error {
		return putRecord(ctx, tx, "plan_run", run.ID, PlanStatus{ID: run.ID, State: "running"})
	}); err != nil {
		t.Fatal(err)
	}
	history, err := reopened.Report(ctx, r.ID)
	if err != nil || !reflect.DeepEqual(run.captureSummary(), history.Result.Capture) || history.Result.Pool != nil {
		t.Fatal("历史报告只能补入可追溯的采集计数", history, err)
	}
}
