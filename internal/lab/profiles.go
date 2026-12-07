package lab

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Each inventory has one physical database. A request uses the same Service
// for its whole lifetime, including screenshot jobs and transactional imports.
type Profiles struct {
	mu           sync.RWMutex
	root, active *Service
	opened       map[string]*Service
}

type Profile struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Selected bool   `json:"selected"`
}

func OpenProfiles(root *Service) (*Profiles, error) {
	p := &Profiles{root: root, opened: map[string]*Service{"local": root}}
	root.profileID = "local"
	_, err := root.Store.db.Exec(`CREATE TABLE IF NOT EXISTS lab_profile(id TEXT PRIMARY KEY, label TEXT NOT NULL, selected INTEGER NOT NULL DEFAULT 0);
CREATE UNIQUE INDEX IF NOT EXISTS lab_selected_profile ON lab_profile(selected) WHERE selected=1;
INSERT OR IGNORE INTO lab_profile(id,label,selected) VALUES('local','默认账号',1)`)
	if err != nil {
		return nil, err
	}
	// Pin the identity of inventories created before profiles existed, even
	// when the first action after upgrading is logout or a replacement QR.
	if l, e := root.Store.loadLogin(context.Background()); e == nil && l.accountID() != "" {
		identity, _ := json.Marshal(AccountIdentity{ID: l.accountID()})
		_, err = root.Store.db.Exec(`INSERT OR IGNORE INTO lab_record(kind,key,body) SELECT 'meta','identity',? FROM lab_login WHERE id=1 AND revision=?`, string(identity), l.Revision)
		if err != nil {
			return nil, err
		}
	}
	var id string
	if err = root.Store.db.QueryRow("SELECT id FROM lab_profile WHERE selected=1").Scan(&id); err != nil {
		return nil, err
	}
	p.active, err = p.open(id)
	return p, err
}

func (p *Profiles) open(id string) (*Service, error) {
	if s := p.opened[id]; s != nil {
		return s, nil
	}
	if _, err := uuid.Parse(id); err != nil {
		return nil, fmt.Errorf("无效的账号档案")
	}
	store, err := Open(filepath.Join(p.root.Store.path+".profiles", id+".db"))
	if err != nil {
		return nil, err
	}
	store.userConfigDir = p.root.Store.userConfigDir
	s := NewService(store, p.root.Catalog, p.root.python)
	s.profileID = id
	p.opened[id] = s
	return s, nil
}

func (p *Profiles) Active() (*Service, string) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.active, p.active.profileID
}

// Hold this read lease across each business operation. Switching waits for
// such operations and stops the outgoing inventory's background capture.
func (p *Profiles) Use(s *Service) (func(), error) {
	p.mu.RLock()
	if s != p.active {
		p.mu.RUnlock()
		return nil, fmt.Errorf("当前账号已切换，请刷新后重试")
	}
	return p.mu.RUnlock, nil
}

func (p *Profiles) List(ctx context.Context) ([]Profile, error) {
	rows, err := p.root.Store.db.QueryContext(ctx, "SELECT id,label,selected FROM lab_profile ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Profile{}
	for rows.Next() {
		var v Profile
		if err = rows.Scan(&v.ID, &v.Label, &v.Selected); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (p *Profiles) Select(ctx context.Context, from *Service, id, label string, create bool) (Profile, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if from != p.active {
		return Profile{}, fmt.Errorf("当前账号已切换，请刷新后重试")
	}
	if create {
		label = strings.TrimSpace(label)
		if label == "" || utf8.RuneCountInString(label) > 40 {
			return Profile{}, fmt.Errorf("请填写 1 至 40 字的账号名称")
		}
		id = uuid.NewString()
	} else if err := p.root.Store.db.QueryRowContext(ctx, "SELECT label FROM lab_profile WHERE id=?", id).Scan(&label); err != nil {
		return Profile{}, err
	}
	if from.profileID != id {
		next, err := p.open(id)
		if err != nil {
			return Profile{}, err
		}
		err = p.root.Store.transaction(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, "UPDATE lab_profile SET selected=0 WHERE selected=1"); err != nil {
				return err
			}
			if create {
				_, err := tx.ExecContext(ctx, "INSERT INTO lab_profile(id,label,selected) VALUES(?,?,1)", id, label)
				return err
			}
			_, err := tx.ExecContext(ctx, "UPDATE lab_profile SET selected=1 WHERE id=?", id)
			return err
		})
		if err != nil {
			return Profile{}, err
		}
		_, _ = from.Watch(WatchInput{})
		from.stopPlan()
		from.account.mu.Lock()
		from.account.clearSession()
		from.account.mu.Unlock()
		p.active = next
	}
	return Profile{ID: id, Label: label, Selected: true}, nil
}

func (p *Profiles) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.opened {
		_, _ = s.Watch(WatchInput{})
		s.stopPlan()
		if s != p.root {
			_ = s.Store.Close()
		}
	}
}

type GameRole struct {
	UID      string `json:"uid"`
	Nickname string `json:"nickname,omitempty"`
	Server   string `json:"server,omitempty"`
	Level    int    `json:"level,omitempty"`
}

type AccountIdentity struct {
	ID       string     `json:"id,omitempty"`
	Nickname string     `json:"nickname,omitempty"`
	Roles    []GameRole `json:"roles,omitempty"`
}

func readMeta[T any](ctx context.Context, q queryer, key string) (v T, err error) {
	var raw []byte
	err = q.QueryRowContext(ctx, "SELECT body FROM lab_record WHERE kind='meta' AND key=?", key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return v, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &v)
	}
	return v, err
}

func (s *Service) RefreshIdentity(ctx context.Context) (AccountIdentity, error) {
	a := &s.account
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	login, err := s.Store.loadLogin(ctx)
	if err != nil {
		return AccountIdentity{}, err
	}
	if login == nil {
		return AccountIdentity{}, fmt.Errorf("请先扫码登录")
	}
	cookies := login.values(time.Now())
	if cookies == nil {
		return AccountIdentity{}, s.expireLogin(ctx, login.Revision)
	}
	var profile AccountIdentity
	err = s.helper(ctx, "account_profile", map[string]any{"cookies": cookies, "device": login.Device, "id": login.accountID()}, &profile)
	if errors.Is(err, errLoginExpired) {
		return AccountIdentity{}, s.expireLogin(ctx, login.Revision)
	}
	if err != nil {
		return AccountIdentity{}, err
	}
	if profile.ID == "" || login.accountID() != "" && profile.ID != login.accountID() {
		return AccountIdentity{}, fmt.Errorf("米游社返回的身份与本机登录不一致")
	}
	err = s.Store.transaction(ctx, func(tx *sql.Tx) error {
		var current string
		if err := tx.QueryRowContext(ctx, "SELECT revision FROM lab_login WHERE id=1").Scan(&current); err != nil {
			return err
		}
		if current != login.Revision {
			return fmt.Errorf("登录已更换，请重新读取用户资料")
		}
		return putRecord(ctx, tx, "meta", "identity", profile)
	})
	return profile, err
}
