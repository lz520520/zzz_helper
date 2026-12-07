package lab

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type RosterProgress struct {
	Audit     *RosterAudit `json:"audit,omitempty"`
	Stage     string       `json:"stage"`
	Completed int          `json:"completed"`
	Total     int          `json:"total"`
	Current   string       `json:"current,omitempty"`
	Discs     int          `json:"discs,omitempty"`
	Message   string       `json:"message,omitempty"`
}

// Only counts of successful record reads, grant attachments and explicit
// upstream verification requests are exposed. No request or response bodies.
type RosterAudit struct {
	ListRead    bool `json:"listRead"`
	DetailReads int  `json:"detailReads"`
	GrantReads  int  `json:"grantReads"`
	Challenges  int  `json:"challenges"`
	LastCode    int  `json:"lastCode"`
}

func (s *Service) RosterStatus() RosterProgress {
	s.account.mu.Lock()
	defer s.account.mu.Unlock()
	return s.account.progress
}

func (s *Service) setRosterProgress(p RosterProgress) {
	s.account.mu.Lock()
	s.account.progress = p
	s.account.mu.Unlock()
}

// os/exec can split or combine worker lines in a single Write.
type progressWriter struct {
	line    bytes.Buffer
	publish func(RosterProgress)
}

func (w *progressWriter) Write(data []byte) (int, error) {
	n := len(data)
	for len(data) > 0 {
		line, rest, end := bytes.Cut(data, []byte{'\n'})
		if w.line.Len()+len(line) <= 8192 {
			w.line.Write(line)
		}
		if end {
			var p RosterProgress
			if json.Unmarshal(w.line.Bytes(), &p) == nil && (p.Stage == "account" || p.Stage == "list" || p.Stage == "details") && p.Completed >= 0 && p.Completed <= p.Total {
				w.publish(p)
			}
			w.line.Reset()
		}
		data = rest
	}
	return n, nil
}

type RosterAction struct {
	Kind      string `json:"kind"`
	Code      int    `json:"code"`
	Stage     string `json:"stage"`
	Message   string `json:"message"`
	ID        string `json:"id,omitempty"`
	CaptchaID string `json:"captchaId,omitempty"`
	RiskType  string `json:"riskType,omitempty"`
}

type RosterProof struct {
	ID     string `json:"id"`
	Lot    string `json:"lot_number"`
	Output string `json:"captcha_output"`
	Pass   string `json:"pass_token"`
	Time   string `json:"gen_time"`
}

type RosterSyncInput struct {
	UID   string       `json:"uid,omitempty"`
	Renew bool         `json:"renew,omitempty" jsonschema:"request a fresh interactive challenge"`
	Proof *RosterProof `json:"proof,omitempty" jsonschema:"result of the account holder completing the official widget in the web UI"`
}

type RosterSyncResult struct {
	*SyncSummary
	Status string        `json:"status"`
	Action *RosterAction `json:"action,omitempty"`
}

type pendingRoster struct {
	audit            RosterAudit
	action           RosterAction
	uid, path, trace string
	progress         json.RawMessage
	expires          time.Time
}

func (p *pendingRoster) active(at time.Time) bool {
	return p.action.Kind != "captcha" || at.Before(p.expires)
}

func checkpointUID(progress json.RawMessage, requested string) string {
	var record struct {
		UID string `json:"uid"`
	}
	if json.Unmarshal(progress, &record) == nil && record.UID != "" {
		return record.UID
	}
	return requested
}

func (a *accountSession) setPending(p *pendingRoster) {
	a.mu.Lock()
	a.pending = p
	a.mu.Unlock()
}

func (s *Service) Sync(ctx context.Context, in RosterSyncInput) (RosterSyncResult, error) {
	return s.syncRoster(ctx, in, s.helper)
}

func (s *Service) syncRoster(ctx context.Context, in RosterSyncInput, worker func(context.Context, string, any, any) error) (res RosterSyncResult, syncErr error) {
	a := &s.account
	if !a.syncMu.TryLock() {
		return RosterSyncResult{}, fmt.Errorf("角色战绩正在同步")
	}
	defer a.syncMu.Unlock()
	var audit RosterAudit
	p0 := RosterProgress{Stage: "starting"}
	if (in.Proof != nil || a.pending != nil) && !in.Renew {
		p0 = s.RosterStatus()
		p0.Stage, p0.Message = "starting", ""
	}
	s.setRosterProgress(p0)
	defer func() {
		state := s.RosterStatus()
		switch {
		case syncErr != nil:
			state.Stage, state.Message = "error", syncErr.Error()
		case res.Action != nil:
			state.Stage, state.Message = "verification", res.Action.Stage
		case res.SyncSummary != nil:
			state = RosterProgress{Stage: "done", Completed: res.Agents, Total: res.Agents, Discs: res.Discs}
		}
		state.Audit = &audit
		s.setRosterProgress(state)
	}()
	login, err := s.Store.loadLogin(ctx)
	if err != nil {
		return RosterSyncResult{}, err
	}
	if login == nil {
		return RosterSyncResult{}, fmt.Errorf("请先用米游社 App 扫码登录")
	}
	cookies := login.values(time.Now())
	if cookies == nil {
		return RosterSyncResult{}, s.expireLogin(ctx, login.Revision)
	}
	if a.revision != login.Revision {
		a.mu.Lock()
		a.revision, a.approved, a.approvedUID, a.pending = login.Revision, "", "", nil
		a.mu.Unlock()
	}
	call := func(input, out any) error {
		err := worker(ctx, "roster", input, out)
		if errors.Is(err, errLoginExpired) {
			return s.expireLogin(ctx, login.Revision)
		}
		return err
	}
	uid := strings.TrimSpace(in.UID)
	p := a.pending
	if p != nil && (uid == "" || uid == p.uid) {
		uid = p.uid
		audit = p.audit
	} else if p != nil && in.Proof == nil {
		a.setPending(nil)
		p = nil
	}
	args := map[string]any{"uid": uid, "cookies": cookies, "device": login.Device}
	if proof := in.Proof; proof != nil {
		if in.Renew || p == nil || !p.active(time.Now()) || p.action.Kind != "captcha" || proof.ID != p.action.ID || uid != p.uid {
			return RosterSyncResult{}, fmt.Errorf("验证已失效或登录会话已切换，请刷新战绩获取当前验证")
		}
		for _, field := range []string{proof.Lot, proof.Output, proof.Pass, proof.Time} {
			if field == "" || len(field) > 32768 {
				return RosterSyncResult{}, fmt.Errorf("本人验证结果不完整，请重新打开验证")
			}
		}
		// The provider consumes each proof once. Keep the issued path and trace server-side.
		a.setPending(&pendingRoster{uid: p.uid, progress: p.progress, audit: audit})
		verify := map[string]any{"cookies": cookies, "device": login.Device, "path": p.path, "trace": p.trace,
			"proof": map[string]string{"lot_number": proof.Lot, "captcha_output": proof.Output, "pass_token": proof.Pass, "gen_time": proof.Time}}
		var receipt struct {
			Approved string `json:"approved"`
		}
		if err := call(verify, &receipt); err != nil {
			return RosterSyncResult{}, err
		}
		if receipt.Approved == "" {
			return RosterSyncResult{}, fmt.Errorf("米游社未确认验证，请刷新战绩")
		}
		a.approved = receipt.Approved
		a.approvedUID = p.uid
		uid = p.uid
		args["uid"], args["progress"] = uid, p.progress
	} else if p != nil && uid == p.uid {
		if p.action.Kind == "captcha" && p.active(time.Now()) && !in.Renew {
			return RosterSyncResult{Status: "action_required", Action: &p.action}, nil
		}
		// Recheck only the blocked read to issue a fresh challenge.
		args["progress"] = p.progress
	}
	if p != nil {
		a.setPending(&pendingRoster{uid: uid, progress: p.progress, audit: audit})
	}
	args["approved"] = a.approved
	args["approvedUID"] = a.approvedUID
	var reply struct {
		Roster
		Action     *RosterAction   `json:"action"`
		Path       string          `json:"path"`
		Trace      string          `json:"trace"`
		Progress   json.RawMessage `json:"progress"`
		Audit      RosterAudit     `json:"audit"`
		RetryError string          `json:"retryError"`
	}
	if err := call(args, &reply); err != nil {
		return RosterSyncResult{}, err
	}
	audit.ListRead = audit.ListRead || reply.Audit.ListRead
	audit.DetailReads += reply.Audit.DetailReads
	audit.GrantReads += reply.Audit.GrantReads
	uid = checkpointUID(reply.Progress, uid)
	if reply.RetryError != "" {
		a.setPending(&pendingRoster{uid: uid, progress: reply.Progress, audit: audit})
		return RosterSyncResult{}, errors.New(reply.RetryError)
	}
	if action := reply.Action; action != nil {
		a.approved, a.approvedUID = "", ""
		audit.LastCode = action.Code
		if action.Code == 10035 {
			audit.Challenges++
		}
		if action.Kind == "captcha" {
			action.ID = uuid.NewString()
		}
		a.setPending(&pendingRoster{action: *action, uid: uid, path: reply.Path, trace: reply.Trace,
			progress: reply.Progress, audit: audit, expires: time.Now().Add(10 * time.Minute)})
		return RosterSyncResult{Status: "action_required", Action: action}, nil
	}
	s.setRosterProgress(RosterProgress{Stage: "saving", Completed: len(reply.Members), Total: len(reply.Members)})
	result, err := s.importRoster(ctx, reply.Roster, login.Revision)
	if err != nil {
		return RosterSyncResult{}, err
	}
	a.setPending(nil)
	audit.LastCode = 0
	return RosterSyncResult{Status: "synced", SyncSummary: &result}, nil
}
