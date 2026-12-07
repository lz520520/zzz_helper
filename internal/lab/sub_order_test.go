package lab

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestRestoreArchivedOrderOnOpen(t *testing.T) {
	ctx := context.Background()
	s := testLab(t)
	saveAgent(t, s, "甲")
	d := makeDisc(1, "甲")
	d.Sub = Stats{"hp_bonus": .15, "defense": 15, "defense_bonus": .048, "critical_rate": .048}
	d.SubOrder.Roster = []string{"defense", "defense_bonus", "hp_bonus", "critical_rate"}
	d.Image = "archived-capture"
	// In the legacy OCR, a value above its label can occur within any row.
	original := Scan{Disc: &d, Image: d.Image, Text: "等级15/15\n主属性\n生命值\n2200\n副属性\n暴击率+1\n4.8%\n15%\n生命值+4\n防御力\n4.8%\n防御力\n15\n套装效果"}
	saved, err := s.persistObservation(ctx, Image{ID: d.Image, MIME: "image/png", Data: []byte{1}}, original, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	copy := d
	copy.Owner, copy.Image = "", ""
	other, err := s.Store.SaveDisc(ctx, DiscInput{Disc: copy, Distinct: true})
	if err != nil {
		t.Fatal(err)
	}
	path := s.Store.path
	s.Store.Close()
	want := []string{"critical_rate", "hp_bonus", "defense_bonus", "defense"}
	for range 2 {
		db, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		discs, err := scanDiscs(ctx, db.db, "")
		if err != nil || len(discs) != 2 {
			t.Fatal(err, discs)
		}
		for _, disc := range discs {
			if !slices.Equal(disc.SubOrder.Roster, d.SubOrder.Roster) || disc.fingerprint() != d.fingerprint() {
				t.Fatal("盘面或独立的战绩顺序改变", disc)
			}
			switch disc.ID {
			case saved.Disc.ID:
				if disc.Owner != "甲" || !slices.Equal(disc.SubOrder.Game, want) {
					t.Fatal("未恢复截图中的行序", disc)
				}
			case other.ID:
				if disc.Owner != "" || len(disc.SubOrder.Game) != 0 {
					t.Fatal("同数值副本误用了另一张的截图", disc)
				}
			default:
				t.Fatal("实例变更", disc.ID)
			}
		}
		r, err := db.Review(ctx, d.Image)
		if err != nil || r.Disc == nil || !slices.Equal(r.Disc.SubOrder.Game, want) || r.Text != original.Text {
			t.Fatal(err, r)
		}
		db.Close()
	}
}

func TestArchivedOrderRequiresMatchingEvidence(t *testing.T) {
	d := makeDisc(1, "")
	d.ID, d.Image = "disc", "image"
	d.Sub = Stats{"attack": 19, "critical_damage": .144}
	text := "盘面\n副属性\n14.4%\n暴击伤害+2\n攻击力\n19\n套装效果"
	for _, change := range []func(*Scan){
		func(r *Scan) { r.Text = strings.Replace(r.Text, "14.4%", "14.4", 1) },
		func(r *Scan) { r.Text = strings.Replace(r.Text, "19", "38", 1) },
		func(r *Scan) { r.Text = strings.Replace(r.Text, "攻击力\n19", "暴击伤害\n14.4%", 1) },
		func(r *Scan) { r.Text = strings.Replace(r.Text, "\n攻击力\n19", "", 1) },
		func(r *Scan) { r.Disc.ID = "other" },
		func(r *Scan) { r.Disc.Level = 12 },
		func(r *Scan) { r.Image = "other" },
		func(r *Scan) { r.OwnerAmbiguous = true },
		func(r *Scan) { r.Status = "review" },
	} {
		observed := d
		r := Scan{Disc: &observed, Text: text, Image: d.Image, Status: "saved"}
		change(&r)
		if order := archivedGameOrder(d, r); order != nil {
			t.Fatal("不完整或不属于该实例的顺序被采信", order)
		}
	}
}

func TestScannedSubstatOrderAcrossPasses(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	d := makeDisc(1, "")
	d.Set, d.Rarity = "荆棘玫瑰", "S"
	d.Sub = Stats{"critical_rate": .048, "defense_bonus": .048, "critical_damage": .144, "attack": 38}
	first := []string{"critical_rate", "defense_bonus", "critical_damage", "attack"}
	second := []string{"defense_bonus", "critical_rate", "critical_damage", "attack"}
	scan := func(order []string, frame string, seen map[string]bool) string {
		t.Helper()
		observed := d
		observed.Image, observed.SubOrder.Game = frame, order
		r, err := s.persistObservation(ctx, Image{ID: frame, MIME: "image/png", Data: []byte(frame)}, Scan{Image: frame, Disc: &observed}, seen, "")
		if err != nil || r.Status != "saved" || !slices.Equal(r.Disc.SubOrder.Game, order) {
			t.Fatalf("scan %s: %+v, %v", frame, r, err)
		}
		return r.Disc.ID
	}
	// Even separate partial scans must distinguish different visible orders.
	a := scan(first, "A", nil)
	b := scan(second, "B", nil)
	if a == b {
		t.Fatal("不同副词条顺序被合并")
	}
	seen := map[string]bool{}
	if scan(second, "new-B", seen) != b || scan(first, "new-A", seen) != a {
		t.Fatal("倒序重扫改变了实例 ID")
	}
	c := scan(first, "new-A", seen)
	if c == a || c == b {
		t.Fatal("同一轮的另一个同序格子丢失")
	}
	again := map[string]bool{}
	for _, order := range [][]string{first, first, second} {
		scan(order, "other-frame-"+order[0], again)
	}
	if len(again) != 3 || !again[a] || !again[b] || !again[c] {
		t.Fatal("同序副本重扫数量或 ID 集合发生变化")
	}
}

func TestCachedDiscLearnsSubstatOrderOnce(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	d := makeDisc(1, "")
	d.Sub = Stats{"critical_rate": .048, "attack": 38}
	img := Image{ID: "old-image", MIME: "image/png", Data: []byte{1}}
	d.Image = img.ID
	old, err := s.persistObservation(ctx, img, Scan{Image: img.ID, Disc: &d}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	order := []string{"critical_rate", "attack"}
	scope := ScanRangeInput{Sets: []string{d.Set}}
	reads := 0
	ocr := func(_ context.Context, op string, in, out any) error {
		if op != "ocr" || in.(map[string]any)["captureId"] != img.ID {
			t.Fatal(op)
		}
		reads++
		observed := d
		observed.SubOrder.Game = order
		*out.(*Scan) = Scan{Disc: &observed}
		return nil
	}
	for pass := range 2 {
		r, err := s.scanImage(ctx, ocr, img, "", false, nil, &scope, map[string]bool{})
		if err != nil || r.Disc.ID != old.Disc.ID || !slices.Equal(r.Disc.SubOrder.Game, order) || r.cached != (pass == 1) {
			t.Fatal(pass, err, r)
		}
	}
	discs, err := scanDiscs(ctx, s.Store.db, "")
	if err != nil || reads != 1 || len(discs) != 1 || !slices.Equal(discs[0].SubOrder.Game, order) {
		t.Fatal(err, reads, discs)
	}
}

func TestRosterSubstatOrderFollowsMovedDiscs(t *testing.T) {
	s, ctx := testLab(t), context.Background()
	revision := seedTestLogin(t, s)
	d := makeDisc(1, "")
	d.Rarity = "S"
	d.Sub = Stats{"attack": 38, "critical_rate": .048}
	a := []string{"attack", "critical_rate"}
	b := []string{"critical_rate", "attack"}
	sync := func(first, second []string) map[string]Disc {
		t.Helper()
		left, right := d, d
		left.SubOrder.Roster, right.SubOrder.Roster = first, second
		members := []Member{
			{Agent: Agent{Name: "甲", GameID: 1}, Discs: []Disc{left}},
			{Agent: Agent{Name: "乙", GameID: 2}, Discs: []Disc{right}},
		}
		if _, err := s.importRoster(ctx, Roster{"123", members}, revision); err != nil {
			t.Fatal(err)
		}
		discs, err := scanDiscs(ctx, s.Store.db, "")
		if err != nil || len(discs) != 2 {
			t.Fatal(err, discs)
		}
		return map[string]Disc{discs[0].Owner: discs[0], discs[1].Owner: discs[1]}
	}
	initial := sync(a, b)
	// The game's display and the roster can present this one disc differently.
	game := d
	game.Owner, game.SubOrder.Game = "甲", b
	saved, err := s.Store.SaveDisc(ctx, DiscInput{Disc: game})
	if err != nil || saved.ID != initial["甲"].ID || !slices.Equal(saved.SubOrder.Roster, a) {
		t.Fatal("跨来源顺序未分别保留", err, saved)
	}
	swapped := sync(b, a)
	if swapped["甲"].ID != initial["乙"].ID || swapped["乙"].ID != saved.ID || !slices.Equal(swapped["乙"].SubOrder.Game, b) {
		t.Fatal("换人后同数值不同序的盘未正确移动", swapped)
	}
}
