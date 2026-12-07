package lab

import (
	"context"
	"testing"
	"time"
)

func TestProfileIsolationAndRestore(t *testing.T) {
	ctx := context.Background()
	root := testLab(t)
	seedTestLogin(t, root)
	saveAgent(t, root, "原档案")
	root.account.approved = "synthetic"
	p, err := OpenProfiles(root)
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.Select(ctx, root, "", "小号", true)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := p.Active()
	if s == root || root.account.approved != "" {
		t.Fatal("profile switch retained verification")
	}
	state, err := s.Workspace(ctx)
	if err != nil || state.Account.Connected || len(state.Agents) != 0 {
		t.Fatal("inventory not isolated")
	}
	if release, err := p.Use(root); err == nil {
		release()
		t.Fatal("stale profile request accepted")
	}
	seedTestLogin(t, s)
	saveAgent(t, s, "独立档案")
	p.Close()
	// A fresh service finds the last selected inventory and its own login.
	p, err = OpenProfiles(NewService(root.Store, root.Catalog, ""))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	s, id := p.Active()
	state, err = s.Workspace(ctx)
	if err != nil || id != second.ID || !state.Account.Connected || len(state.Agents) != 1 || state.Agents[0].Name != "独立档案" {
		t.Fatal("restore saved inventory")
	}
	if _, err = s.ForgetLogin(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = p.Select(ctx, s, "local", "", false); err != nil {
		t.Fatal(err)
	}
	first, _ := p.Active()
	state, err = first.Workspace(ctx)
	if err != nil || !state.Account.Connected || len(state.Agents) != 1 || state.Agents[0].Name != "原档案" {
		t.Fatal("logout affected another account")
	}
}

func TestProfileRefusesDifferentLoginAfterLogout(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	seedTestLogin(t, s)
	l, err := s.Store.loadLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	l.Cookies["ltuid_v2"] = loginCookie{Value: "100"}
	if err = s.Store.saveLogin(ctx, l); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ForgetLogin(ctx); err != nil {
		t.Fatal(err)
	}
	l.Cookies["ltuid_v2"] = loginCookie{Value: "200"}
	if err = s.Store.saveLogin(ctx, l); err == nil {
		t.Fatal("replacement identity wrote to bound inventory")
	}
	restored, err := s.Store.loadLogin(ctx)
	if err != nil || restored.values(time.Now()) != nil {
		t.Fatal("rejected login was saved")
	}
}

func TestInventoryCombinedFilters(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	saveAgent(t, s, "甲")
	saveAgent(t, s, "乙")
	for i, owner := range []string{"甲", "乙", "", ""} {
		d := makeDisc(1, owner)
		d.Rarity = "S"
		d.Sub = Stats{"critical_rate": .048}
		d.Unverified = i == 3
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: d, Distinct: true}); err != nil {
			t.Fatal(err)
		}
	}
	lvl := 15
	f := DiscFilter{Set: "极地重金属", Slot: 1, Rarity: "S", Main: "hp", Sub: "critical_rate", MinLevel: &lvl, MaxLevel: &lvl, Agent: "甲", Limit: 1}
	p, err := s.Store.DiscPage(ctx, f)
	if err != nil || p.Total != 2 || len(p.Discs) != 1 {
		t.Fatal("availability and intersection")
	}
	f.Offset = 1
	next, err := s.Store.ListDiscs(ctx, f)
	if err != nil || len(next) != 1 || next[0].ID == p.Discs[0].ID {
		t.Fatal("pagination")
	}
	f.Offset = 0
	f.Status = "equipped"
	p, err = s.Store.DiscPage(ctx, f)
	if err != nil || p.Total != 1 || p.Discs[0].Owner != "甲" {
		t.Fatal("equipped filter")
	}
	f.Main = "defense"
	p, err = s.Store.DiscPage(ctx, f)
	if err != nil || p.Total != 0 {
		t.Fatal("main attribute filter")
	}
	f = DiscFilter{Status: "unverified"}
	p, err = s.Store.DiscPage(ctx, f)
	if err != nil || p.Total != 1 || !p.Discs[0].Unverified {
		t.Fatal("unverified filter")
	}
}
