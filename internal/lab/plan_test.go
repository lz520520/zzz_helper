package lab

import (
	"context"
	"database/sql"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"time"

	"zzz_helper/modules/zzz/models"
)

func TestInventoryTextCacheRechecksWearerAndPreservesCopies(t *testing.T) {
	ctx := context.Background()
	s := testLab(t)
	d := makeDisc(1, "")
	d.Rarity = "S"
	d.Sub = Stats{"critical_rate": .048, "critical_damage": .096, "attack": 38, "defense": 30}
	scope := ScanRangeInput{Slot: 1, Sets: []string{d.Set}, Rarity: "S", readingKey: "text A"}
	seen := map[string]bool{}
	reads, badges := 0, 0
	var occupied bool
	call := func(_ context.Context, op string, in, out any) error {
		var reply any
		switch op {
		case "ocr":
			reads++
			copy := d
			copy.Unverified = occupied
			reply = inventoryReading{Scan: Scan{Disc: &copy}, BadgeBounds: []int{10, 10, 20, 20}}
		case "inventory_badge":
			badges++
			if in.(map[string]any)["captureId"] == "" {
				t.Fatal("missing source image")
			}
			reply = map[string]bool{"unverified": occupied}
		default:
			t.Fatalf("unexpected vision operation %s", op)
		}
		data, err := json.Marshal(reply)
		if err != nil {
			return err
		}
		return json.Unmarshal(data, out)
	}
	scan := func(id string) Scan {
		result, err := s.scanImage(ctx, call, Image{ID: id, MIME: "image/png", Data: []byte(id)}, "", false, nil, &scope, seen)
		if err != nil || result.Status != "saved" || result.Image != id {
			t.Fatalf("%s: %+v, %v", id, result, err)
		}
		return result
	}
	first := scan("frame-1")
	occupied = true
	second := scan("frame-2")
	if first.cached || !second.cached || second.Badge == nil || !*second.Badge || first.Disc.ID == second.Disc.ID || reads != 1 || badges != 1 {
		t.Fatal(first, second, reads, badges)
	}
	scope.readingKey = "text B"
	if scan("frame-3").cached || reads != 2 {
		t.Fatal("changed text reused")
	}
}

func TestRosterReusesScannedCopiesAndReleasedEvidence(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	rev := seedTestLogin(t, s)
	a := Member{Agent: Agent{Name: "甲", GameID: 1}}
	b := Member{Agent: Agent{Name: "乙", GameID: 2}}
	orig := makeDisc(1, "")
	orig.Set = "星之碑 "
	next := makeDisc(1, "")
	next.Set = "荆棘玫瑰"
	next.Sub = Stats{"critical_rate": .048}
	img := Image{ID: "loose-x", MIME: "image/png", Data: []byte{1}}
	next.Image = img.ID
	scan, err := s.persistObservation(ctx, img, Scan{Image: img.ID, Disc: &next}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	scanned := scan.Disc.ID
	sync := func(ad, bd []Disc) {
		a.Discs, b.Discs = ad, bd
		if _, err := s.importRoster(ctx, Roster{"123", []Member{b, a}}, rev); err != nil {
			t.Fatal(err)
		}
	}
	sync([]Disc{orig}, nil)
	worn, _ := scanDiscs(ctx, s.Store.db, "WHERE owner='甲'")
	first := worn[0].ID
	sync([]Disc{next}, nil)
	historical, err := s.scanImage(ctx, s.helper, img, "", false, nil, nil, nil)
	if err != nil || historical.Disc.ID != scanned || historical.Disc.Owner != "甲" {
		t.Fatal("旧截图未反映最新佩戴关系", err, historical)
	}
	orig.Set = "星之碑"
	orig.Image = "released"
	again, err := s.persistObservation(ctx, Image{ID: orig.Image, MIME: "image/png", Data: []byte{2}}, Scan{Image: orig.Image, Disc: &orig}, nil, "")
	if err != nil || again.Disc.ID != first || again.Disc.Unverified || again.Disc.LastOwner != "" {
		t.Fatal("卸下后的空闲截图未复用原实物", err, again)
	}
	sync([]Disc{orig}, []Disc{next})
	ds, _ := scanDiscs(ctx, s.Store.db, "")
	if len(ds) != 2 {
		t.Fatal("换盘生成重复库存", len(ds))
	}
	for _, d := range ds {
		if d.ID == first && d.Owner != "甲" || d.ID == scanned && d.Owner != "乙" {
			t.Fatal(d)
		}
	}
	sync([]Disc{orig}, []Disc{orig})
	badge := orig
	badge.Image = "same-badge"
	badge.Unverified = true
	seen := map[string]bool{}
	for range 2 {
		scan, err = s.persistObservation(ctx, Image{ID: badge.Image, MIME: "image/png", Data: []byte{3}}, Scan{Image: badge.Image, Disc: &badge}, seen, "")
		if err != nil || !scan.OwnerAmbiguous || scan.Disc.Owner != "" {
			t.Fatal("无法识别的头像不能指认为某位佩戴者", err, scan)
		}
	}
	if len(seen) != 2 {
		t.Fatal("两张同属性装备盘发生合并")
	}
}

func TestScopedSharpSearchMatchesEnumeration(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	a := Agent{Name: "测试锋御", Specialty: "armorer", Element: "fire", Base: &models.AgentAttribute{Defense: 1000, CriticalRate: 1.91, SharpCritDamage: 1.5}}
	if _, err := s.Store.SaveAgent(ctx, a); err != nil {
		t.Fatal(err)
	}
	var worn [6]string
	for n := 1; n <= 6; n++ {
		d := makeDisc(n, a.Name)
		d.Set = "星之碑"
		if n < 3 {
			d.Set = "荆棘玫瑰"
		}
		r, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d})
		if err != nil {
			t.Fatal(err)
		}
		worn[n-1] = r.ID
		if n <= 2 {
			for i := 1; i <= 3; i++ {
				q := d
				q.Owner = ""
				q.Sub = Stats{"defense_bonus": float64(i) * .048}
				q.Rarity = "S"
				if i == 3 {
					q.Level = 0
				}
				if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: q}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	in := AnalysisInput{Agent: a.Name, MatchEquippedSets: true, Slots: []int{1}, MinLevel: 15, Rarity: "S", FullCrit: true}
	r, err := s.Analyze(ctx, in, true)
	if err != nil {
		t.Fatal(err)
	}
	if r.Candidates[0] != 3 || r.Representatives[0] != 2 || r.Evaluated != 2 || r.CritCap != 2 || r.Alternative.Combat.CriticalRate != 2 {
		t.Fatal(r.Candidates, r.Representatives, r.Evaluated)
	}
	if !reflect.DeepEqual(r.Alternative.Slots[1:], worn[1:]) {
		t.Fatal("未开放槽位被更换")
	}
	all, _ := scanDiscs(ctx, s.Store.db, "WHERE slot=1")
	best := r.Baseline.Score
	for _, d := range all {
		if d.Level == 15 {
			c, err := s.Analyze(ctx, AnalysisInput{Agent: a.Name, Candidate: d.ID}, false)
			if err != nil {
				t.Fatal(err)
			}
			best = max(best, c.Alternative.Score)
		}
	}
	closeTo(t, r.Alternative.Score, best)
	plan, err := s.SavePlan(ctx, BuildPlan{Name: "毕业", Input: in})
	if err != nil {
		t.Fatal(err)
	}
	st, err := s.StartPlan(ctx, PlanRequest{plan.ID, "inventory"})
	if err != nil {
		t.Fatal(err)
	}
	for until := time.Now().Add(5 * time.Second); st.State == "running" && time.Now().Before(until); {
		time.Sleep(time.Millisecond * 10)
		st, err = s.PlanStatus(ctx, plan.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	if st.State != "complete" || st.ReportID == "" {
		t.Fatal(st)
	}
	if st.Search == nil || st.Search.Stage != "complete" || st.Search.Total != int64(r.Evaluated) || st.Search.Evaluated != st.Search.Total {
		t.Fatal("搜索计划完成时应保留与实际评分组合数一致的进度", st.Search)
	}
}

func TestNamedFourPlusTwoSearchAndCapture(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	saveAgent(t, s, "甲")
	const four, two = "星之碑", "啄木鸟电音"
	for slot := 1; slot <= 6; slot++ {
		d := makeDisc(slot, "甲")
		d.Set = four
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d}); err != nil {
			t.Fatal(err)
		}
		if slot == 1 || slot == 6 {
			d = makeDisc(slot, "")
			d.Set = two
			if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d}); err != nil {
				t.Fatal(err)
			}
		}
	}
	in := AnalysisInput{Agent: "甲", FourPiece: four}
	anyFour, err := s.Analyze(ctx, in, true)
	if err != nil || anyFour.Evaluated != 4 {
		t.Fatalf("四件套单独指定应允许 4、5 或 6 件，实际 %d，%v", anyFour.Evaluated, err)
	}
	in.TwoPiece = two
	exact, err := s.Analyze(ctx, in, true)
	if err != nil || exact.Evaluated != 1 || exact.Alternative.Sets[four] != 4 || exact.Alternative.Sets[two] != 2 {
		t.Fatalf("四加二未严格执行，实际搜索 %d 组，%v", exact.Evaluated, err)
	}
	scope, _, err := s.planScope(ctx, BuildPlan{Input: in})
	if err != nil || len(scope.Sets) != 2 || !slices.Contains(scope.Sets, two) || !slices.Contains(scope.Sets, four) {
		t.Fatalf("自动采集范围 %v，%v", scope.Sets, err)
	}
	in.Slots = []int{1}
	if _, err = s.Analyze(ctx, in, true); err == nil {
		t.Fatal("锁定 6 号位后仍然允许仅一张啄木鸟的组合")
	}
	in.Slots, in.MatchEquippedSets = nil, true
	if _, _, err = s.planScope(ctx, BuildPlan{Input: in}); err == nil {
		t.Fatal("应在游戏采集前报告与已穿套装的冲突")
	}
}

func TestAlternativeSetRolesSearchEachBuildOnce(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	saveAgent(t, s, "甲")
	const star, rose, wood = "星之碑", "荆棘玫瑰", "啄木鸟电音"
	for slot := 1; slot <= 6; slot++ {
		for _, name := range []string{star, rose, wood} {
			d := makeDisc(slot, "")
			d.Set = name
			if name == star {
				d.Owner = "甲"
			}
			if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d}); err != nil {
				t.Fatal(err)
			}
		}
	}
	in := AnalysisInput{Agent: "甲", FourPieceSets: []string{star, rose}, TwoPieceSets: []string{rose, wood, wood}}
	r, err := s.Analyze(ctx, in, true)
	if err != nil || r.Evaluated != 45 || len(r.SetComparisons) != 3 {
		t.Fatalf("每个合法组合应有 15 种槽位分配，实际 %d / %d，%v", r.Evaluated, len(r.SetComparisons), err)
	}
	highest := 0.0
	for _, pair := range r.SetComparisons {
		if pair.FourPiece == pair.TwoPiece || pair.Evaluated != 15 || pair.BestScore == nil {
			t.Fatal(pair)
		}
		single, err := s.Analyze(ctx, AnalysisInput{Agent: "甲", FourPiece: pair.FourPiece, TwoPiece: pair.TwoPiece}, true)
		if err != nil {
			t.Fatal(err)
		}
		closeTo(t, *pair.BestScore, single.Alternative.Score)
		highest = max(highest, *pair.BestScore)
	}
	closeTo(t, r.Alternative.Score, highest)
	ev, _, err := s.planScope(ctx, BuildPlan{Input: in})
	if err != nil || !slices.Equal(ev.Sets, roleSets([]string{star, rose, wood}, "")) {
		t.Fatalf("采集应使用套装并集，实际 %v，%v", ev.Sets, err)
	}
	in.FourPieceSets = nil
	partial, err := s.Analyze(ctx, in, true)
	// 3^6 minus builds with at most one rose AND at most one wood.
	if err != nil || partial.Evaluated != 729-(1+6+6+30) {
		t.Fatalf("多个两件套命中同一配装时只应算一次，实际 %d，%v", partial.Evaluated, err)
	}
	if _, _, err := s.planScope(ctx, BuildPlan{Input: in}); err == nil {
		t.Fatal("单边件数要求不能限定补位盘的自动采集范围")
	}
	in.FourPieceSets, in.TwoPieceSets = []string{star}, []string{wood, "无库存"}
	withEmpty, err := s.Analyze(ctx, in, true)
	if err != nil || len(withEmpty.SetComparisons) != 2 {
		t.Fatal(err, withEmpty.SetComparisons)
	}
	for _, row := range withEmpty.SetComparisons {
		if row.TwoPiece == "无库存" && (row.BestScore != nil || row.Evaluated != 0) {
			t.Fatal("没有候选的组合不应有分数", row)
		}
	}
	if n, ok := withEmpty.Pool.BySet["无库存"]; !ok || n.Candidates != 0 || withEmpty.Pool.BySet[wood].Candidates != 6 {
		t.Fatal("套装汇总须包含零张的备选类型", withEmpty.Pool.BySet)
	}
	in.TwoPieceSets = []string{star}
	if _, err := s.Analyze(ctx, in, true); err == nil {
		t.Fatal("不能将同一套装同时作为四件和两件")
	}
}

func TestDiscIndexMigrationKeepsIDs(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	d, _ := s.Store.SaveDisc(ctx, DiscInput{Disc: makeDisc(2, "")})
	err := s.Store.transaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE lab_disc SET signature='legacy'"); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM lab_record WHERE kind='meta' AND key='disc-signature-v2'")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(s.Store.path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	found, err := scanDiscs(ctx, reopened.db, "WHERE signature=?", d.fingerprint())
	if err != nil || len(found) != 1 || found[0].ID != d.ID {
		t.Fatal("旧库存索引迁移丢失实例", err, found)
	}
}

func TestPlanReviewResumesOnlyObservedSleeves(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	saveAgent(t, s, "甲")
	for slot := 1; slot <= 6; slot++ {
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: makeDisc(slot, "甲")}); err != nil {
			t.Fatal(err)
		}
	}
	extra := makeDisc(1, "")
	extra.Sub = Stats{"attack_bonus": .3}
	if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: extra}); err != nil {
		t.Fatal(err)
	}
	p, err := s.SavePlan(ctx, BuildPlan{Name: "截图范围", Input: AnalysisInput{Agent: "甲", Slots: []int{1}, MatchEquippedSets: true}})
	if err != nil {
		t.Fatal(err)
	}
	ev, _, err := s.planScope(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	d := makeDisc(1, "")
	d.Image = "to-review"
	d.Sub = Stats{"attack": 19}
	_, err = s.persistObservation(ctx, Image{ID: d.Image, MIME: "image/png", Data: []byte{1}}, Scan{Image: d.Image, Disc: &d, Reason: "核对词条", Status: "review"}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	ev.Items = []observedSleeve{{Image: d.Image, Slot: 1}, {Image: d.Image, Slot: 1}}
	if err = s.Store.transaction(ctx, func(tx *sql.Tx) error { return putRecord(ctx, tx, "plan_evidence", p.ID, ev) }); err != nil {
		t.Fatal(err)
	}
	st := PlanStatus{}
	if err = s.runPlan(ctx, p, "resume", &st); err != nil || st.State != "review" || st.ReportID != "" {
		t.Fatal("未复核不应生成最优报告", err, st)
	}
	saved, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d})
	if err != nil {
		t.Fatal(err)
	}
	st = PlanStatus{}
	if err = s.runPlan(ctx, p, "resume", &st); err != nil || st.State != "complete" {
		t.Fatal(err, st)
	}
	r, err := s.Store.Report(ctx, st.ReportID)
	if err != nil {
		t.Fatal(err)
	}
	if r.Result.Candidates[0] != 2 || r.Result.Representatives[0] != 1 || len(r.Result.Input.IDs) != 2 || r.Result.Input.IDs[0] != saved.ID || r.Result.Input.IDs[1] == saved.ID {
		t.Fatal("两格独立实物或截图范围丢失", r.Result.Input.IDs, r.Result.Candidates, r.Result.Representatives)
	}
}

func TestCaptureSkipsCachedNonMaxDiscAndRejectsLowerRange(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	d := makeDisc(1, "")
	d.Level = 14
	img := Image{ID: "old-low-level", MIME: "image/png", Data: []byte{1}}
	d.Image = img.ID
	_, err := s.persistObservation(ctx, img, Scan{Image: img.ID, Disc: &d}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	scope := ScanRangeInput{Sets: []string{d.Set}, Slot: 1}
	for _, rangeFilter := range []*ScanRangeInput{nil, &scope} {
		seen := make(map[string]bool)
		r, err := s.scanImage(ctx, s.helper, img, "", false, nil, rangeFilter, seen)
		if err != nil || r.Status != "skipped" || r.Disc != nil || len(seen) != 0 {
			t.Fatal("低等级历史截图被再次读取", err, r)
		}
	}
	maxLevel := 14
	scope.MaxLevel = &maxLevel
	r, err := s.ScanRange(ctx, scope)
	if err == nil || r.Opened != 0 {
		t.Fatal("低于 15 级的收集范围不应操作游戏", err, r)
	}
}
