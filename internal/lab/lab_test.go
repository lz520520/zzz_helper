package lab

import (
	"context"
	"database/sql"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"zzz_helper/modules/zzz/models"
)

func testLab(t *testing.T) *Service {
	t.Helper()
	c, err := LoadCatalog("")
	if err != nil {
		t.Fatal(err)
	}
	db, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.userConfigDir = t.TempDir()
	return NewService(db, c, "")
}
func saveAgent(t *testing.T, s *Service, name string) {
	t.Helper()
	_, err := s.Store.SaveAgent(context.Background(), Agent{Name: name, Base: &models.AgentAttribute{Attack: 1000, CriticalRate: .99, CriticalDamage: 1}})
	if err != nil {
		t.Fatal(err)
	}
}
func makeDisc(slot int, owner string) Disc {
	keys := []string{"hp", "attack", "defense", "hp_bonus", "hp_bonus", "hp_bonus"}
	vals := []float64{2200, 316, 184, .3, .3, .3}
	return Disc{Set: "极地重金属", Slot: slot, Level: 15, Main: Stats{keys[slot-1]: vals[slot-1]}, Sub: Stats{}, Owner: owner}
}
func closeTo(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-7 {
		t.Fatalf("got %.10f want %.10f", got, want)
	}
}
func TestEquippedBaselineOwnershipAndWeights(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	saveAgent(t, s, "甲")
	saveAgent(t, s, "乙")
	var baseIDs [6]string
	for n := 1; n <= 6; n++ {
		d, e := s.Store.SaveDisc(ctx, DiscInput{Disc: makeDisc(n, "甲")})
		if e != nil {
			t.Fatal(e)
		}
		baseIDs[n-1] = d.ID
	}
	strong := makeDisc(6, "乙")
	strong.Sub = Stats{"attack": 190}
	taken, err := s.Store.SaveDisc(ctx, DiscInput{Disc: strong})
	if err != nil {
		t.Fatal(err)
	}
	loose := makeDisc(6, "")
	loose.Set = "候选"
	loose.Sub = Stats{"attack": 19}
	free, err := s.Store.SaveDisc(ctx, DiscInput{Disc: loose})
	if err != nil {
		t.Fatal(err)
	}
	in := AnalysisInput{Agent: "甲"}
	base, err := s.Analyze(ctx, in, false)
	if err != nil {
		t.Fatal(err)
	}
	if base.Baseline.Slots != baseIDs {
		t.Fatal("baseline lost equipment")
	}
	for _, g := range base.Rolls {
		if g.Key == "critical_rate" {
			closeTo(t, g.GainPct, (2.0/1.99-1)*100)
		}
	}
	for _, w := range []Weights{{Agent: "甲", Shares: map[string]float64{"basic": .2, "other": .8}, Reason: "估算", Source: "agent"}, {Agent: "甲", Shares: map[string]float64{"basic": .6, "other": .4}, Reason: "循环", Source: "user"}, {Agent: "甲", Shares: map[string]float64{"basic": .9, "other": .1}, Reason: "新估算", Source: "agent"}} {
		if _, err = s.Store.SaveWeights(ctx, w); err != nil {
			t.Fatal(err)
		}
	}
	r, err := s.Analyze(ctx, in, true)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, r.Baseline.Score/base.Baseline.Score, 1.12)
	if r.Weights.Source != "user" || r.Alternative.Slots[5] != free.ID || r.Excluded != 1 {
		t.Fatalf("wrong protected optimum: %+v", r)
	}
	in.Candidate = taken.ID
	if _, err = s.Analyze(ctx, in, false); err == nil {
		t.Fatal("compared occupied disc")
	}
	in.IncludeOccupied = true
	unlocked, err := s.Analyze(ctx, in, true)
	if err != nil || unlocked.Alternative.Slots[5] != taken.ID {
		t.Fatalf("opt in: %v %+v", err, unlocked.Alternative)
	}
	snapshot, _ := s.Workspace(ctx)
	for _, d := range snapshot.Discs {
		if d.ID == taken.ID && d.Owner != "乙" {
			t.Fatal("simulation mutated ownership")
		}
	}
	if _, err = s.Store.SaveWeights(ctx, Weights{Agent: "甲", Shares: map[string]float64{"basic": .5}, Source: "user", Reason: "invalid"}); err == nil {
		t.Fatal("accepted incomplete weights")
	}
}
func TestRosterReconcileAtomicAndCalibrate(t *testing.T) {
	s := testLab(t)
	rev := seedTestLogin(t, s)
	ctx := context.Background()
	a := Member{Agent: Agent{Name: "甲", GameID: 1}, Base: Stats{"attack": 1000}, Final: Stats{"attack": 1400, "critical_rate": .5}, Discs: []Disc{makeDisc(2, "")}}
	b := Member{Agent: Agent{Name: "乙", GameID: 2}, Discs: []Disc{makeDisc(2, "")}}
	if _, err := s.importRoster(ctx, Roster{"123", []Member{a, b}}, rev); err != nil {
		t.Fatal(err)
	}
	ws, err := s.Workspace(ctx)
	if err != nil || len(ws.Discs) != 2 || ws.Discs[0].ID == ws.Discs[1].ID {
		t.Fatal("identical physical copies merged", err)
	}
	ids := map[string]string{}
	for _, d := range ws.Discs {
		ids[d.Owner] = d.ID
	}
	a.Discs = []Disc{makeDisc(2, "")}
	b.Discs = nil
	if _, err = s.importRoster(ctx, Roster{"123", []Member{b, a}}, rev); err != nil {
		t.Fatal(err)
	}
	ws, _ = s.Workspace(ctx)
	for _, d := range ws.Discs {
		if d.Owner == "甲" && d.ID != ids["甲"] {
			t.Fatal("identity reassigned")
		}
		if d.ID == ids["乙"] && !d.Unverified {
			t.Fatal("unseen item treated as free")
		}
	}
	base, err := s.Analyze(ctx, AnalysisInput{Agent: "甲"}, false)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, base.Baseline.Panel.Attack, 1400)
	bad := makeDisc(2, "")
	bad.Slot = 8
	_, err = s.importRoster(ctx, Roster{"123", []Member{{Agent: a.Agent, Discs: []Disc{bad}}}}, rev)
	if err == nil {
		t.Fatal("accepted malformed snapshot")
	}
	after, _ := s.Workspace(ctx)
	if !reflect.DeepEqual(after.Discs, ws.Discs) {
		t.Fatal("partial roster commit")
	}
}
func TestRealScreenshots(t *testing.T) {
	s := testLab(t)
	py := filepath.Join("..", "..", ".venv", "Scripts", "python.exe")
	if _, err := os.Stat(py); err != nil {
		py = filepath.Join("..", "..", ".venv", "bin", "python")
		if _, err = os.Stat(py); err != nil {
			t.Skip("install project OCR dependencies for fixture test")
		}
	}
	s.python = py
	batch := visionBatch{service: s}
	defer batch.close()
	for i, test := range []struct {
		name, set  string
		slot       int
		main, sub  Stats
		unverified bool
	}{
		{"drivers/Snipaste_2025-01-18_04-25-22.png", "河豚电音", 1, Stats{"hp": 2200}, Stats{"critical_damage": .096, "attack": 38, "critical_rate": .048, "attack_bonus": .09}, false},
		{"drivers/Snipaste_2025-01-18_00-24-52.png", "极地重金属", 2, Stats{"attack": 316}, Stats{"penetration": 27, "critical_damage": .144, "anomaly_proficiency": 9, "critical_rate": .024}, true},
		{"ellen_joe/Snipaste_2025-08-05_03-44-31.png", "啄木鸟电音", 1, Stats{"hp": 2200}, Stats{"hp_bonus": .09, "critical_damage": .096, "critical_rate": .048, "attack_bonus": .03}, false},
		{"yixuan_pic/1/Snipaste_2025-06-07_18-41-17.png", "云岿如我", 1, Stats{"hp": 2200}, Stats{"penetration": 9, "hp_bonus": .09, "critical_rate": .072, "attack_bonus": .03}, false},
	} {
		b, err := os.ReadFile(filepath.Join("..", "..", "test", test.name))
		if err != nil {
			t.Fatal(err)
		}
		img, err := imageInfo(b)
		if err != nil {
			t.Fatal(err)
		}
		call := batch.call
		if i == 0 {
			call = s.helper
		}
		r, err := s.scanImage(context.Background(), call, img, "", false, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if r.Status != "saved" || r.Disc == nil || r.Disc.Set != test.set || r.Disc.Slot != test.slot || !reflect.DeepEqual(r.Disc.Main, test.main) || !reflect.DeepEqual(r.Disc.Sub, test.sub) || r.Disc.Unverified != test.unverified {
			t.Fatalf("fixture %s: %+v disc=%+v", test.name, r, r.Disc)
		}
		again, err := s.Scan(context.Background(), ScanInput{Image: r.Image})
		if err != nil || !again.cached || again.Disc.ID != r.Disc.ID {
			t.Fatal("duplicate scan", err)
		}
	}
}
func TestLegacyMigrationIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE driver_cache(id TEXT,data TEXT); INSERT INTO driver_cache VALUES('abc','name: 折枝剑歌
position: 2
main: {attack: 316}
sub: {critical_rate: 0.024}'); CREATE TABLE driver_fuzz(id INTEGER,fuzz_param TEXT,fuzz_result TEXT,timestamp TEXT);INSERT INTO driver_fuzz VALUES(1,'name: 测试','output: 2','2025-01-01')`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		ds, err := scanDiscs(context.Background(), s.db, "")
		if err != nil || len(ds) != 1 || ds[0].ID != "abc" {
			t.Fatal(ds, err)
		}
		r, err := s.Report(context.Background(), "legacy-1")
		if err != nil || r.LegacyResult != "output: 2" {
			t.Fatal(r, err)
		}
		s.Close()
	}
}

func TestChangingSetRulePreservesRecordedPanel(t *testing.T) {
	s := testLab(t)
	rev := seedTestLogin(t, s)
	ctx := context.Background()
	m := Member{Agent: Agent{Name: "战绩角色", GameID: 77}, Base: Stats{"attack": 1000}, Final: Stats{"attack": 1516, "critical_rate": .5}}
	m.Discs = []Disc{makeDisc(1, ""), makeDisc(2, ""), makeDisc(3, ""), makeDisc(4, "")}
	for i := range m.Discs {
		m.Discs[i].Set = "新套装"
	}
	if _, err := s.importRoster(ctx, Roster{"123", []Member{m}}, rev); err != nil {
		t.Fatal(err)
	}
	w := Weights{Agent: m.Agent.Name, Source: "agent", Reason: "测试循环", Shares: map[string]float64{"basic": .6, "other": .4}}
	if _, err := s.Store.SaveWeights(ctx, w); err != nil {
		t.Fatal(err)
	}
	before, err := s.Analyze(ctx, AnalysisInput{Agent: m.Agent.Name}, false)
	if err != nil {
		t.Fatal(err)
	}
	rule := SetRule{Set: "新套装", TwoPiece: &models.AgentAttribute{AttackBonus: .10}, Scoped: []models.ScopedBonus{{Pieces: 4, Moves: []string{"basic"}, Bonus: .20}}, Source: "agent", Reason: "套装说明"}
	if _, err = s.SaveRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	after, err := s.Analyze(ctx, AnalysisInput{Agent: m.Agent.Name}, false)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, after.Baseline.Panel.Attack, 1516)
	closeTo(t, after.Baseline.Score/before.Baseline.Score, 1.12)
	rule.Source = "user"
	rule.Scoped[0].Bonus = .1
	if _, err = s.SaveRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	manual, err := s.Analyze(ctx, AnalysisInput{Agent: m.Agent.Name}, false)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, manual.Baseline.Score/before.Baseline.Score, 1.06)
}
