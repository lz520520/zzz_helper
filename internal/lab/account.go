package lab

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"zzz_helper/modules/zzz/models"
)

type AccountState struct {
	Identity   AccountIdentity `json:"identity"`
	LastSync   SyncSummary     `json:"lastSync"`
	Progress   RosterProgress  `json:"syncStatus"`
	Connected  bool            `json:"connected"`
	Status     string          `json:"status,omitempty"`
	URL        string          `json:"url,omitempty"`
	SyncAction *RosterAction   `json:"syncAction,omitempty"`
	Notice     string          `json:"notice,omitempty"`
}

func (a *accountSession) clearSession() {
	a.revision, a.approved, a.approvedUID, a.pending = "", "", "", nil
	a.progress = RosterProgress{}
	a.status, a.qrDevice, a.ticket, a.url = "", "", "", ""
}

type accountSession struct {
	syncMu                                  sync.Mutex
	mu                                      sync.Mutex
	revision, qrDevice, ticket, status, url string
	expires                                 time.Time
	approved, approvedUID                   string
	pending                                 *pendingRoster
	progress                                RosterProgress
}

func (s *Service) accountState(ctx context.Context) AccountState {
	a := &s.account
	a.mu.Lock()
	defer a.mu.Unlock()
	return s.accountStateLocked(ctx)
}

func (s *Service) accountStateLocked(ctx context.Context) AccountState {
	a := &s.account
	if a.ticket != "" && time.Now().After(a.expires) {
		a.ticket = ""
		a.url = ""
		a.status = "Expired"
	}
	state := AccountState{Status: a.status, URL: a.url, Progress: a.progress}
	state.Identity, _ = readMeta[AccountIdentity](ctx, s.Store.db, "identity")
	state.LastSync, _ = readMeta[SyncSummary](ctx, s.Store.db, "roster")
	login, err := s.Store.loadLogin(ctx)
	if err != nil {
		state.Notice = err.Error()
		return state
	}
	state.Connected = login.values(time.Now()) != nil
	if state.Identity.ID == "" {
		state.Identity.ID = login.accountID()
	}
	if !state.Connected {
		if login != nil || a.status == "LoginExpired" {
			state.Notice = "米游社登录已失效，请重新扫码。"
		}
		if state.Status == "Confirmed" {
			state.Status = ""
		}
		return state
	}
	if state.Status == "" || state.Status == "LoginExpired" {
		state.Status = "Confirmed"
	}
	if a.revision == login.Revision && a.pending != nil && a.pending.action.Kind != "" && a.pending.active(time.Now()) {
		state.SyncAction = &a.pending.action
	}
	return state
}

func (s *Service) ForgetLogin(ctx context.Context) (AccountState, error) {
	a := &s.account
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := s.Store.db.ExecContext(ctx, "DELETE FROM lab_login WHERE id=1"); err != nil {
		return AccountState{}, fmt.Errorf("清除本机登录失败：%w", err)
	}
	a.clearSession()
	return AccountState{}, nil
}

func (s *Service) Login(ctx context.Context, start bool) (AccountState, error) {
	a := &s.account
	// A confirmed account and its device must remain paired through import.
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	if !start && a.ticket == "" {
		return s.accountStateLocked(ctx), nil
	}
	route := "queryQRLoginStatus"
	payload := map[string]string{"ticket": a.ticket}
	device := a.qrDevice
	if start {
		route = "createQRLogin"
		payload = nil
		device = uuid.NewString()
	} else if time.Now().After(a.expires) {
		a.ticket = ""
		a.url = ""
		a.status = "Expired"
		return s.accountStateLocked(ctx), nil
	}
	var body io.Reader
	if payload != nil {
		b, _ := json.Marshal(payload)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://passport-api.miyoushe.com/account/ma-cn-passport/web/"+route, body)
	if err != nil {
		return AccountState{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-rpc-app_id", "bll8iq97cem8")
	req.Header.Set("x-rpc-device_id", device)
	req.Header.Set("x-rpc-client_type", "4")
	req.Header.Set("x-rpc-game_biz", "bbs_cn")
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return AccountState{}, fmt.Errorf("米游社扫码服务连接失败：%w", err)
	}
	defer resp.Body.Close()
	var reply struct {
		Retcode *int                                 `json:"retcode"`
		Data    struct{ URL, Ticket, Status string } `json:"data"`
	}
	if resp.StatusCode != 200 {
		return AccountState{}, fmt.Errorf("米游社 HTTP %d", resp.StatusCode)
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&reply); err != nil || reply.Retcode == nil {
		return AccountState{}, fmt.Errorf("米游社返回格式无效")
	}
	if *reply.Retcode != 0 {
		if !start {
			a.ticket, a.url, a.status = "", "", "Expired"
		}
		return AccountState{}, fmt.Errorf("米游社扫码返回码 %d", *reply.Retcode)
	}
	if start {
		if reply.Data.URL == "" || reply.Data.Ticket == "" {
			return AccountState{}, fmt.Errorf("未获取到登录二维码")
		}
		a.ticket = reply.Data.Ticket
		a.qrDevice = device
		a.url = reply.Data.URL
		a.status = "Created"
		a.expires = time.Now().Add(3 * time.Minute)
	} else {
		if reply.Data.Status == "Confirmed" {
			login, err := confirmedLogin(device, resp.Cookies(), time.Now())
			if err != nil {
				return AccountState{}, err
			}
			if err := s.Store.saveLogin(ctx, login); err != nil {
				a.ticket, a.url, a.status = "", "", "Rejected"
				return AccountState{}, err
			}
			a.revision = login.Revision
			a.approved, a.approvedUID = "", ""
			a.pending = nil
			a.progress = RosterProgress{}
			a.ticket = ""
			a.url = ""
		}
		if reply.Data.Status == "Expired" {
			a.ticket, a.url = "", ""
		}
		a.status = reply.Data.Status
	}
	return s.accountStateLocked(ctx), nil
}

type RecordedBase struct {
	Base  Stats  `json:"base"`
	Final Stats  `json:"final"`
	Discs []Disc `json:"discs"`
}
type Member struct {
	Sets  map[string]SetDescription `json:"sets,omitempty"`
	Agent Agent                     `json:"agent"`
	Discs []Disc                    `json:"discs"`
	Base  Stats                     `json:"base"`
	Final Stats                     `json:"final"`
}
type Roster struct {
	UID     string   `json:"uid"`
	Members []Member `json:"members"`
}
type SyncSummary struct {
	UID     string `json:"uid"`
	Agents  int    `json:"agents"`
	Discs   int    `json:"discs"`
	Updated string `json:"updated"`
}

// Remove the recorded equipment using the same set rules as the requested simulation.
// Retain white HP/ATK/DEF separately so a new percent roll scales off the right value.
func (c *Catalog) calibrate(m *RecordedBase) (white, residual models.AgentAttribute) {
	var equipped models.DriverDiskSet
	equipped.FullDriverInfos = c.Sets
	for _, d := range m.Discs {
		equipped.Disks = append(equipped.Disks, d.model())
	}
	if len(equipped.Disks) > 0 {
		_, _ = equipped.Parse("")
	}
	b, _ := json.Marshal(equipped.SetAttribute.OutGame)
	known := Stats{}
	_ = json.Unmarshal(b, &known)
	base := Stats{}
	fixed := Stats{}
	for key, final := range m.Final {
		switch key {
		case "attack", "hp", "defense", "anomaly_mastery", "energy_regen", "impact":
			white, ok := m.Base[key]
			if !ok {
				// MiYouShe sends only the final value when there is no displayed bonus.
				white = (final - known[key]) / (1 + known[key+"_bonus"])
			}
			base[key] = white
			fixed[key] = final - base[key]*(1+known[key+"_bonus"]) - known[key]
		default:
			fixed[key] = final - known[key]
		}
	}
	fillStat(&white, base)
	fillStat(&residual, fixed)
	return white, residual
}
func (s *Service) importRoster(ctx context.Context, r Roster, loginRevision string) (SyncSummary, error) {
	out := SyncSummary{UID: r.UID, Updated: now()}
	if r.UID == "" || len(r.Members) == 0 {
		return out, fmt.Errorf("战绩快照不完整")
	}
	err := s.Store.transaction(ctx, func(tx *sql.Tx) error {
		var current bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM lab_login WHERE id=1 AND revision=?)", loginRevision).Scan(&current); err != nil {
			return err
		}
		if !current {
			return fmt.Errorf("同步期间本机登录已更换或退出，请刷新战绩")
		}
		var raw []byte
		err := tx.QueryRowContext(ctx, "SELECT body FROM lab_record WHERE kind='meta' AND key='roster'").Scan(&raw)
		if err == nil {
			var prev SyncSummary
			if err = json.Unmarshal(raw, &prev); err != nil {
				return err
			}
			if prev.UID != r.UID {
				return fmt.Errorf("当前库存已绑定其他游戏角色，请在「米游社账号」选择对应档案或添加账号")
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		old, err := scanDiscs(ctx, tx, "")
		if err != nil {
			return err
		}
		agents, err := listRecords[Agent](ctx, tx, "agent")
		if err != nil {
			return err
		}
		owners := map[string]bool{}
		importedSets := map[string]bool{}
		for i := range r.Members {
			m := &r.Members[i]
			for name, desc := range m.Sets {
				name = strings.TrimSpace(name)
				if importedSets[name] {
					continue
				}
				desc.Two, desc.Four = gameText(desc.Two), gameText(desc.Four)
				desc.Name = name
				if err = putRecord(ctx, tx, "set_description", name, desc); err != nil {
					return err
				}
				importedSets[name] = true
			}
			a := m.Agent
			if w := a.EngineDetail; w != nil {
				w.Title, w.Description = gameText(w.Title), gameText(w.Description)
			}
			formatSkills(a.Skills, false)
			formatPotentialStages(a.PotentialStages)
			for _, art := range []*string{&a.Portrait, &a.Banner, &a.EngineIcon} {
				if err = registerArt(ctx, tx, art); err != nil {
					return err
				}
			}
			a.Updated = out.Updated
			for _, oldAgent := range agents {
				if a.GameID != 0 && a.GameID == oldAgent.GameID || oldAgent.Name == a.Name {
					a.Name = oldAgent.Name
					a.Base = oldAgent.Base
					break
				}
			}
			if a.GameID == 0 || owners[a.Name] {
				return fmt.Errorf("角色详情不完整或重复")
			}
			if err = a.validate(); err != nil {
				return err
			}
			owners[a.Name] = true
			seen := map[int]bool{}
			for j := range m.Discs {
				d := &m.Discs[j]
				d.Set = strings.TrimSpace(d.Set)
				if err = registerArt(ctx, tx, &d.Icon); err != nil {
					return err
				}
				d.ID = ""
				d.Owner = ""
				d.LastOwner = ""
				d.Unverified = false
				d.Image = ""
				if d.Sub == nil {
					d.Sub = Stats{}
				}
				if err = d.validate(); err != nil {
					return fmt.Errorf("%s %d 号位：%w", a.Name, d.Slot, err)
				}
				if seen[d.Slot] {
					return fmt.Errorf("%s 槽位重复", a.Name)
				}
				seen[d.Slot] = true
			}
			if m.Final["attack"] > 0 || m.Final["defense"] > 0 || m.Final["hp"] > 0 {
				a.Recorded = &RecordedBase{Base: m.Base, Final: m.Final, Discs: slices.Clone(m.Discs)}
			}
			m.Agent = a
			if err = putRecord(ctx, tx, "agent", a.Name, a); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE lab_disc SET owner='' WHERE owner=?", a.Name); err != nil {
				return err
			}
		}
		// Reserve comparable row orders across the whole roster before consuming
		// any disc of unknown order. Within each pass, reserve the current wearer first.
		used := map[string]bool{}
		bySignature := make(map[string][]int)
		for i, d := range old {
			sig := d.fingerprint()
			bySignature[sig] = append(bySignature[sig], i)
		}
		passes := [...]struct{ ordered, sameOwner bool }{{true, true}, {true, false}, {false, true}, {false, false}}
		for _, pass := range passes {
			for i := range r.Members {
				m := &r.Members[i]
				for j := range m.Discs {
					d := &m.Discs[j]
					if d.ID != "" {
						continue
					}
					sig := d.fingerprint()
					idx, priority := -1, 0
					for _, k := range bySignature[sig] {
						v := old[k]
						match := d.copyMatch(v)
						if used[v.ID] || match == incompatibleCopy || pass.ordered && match != orderedCopy {
							continue
						}
						rank := 0
						switch {
						case v.Owner == m.Agent.Name:
							rank = 4
						case pass.sameOwner:
							continue
						case v.LastOwner == m.Agent.Name:
							rank = 3
						case v.Owner != "" && owners[v.Owner]:
							rank = 2
						case v.Owner == "":
							rank = 1
						}
						if rank > priority {
							idx, priority = k, rank
						}
					}
					if idx >= 0 {
						d.ID = old[idx].ID
						d.Image = old[idx].Image
						if d.Rarity == "" {
							d.Rarity = old[idx].Rarity
						}
						d.inheritAffixes(old[idx])
						used[d.ID] = true
					} else if !pass.ordered && !pass.sameOwner {
						d.ID = uuid.NewString()
					} else {
						continue
					}
					d.Owner = m.Agent.Name
					if err = putDisc(ctx, tx, *d); err != nil {
						return err
					}
					out.Discs++
				}
			}
		}
		for _, d := range old {
			if d.Owner != "" && owners[d.Owner] && !used[d.ID] {
				d.LastOwner = d.Owner
				d.Owner = ""
				d.Unverified = true
				if err = putDisc(ctx, tx, d); err != nil {
					return err
				}
			}
		}
		out.Agents = len(r.Members)
		return putRecord(ctx, tx, "meta", "roster", out)
	})
	return out, err
}
