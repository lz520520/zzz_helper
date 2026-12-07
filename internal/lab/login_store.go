package lab

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
)

var errLoginExpired = errors.New("米游社登录已失效，请重新扫码")

type loginCookie struct {
	Value string `json:"value"`
	Until int64  `json:"until,omitempty"`
}

// Only a confirmed login goes into the inventory. QR tickets and verification
// challenges have separate lifetimes and belong to the running process.
type savedLogin struct {
	Revision string                 `json:"-"`
	Device   string                 `json:"device"`
	Cookies  map[string]loginCookie `json:"cookies"`
}

func (l *savedLogin) accountID() string {
	if l != nil {
		for _, name := range []string{"ltuid_v2", "account_id_v2", "ltuid", "account_id"} {
			id := l.Cookies[name].Value
			if n, err := strconv.ParseUint(id, 10, 64); err == nil && n > 0 {
				return id
			}
		}
	}
	return ""
}

func confirmedLogin(device string, cookies []*http.Cookie, at time.Time) (*savedLogin, error) {
	l := &savedLogin{Revision: uuid.NewString(), Device: device, Cookies: make(map[string]loginCookie)}
	for _, c := range cookies {
		if c.Value == "" || c.MaxAge < 0 || (c.MaxAge == 0 && !c.Expires.IsZero() && !c.Expires.After(at)) {
			delete(l.Cookies, c.Name)
			continue
		}
		var until int64
		if c.MaxAge > 0 {
			until = at.Unix() + int64(c.MaxAge)
		} else if !c.Expires.IsZero() {
			until = c.Expires.Unix()
		}
		l.Cookies[c.Name] = loginCookie{Value: c.Value, Until: until}
	}
	if device == "" || l.values(at) == nil {
		return nil, fmt.Errorf("登录确认未返回有效的米游社会话凭据，请重新扫码")
	}
	return l, nil
}

func (l *savedLogin) values(at time.Time) map[string]string {
	if l == nil {
		return nil
	}
	values := make(map[string]string, len(l.Cookies))
	for name, c := range l.Cookies {
		if c.Until == 0 || c.Until > at.Unix() {
			values[name] = c.Value
		}
	}
	if values["ltoken_v2"] == "" && values["cookie_token_v2"] == "" {
		return nil
	}
	return values
}

func (s *Store) loadLogin(ctx context.Context) (*savedLogin, error) {
	var revision string
	var sealed []byte
	err := s.db.QueryRowContext(ctx, "SELECT revision,sealed FROM lab_login WHERE id=1").Scan(&revision, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取本机登录失败：%w", err)
	}
	raw, err := s.unsealLogin(sealed)
	if err != nil {
		return nil, fmt.Errorf("当前系统用户无法解密已保存的米游社登录，请重新扫码")
	}
	defer clear(raw)
	l := savedLogin{Revision: revision}
	if err := json.Unmarshal(raw, &l); err != nil || l.Device == "" || len(l.Cookies) == 0 {
		return nil, fmt.Errorf("本机登录记录不完整，请重新扫码")
	}
	return &l, nil
}

func (s *Store) saveLogin(ctx context.Context, l *savedLogin) error {
	raw, err := json.Marshal(l)
	if err != nil {
		return err
	}
	defer clear(raw)
	sealed, err := s.sealLogin(raw)
	if err != nil {
		return fmt.Errorf("保护本机登录凭据失败：%w", err)
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		identity, err := readMeta[AccountIdentity](ctx, tx, "identity")
		if err != nil {
			return err
		}
		if identity.ID != "" && identity.ID != l.accountID() {
			return fmt.Errorf("此档案属于另一个米游社账号，请切换到对应档案或添加账号")
		}
		if id := l.accountID(); id != "" && identity.ID == "" {
			identity.ID = id
			if err = putRecord(ctx, tx, "meta", "identity", identity); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO lab_login(id,revision,sealed) VALUES(1,?,?) ON CONFLICT(id) DO UPDATE SET revision=excluded.revision,sealed=excluded.sealed", l.Revision, sealed)
		return err
	})
}

// An expired request may belong to a login another instance has already replaced.
func (s *Service) expireLogin(ctx context.Context, revision string) error {
	result, err := s.Store.db.ExecContext(ctx, "DELETE FROM lab_login WHERE id=1 AND revision=?", revision)
	if err != nil {
		return fmt.Errorf("清除失效的本机登录失败：%w", err)
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return fmt.Errorf("本机登录已更换或退出，请刷新战绩")
	}
	a := &s.account
	a.mu.Lock()
	defer a.mu.Unlock()
	a.revision, a.approved, a.approvedUID, a.pending = "", "", "", nil
	if a.ticket == "" {
		a.status = "LoginExpired"
	}
	return errLoginExpired
}
