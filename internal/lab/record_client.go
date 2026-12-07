package lab

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	rolesEndpoint  = "https://api-takumi.mihoyo.com/binding/api/getUserGameRolesByCookie"
	userEndpoint   = "https://bbs-api.mihoyo.com/user/wapi/getUserFullInfo"
	recordEndpoint = "https://api-takumi-record.mihoyo.com/event/game_record_zzz/api/zzz/"
	riskEndpoint   = "https://api-takumi.mihoyo.com/event/toolcomsrv/risk/"
	recordApp      = "game_record_zzz"
)

type recordAPI struct {
	client           *http.Client
	cookies          map[string]string
	device, approved string
	grantReads       int
}
type upstreamRecordError struct {
	code        int
	path, trace string
}

func (e *upstreamRecordError) Error() string { return fmt.Sprintf("米游社返回码 %d", e.code) }
func (c *recordAPI) request(ctx context.Context, endpoint string, q url.Values, data any, headers http.Header, out any) error {
	var body []byte
	var err error
	method := http.MethodGet
	if data != nil {
		body, err = json.Marshal(data)
		if err != nil {
			return err
		}
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.URL.RawQuery = q.Encode()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-rpc-app_version", "2.11.1")
	req.Header.Set("x-rpc-client_type", "5")
	req.Header.Set("x-rpc-device_id", c.device)
	if endpoint == userEndpoint {
		req.Header.Set("Referer", "https://bbs.mihoyo.com/")
	}
	for k, vs := range headers {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	for k, v := range c.cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	// The record API signs the sorted, unescaped query and the exact request body.
	nonce, err := rand.Int(rand.Reader, big.NewInt(100000))
	if err != nil {
		return err
	}
	t, n := time.Now().Unix(), 100001+nonce.Int64()
	var params []string
	for k, vs := range q {
		for _, v := range vs {
			params = append(params, k+"="+v)
		}
	}
	slices.Sort(params)
	sum := md5.Sum([]byte(fmt.Sprintf("salt=xV8v4Qu54lUKrEYFZkJhB8cuOh9Asafs&t=%d&r=%d&b=%s&q=%s", t, n, body, strings.Join(params, "&"))))
	req.Header.Set("DS", fmt.Sprintf("%d,%d,%x", t, n, sum))
	if c.approved != "" && strings.HasPrefix(endpoint, recordEndpoint) {
		req.Header.Set("x-rpc-challenge", c.approved)
		c.grantReads++
	}
	resp, err := c.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("无法连接米游社，请稍后重试")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("米游社 HTTP %d", resp.StatusCode)
	}
	var respBody struct {
		Code *int `json:"retcode"`
		Data json.RawMessage
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&respBody); err != nil || respBody.Code == nil {
		return errors.New("米游社响应格式无效")
	}
	switch code := *respBody.Code; code {
	case 0:
	case -100, 10001:
		return errLoginExpired
	default:
		return &upstreamRecordError{code, endpoint, resp.Header.Get("x-trace-id")}
	}
	if err = json.Unmarshal(respBody.Data, out); err != nil {
		return errors.New("米游社返回的数据结构不完整")
	}
	return nil
}

type gameBinding struct {
	Biz              string     `json:"game_biz"`
	UID              recordText `json:"game_uid"`
	Nickname, Region string
	ServerName       string `json:"region_name"`
	Level            int
}

func (c *recordAPI) bindings(ctx context.Context) ([]gameBinding, error) {
	var b struct{ List []gameBinding }
	if err := c.request(ctx, rolesEndpoint, nil, nil, nil, &b); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(b.List, func(g gameBinding) bool { return !strings.HasPrefix(g.Biz, "nap_") }), nil
}

type recordCheckpoint struct {
	UID     string         `json:"uid"`
	Server  string         `json:"server"`
	IDs     []int          `json:"ids"`
	Names   map[int]string `json:"names"`
	Members []Member       `json:"members"`
}
type recordReply struct {
	Roster
	Action      *RosterAction
	Path, Trace string
	Progress    json.RawMessage
	Audit       RosterAudit
	RetryError  string
}
type recordReceipt struct{ Approved string }

func riskHeaders(path, trace string) http.Header {
	h := http.Header{}
	h.Set("x-rpc-challenge_game", "8")
	h.Set("x-rpc-challenge_path", path)
	h.Set("x-rpc-gt_version", "v4")
	if trace != "" {
		h.Set("x-rpc-challenge_trace", trace)
	}
	return h
}
func (s *Service) recordCall(ctx context.Context, op string, args map[string]any, out any) error {
	c := recordAPI{client: &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, cookies: args["cookies"].(map[string]string), device: args["device"].(string)}
	return c.read(ctx, op, args, out, s.setRosterProgress)
}
func (c *recordAPI) read(ctx context.Context, op string, args map[string]any, out any, progress func(RosterProgress)) error {
	if op == "account_profile" {
		roles, err := c.bindings(ctx)
		if err != nil {
			return err
		}
		q := url.Values{}
		if id, _ := args["id"].(string); id != "" {
			q.Set("uid", id)
		}
		var p struct {
			User struct {
				UID      recordText
				Nickname string
			} `json:"user_info"`
		}
		if err = c.request(ctx, userEndpoint, q, nil, nil, &p); err != nil {
			return err
		}
		if p.User.UID == "" || p.User.Nickname == "" {
			return errors.New("米游社账号资料缺少用户 ID 或昵称")
		}
		a := AccountIdentity{ID: string(p.User.UID), Nickname: p.User.Nickname}
		for _, r := range roles {
			a.Roles = append(a.Roles, GameRole{string(r.UID), r.Nickname, r.ServerName, r.Level})
		}
		*out.(*AccountIdentity) = a
		return nil
	}
	if proof, ok := args["proof"].(map[string]string); ok {
		var r struct{ Challenge string }
		if err := c.request(ctx, riskEndpoint+"verifyGeetest", nil, map[string]any{"gt_version": "v4", "app_key": recordApp, "v4": proof}, riskHeaders(args["path"].(string), args["trace"].(string)), &r); err != nil {
			return err
		}
		if r.Challenge == "" {
			return errors.New("米游社未返回验证通行凭据，请刷新战绩重新验证")
		}
		out.(*recordReceipt).Approved = r.Challenge
		return nil
	}
	r := out.(*recordReply)
	var cp recordCheckpoint
	if raw, _ := args["progress"].(json.RawMessage); len(raw) > 0 {
		if err := json.Unmarshal(raw, &cp); err != nil {
			return err
		}
	}
	stage := "读取绑定账号"
	interrupted := func(err error) error {
		if errors.Is(err, errLoginExpired) || ctx.Err() != nil {
			return err
		}
		r.Progress, _ = json.Marshal(cp)
		var u *upstreamRecordError
		if !errors.As(err, &u) || !slices.Contains([]int{10035, 10041, 5003, 1034}, u.code) {
			r.RetryError = stage + "失败（" + err.Error() + "）"
			return nil
		}
		action := &RosterAction{Code: u.code, Stage: stage, Kind: "official", Message: "请在米游社官方战绩确认账号状态后刷新。"}
		r.Action = action
		if u.code == 10041 {
			action.Kind = "restricted"
			action.Message = "米游社限制了本次战绩访问，请到官方战绩查看账号提示。"
		}
		if u.code == 10035 {
			var v struct {
				V4 struct {
					ID   string `json:"captcha_id"`
					Risk string `json:"risk_type"`
				}
			}
			err = c.request(ctx, riskEndpoint+"createGeetest", url.Values{"app_key": {recordApp}, "is_high": {"true"}}, nil, riskHeaders(u.path, u.trace), &v)
			if errors.Is(err, errLoginExpired) {
				return err
			}
			if err != nil || v.V4.ID == "" {
				action.Message = "米游社要求本人验证，暂未取得验证组件，请重试。"
				return nil
			}
			r.Path, r.Trace = u.path, u.trace
			action.Kind, action.CaptchaID, action.RiskType = "captcha", v.V4.ID, v.V4.Risk
			action.Message = "米游社要求本人完成安全验证。通过后将继续本次同步。"
		}
		return nil
	}
	if cp.UID == "" {
		progress(RosterProgress{Stage: "account"})
		roles, err := c.bindings(ctx)
		if err != nil {
			return interrupted(err)
		}
		if len(roles) == 0 {
			return errors.New("该账号没有绑定国服绝区零角色")
		}
		uid, _ := args["uid"].(string)
		if uid == "" {
			if len(roles) != 1 {
				return errors.New("请选择该账号的绝区零 UID")
			}
			uid = string(roles[0].UID)
		}
		for _, v := range roles {
			if string(v.UID) == uid {
				cp.UID, cp.Server = uid, v.Region
				break
			}
		}
		if cp.UID == "" {
			return errors.New("此 UID 不属于当前扫码登录账号")
		}
	}
	if cp.Server == "" {
		cp.Server = "prod_gf_cn"
	}
	if cp.UID == args["approvedUID"] {
		c.approved, _ = args["approved"].(string)
	}
	defer func() { r.Audit.GrantReads = c.grantReads }()
	q := url.Values{"role_id": {cp.UID}, "server": {cp.Server}}
	if cp.IDs == nil {
		stage = "读取代理人列表"
		progress(RosterProgress{Stage: "list"})
		var basic struct {
			List []recordAgent `json:"avatar_list"`
		}
		if err := c.request(ctx, recordEndpoint+"avatar/basic", q, nil, nil, &basic); err != nil {
			return interrupted(err)
		}
		if len(basic.List) == 0 {
			return errors.New("战绩未返回代理人，请核对战绩访问设置")
		}
		r.Audit.ListRead = true
		cp.Names = map[int]string{}
		for _, a := range basic.List {
			if a.ID <= 0 {
				return errors.New("米游社代理人 ID 缺失")
			}
			cp.IDs = append(cp.IDs, a.ID)
			cp.Names[a.ID] = a.Name
		}
	}
	if len(cp.Members) > len(cp.IDs) {
		return errors.New("战绩读取进度无效")
	}
	report := func(name string) {
		progress(RosterProgress{Stage: "details", Completed: len(cp.Members), Total: len(cp.IDs), Current: name})
	}
	for _, id := range cp.IDs[len(cp.Members):] {
		stage = fmt.Sprintf("读取代理人详情（第 %d/%d 位）", len(cp.Members)+1, len(cp.IDs))
		report(cp.Names[id])
		q.Set("id_list[]", strconv.Itoa(id))
		q.Set("need_wiki", "true")
		var detail struct {
			List []recordAgent `json:"avatar_list"`
		}
		if err := c.request(ctx, recordEndpoint+"avatar/info", q, nil, nil, &detail); err != nil {
			return interrupted(err)
		}
		if len(detail.List) != 1 || detail.List[0].ID != id || (detail.List[0].Name == "" && detail.List[0].FullName == "") || detail.List[0].Properties == nil || detail.List[0].Equip == nil {
			return errors.New(stage + "未返回完整代理人快照")
		}
		cp.Members = append(cp.Members, detail.List[0].member())
		r.Audit.DetailReads++
		report(cp.Names[id])
	}
	r.Roster = Roster{cp.UID, cp.Members}
	return nil
}
