package lab

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRosterChallengeLifecycle(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	seedTestLogin(t, s)
	calls := 0
	worker := func(_ context.Context, _ string, input, out any) error {
		calls++
		args := input.(map[string]any)
		if args["device"] != "login-device" {
			t.Fatal("login device changed")
		}
		switch calls {
		case 1:
			return json.Unmarshal([]byte(`{"action":{"kind":"captcha","code":10035,"stage":"读取代理人详情","captchaId":"site"},"progress":{"uid":"123","ids":[8],"members":[]},"path":"official-path","trace":"private-trace"}`), out)
		case 2:
			if args["path"] != "official-path" || args["trace"] != "private-trace" {
				t.Fatal("challenge context lost")
			}
			return json.Unmarshal([]byte(`{"approved":"provider-receipt"}`), out)
		case 3:
			if args["approved"] != "provider-receipt" || args["uid"] != "123" || args["progress"] == nil {
				t.Fatal("resume context lost")
			}
			return json.Unmarshal([]byte(`{"uid":"123","members":[{"agent":{"name":"测试代理人","gameId":8},"discs":[]}]}`), out)
		default:
			t.Fatal("unnecessary upstream request")
			return nil
		}
	}
	request := RosterSyncInput{UID: "123"}
	first, err := s.syncRoster(ctx, request, worker)
	if err != nil || first.Status != "action_required" || first.Action == nil || first.Action.ID == "" {
		t.Fatal("initial verification failed")
	}
	w, err := s.Workspace(ctx)
	if err != nil || len(w.Agents) != 0 || w.Account.SyncAction.ID != first.Action.ID {
		t.Fatal("partial write or missing action", err)
	}
	public, err := json.Marshal(w.Account)
	if err != nil || strings.Contains(string(public), "private") || strings.Contains(string(public), "progress") {
		t.Fatalf("private data leaked: %v", err)
	}
	again, err := s.syncRoster(ctx, request, worker)
	if err != nil || again.Action.ID != first.Action.ID || calls != 1 {
		t.Fatal("challenge unexpectedly renewed")
	}
	proof := &RosterProof{ID: "wrong-id", Lot: "lot", Pass: "pass", Output: "output", Time: "12"}
	if _, err := s.syncRoster(ctx, RosterSyncInput{Proof: proof}, worker); err == nil || calls != 1 {
		t.Fatal("stale proof accepted")
	}
	proof.ID = first.Action.ID
	result, err := s.syncRoster(ctx, RosterSyncInput{Proof: proof}, worker)
	if err != nil || result.Status != "synced" || result.SyncSummary == nil || result.Agents != 1 {
		t.Fatal("completion after verification failed")
	}
	if s.accountState(ctx).SyncAction != nil {
		t.Fatal("completed challenge still shown")
	}
	if _, err := s.syncRoster(ctx, RosterSyncInput{Proof: proof}, worker); err == nil || calls != 3 {
		t.Fatal("proof reused")
	}
	s.account.setPending(&pendingRoster{action: *first.Action, expires: time.Now().Add(-time.Minute)})
	if s.accountState(ctx).SyncAction != nil {
		t.Fatal("expired challenge visible")
	}
	if _, err := s.syncRoster(ctx, RosterSyncInput{Proof: proof}, worker); err == nil || calls != 3 {
		t.Fatal("expired proof submitted")
	}
}

func TestInterruptedProofKeepsCheckpointAndLogin(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	seedTestLogin(t, s)
	stage := 0
	worker := func(_ context.Context, _ string, input, out any) error {
		stage++
		args := input.(map[string]any)
		switch stage {
		case 1, 3:
			if stage == 3 && (args["proof"] != nil || args["progress"] == nil) {
				t.Fatal("replayed proof or restarted inventory")
			}
			return json.Unmarshal([]byte(`{"action":{"kind":"captcha","code":10035},"progress":{"uid":"123","ids":[1,2],"members":[{}]}}`), out)
		case 2:
			return errors.New("network")
		case 4:
			return json.Unmarshal([]byte(`{"approved":"synthetic"}`), out)
		case 5:
			if args["approved"] != "synthetic" || args["approvedUID"] != "123" || args["progress"] == nil {
				t.Fatal("missing scoped approval")
			}
			return json.Unmarshal([]byte(`{"retryError":"network","progress":{"uid":"123","ids":[1,2],"members":[{}]}}`), out)
		case 6:
			if args["approved"] != "synthetic" || args["progress"] == nil {
				t.Fatal("transient error lost session or position")
			}
			return json.Unmarshal([]byte(`{"action":{"kind":"captcha","code":10035},"progress":{"uid":"123","ids":[1,2],"members":[{}]}}`), out)
		}
		t.Fatal("extra upstream request")
		return nil
	}
	first, err := s.syncRoster(ctx, RosterSyncInput{}, worker)
	if err != nil || first.Action == nil {
		t.Fatal("initial challenge")
	}
	proof := &RosterProof{ID: first.Action.ID, Lot: "test", Output: "test", Pass: "test", Time: "test"}
	if _, err = s.syncRoster(ctx, RosterSyncInput{Proof: proof}, worker); err == nil {
		t.Fatal("failed verification accepted")
	}
	if _, err = s.syncRoster(ctx, RosterSyncInput{Proof: proof}, worker); err == nil || stage != 2 {
		t.Fatal("one-time proof replay")
	}
	r, err := s.syncRoster(ctx, RosterSyncInput{UID: "123"}, worker)
	if err != nil || r.Action == nil {
		t.Fatal("renew after interrupted proof")
	}
	proof.ID = r.Action.ID
	if _, err = s.syncRoster(ctx, RosterSyncInput{Proof: proof}, worker); err == nil {
		t.Fatal("transient error hidden")
	}
	r, err = s.syncRoster(ctx, RosterSyncInput{}, worker)
	if err != nil || r.Action == nil || s.account.approved != "" || !s.accountState(ctx).Connected {
		t.Fatal("reissued verification invalidated login or retained grant")
	}
	if _, err = s.syncRoster(ctx, RosterSyncInput{UID: "123"}, worker); err != nil || stage != 6 {
		t.Fatal("duplicate challenge")
	}
	restored := NewService(s.Store, s.Catalog, s.python)
	if !restored.accountState(ctx).Connected || restored.account.approved != "" || restored.account.pending != nil {
		t.Fatal("restart credential scope")
	}
}
