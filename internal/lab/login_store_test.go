package lab

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type passportTestTransport func(*http.Request) (*http.Response, error)

func seedTestLogin(t *testing.T, s *Service) string {
	t.Helper()
	l := &savedLogin{Revision: "test-login", Device: "login-device", Cookies: map[string]loginCookie{"ltoken_v2": {Value: "private-cookie"}}}
	if err := s.Store.saveLogin(context.Background(), l); err != nil {
		t.Fatal(err)
	}
	return l.Revision
}

func (f passportTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Each phase is a fresh OS process using the same inventory and user profile.
func TestLoginAcrossRestarts(t *testing.T) {
	phase := os.Getenv("ZZZ_TEST_LOGIN_PHASE")
	if phase == "" {
		dir := t.TempDir()
		for _, phase := range []string{"confirm", "restore", "forget", "offline"} {
			cmd := exec.Command(os.Args[0], "-test.run=^TestLoginAcrossRestarts$", "-test.count=1")
			cmd.Env = append(os.Environ(), "ZZZ_TEST_LOGIN_PHASE="+phase, "ZZZ_TEST_LOGIN_DIR="+dir)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", phase, err, out)
			}
		}
		return
	}

	dir := os.Getenv("ZZZ_TEST_LOGIN_DIR")
	db, err := Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.userConfigDir = filepath.Join(dir, "profile")
	c, err := LoadCatalog("")
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, c, "")
	ctx := context.Background()
	const token = "dummy-account-token-for-restart-test"
	deviceFile := filepath.Join(dir, "expected-device-hash")
	device := ""
	requests := 0
	http.DefaultTransport = passportTestTransport(func(r *http.Request) (*http.Response, error) {
		if phase != "confirm" || r.URL.Host != "passport-api.miyoushe.com" {
			return nil, errors.New("unexpected outbound request")
		}
		requests++
		resp := &http.Response{Header: make(http.Header), StatusCode: 200}
		switch r.URL.Path {
		case "/account/ma-cn-passport/web/createQRLogin":
			device = r.Header.Get("x-rpc-device_id")
			if device == "" {
				t.Fatal("missing QR device")
			}
			resp.Body = io.NopCloser(strings.NewReader(`{"retcode":0,"data":{"ticket":"only-this-process","url":"https://user.mihoyo.com/test"}}`))
		case "/account/ma-cn-passport/web/queryQRLoginStatus":
			if r.Header.Get("x-rpc-device_id") != device {
				t.Fatal("QR device changed")
			}
			resp.Body = io.NopCloser(strings.NewReader(`{"retcode":0,"data":{"status":"Confirmed"}}`))
			resp.Header.Add("Set-Cookie", "ltoken_v2="+token+"; Secure; HttpOnly")
			resp.Header.Add("Set-Cookie", "ltuid_v2=12345; Max-Age=86400")
		default:
			return nil, errors.New("unexpected passport path")
		}
		return resp, nil
	})

	switch phase {
	case "confirm":
		qr, err := s.Login(ctx, true)
		if err != nil || qr.Connected || qr.URL == "" {
			t.Fatal("QR start failed")
		}
		state, err := s.Login(ctx, false)
		if err != nil || !state.Connected || state.Status != "Confirmed" || requests != 2 {
			t.Fatal("QR confirmation failed")
		}
		if err = os.WriteFile(deviceFile, []byte(fmt.Sprintf("%x", sha256.Sum256([]byte(device)))), 0600); err != nil {
			t.Fatal(err)
		}
		var sealed []byte
		if err = db.db.QueryRow("SELECT sealed FROM lab_login WHERE id=1").Scan(&sealed); err != nil || len(sealed) == 0 || bytes.Contains(sealed, []byte(token)) {
			t.Fatal("expected protected data", err)
		}
		saveAgent(t, s, "保留的角色")
		if _, err := s.Store.SaveDisc(ctx, DiscInput{Disc: makeDisc(1, "保留的角色")}); err != nil {
			t.Fatal(err)
		}
	case "restore":
		state, err := s.Login(ctx, false)
		if err != nil || !state.Connected || state.Status != "Confirmed" || state.URL != "" {
			t.Fatal("restore failed")
		}
		ws, err := s.Workspace(ctx)
		if err != nil || !ws.Account.Connected {
			t.Fatal("workspace did not restore", err)
		}
		public, err := json.Marshal(ws)
		if err != nil || bytes.Contains(public, []byte(token)) {
			t.Fatal("credential exposed in workspace", err)
		}
		expected, err := os.ReadFile(deviceFile)
		if err != nil {
			t.Fatal(err)
		}
		done, err := s.syncRoster(ctx, RosterSyncInput{}, func(_ context.Context, _ string, in, out any) error {
			args := in.(map[string]any)
			values := args["cookies"].(map[string]string)
			if values["ltoken_v2"] != token || values["ltuid_v2"] != "12345" || fmt.Sprintf("%x", sha256.Sum256([]byte(args["device"].(string)))) != string(expected) {
				t.Fatal("session or paired device changed")
			}
			return json.Unmarshal([]byte(`{"uid":"12345","members":[{"agent":{"name":"同步的角色","gameId":8}}]}`), out)
		})
		if err != nil || done.Status != "synced" {
			t.Fatal("sync after restart failed", err)
		}
	case "forget":
		state, err := s.ForgetLogin(ctx)
		if err != nil || state.Connected {
			t.Fatal("forget failed", err)
		}
	case "offline":
		ws, err := s.Workspace(ctx)
		if err != nil || ws.Account.Connected || ws.Account.SyncAction != nil || len(ws.Agents) != 2 || len(ws.Discs) != 1 {
			t.Fatal("forget did not survive restart or inventory lost", err)
		}
	}
}

func TestLoginInvalidation(t *testing.T) {
	s := testLab(t)
	ctx := context.Background()
	at := time.Now()
	cookies := []*http.Cookie{
		{Name: "ltoken_v2", Value: "test", MaxAge: 60},
		{Name: "ltuid_v2", Value: "id"},
		{Name: "removed", Value: "old", Expires: time.Unix(0, 0)},
	}
	l, err := confirmedLogin("test-device", cookies, at)
	if err != nil || l.values(at)["removed"] != "" || l.values(at.Add(time.Minute)) != nil {
		t.Fatal("upstream expiry not respected", err)
	}
	if err = s.Store.saveLogin(ctx, l); err != nil {
		t.Fatal(err)
	}
	fail := func(context.Context, string, any, any) error { return fmt.Errorf("network interrupted") }
	if _, err = s.syncRoster(ctx, RosterSyncInput{}, fail); err == nil || !s.accountState(ctx).Connected {
		t.Fatal("temporary error invalidated login")
	}
	old := l.Revision
	l.Revision = "replacement"
	if err = s.Store.saveLogin(ctx, l); err != nil {
		t.Fatal(err)
	}
	if err = s.expireLogin(ctx, old); err == nil || !s.accountState(ctx).Connected {
		t.Fatal("stale response removed replacement login")
	}
	reject := func(context.Context, string, any, any) error { return errLoginExpired }
	if _, err = s.syncRoster(ctx, RosterSyncInput{}, reject); !errors.Is(err, errLoginExpired) {
		t.Fatal(err)
	}
	if state := s.accountState(ctx); state.Connected || state.Notice == "" {
		t.Fatal("expired login still usable")
	}
	if _, err = s.Store.db.Exec("INSERT INTO lab_login VALUES(1,'broken',x'1234')"); err != nil {
		t.Fatal(err)
	}
	if w, err := s.Workspace(ctx); err != nil || w.Account.Connected || w.Account.Notice == "" {
		t.Fatal("unreadable credential blocked offline inventory", err)
	}
}
