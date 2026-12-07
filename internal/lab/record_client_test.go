package lab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type recordTransport func(*http.Request) (*http.Response, error)

func (f recordTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func recordResponse(code int, data string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"X-Trace-Id": {"fixture"}},
		Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"retcode":%d,"data":%s}`, code, data)))}
}

func TestRecordResumesAtIncompleteMember(t *testing.T) {
	var reads []string
	var lists, bindings, used int
	const members = `{"avatar_list":[{"id":1,"name_mi18n":"甲"},{"id":2,"name_mi18n":"乙"},{"id":3,"name_mi18n":"丙"}]}`
	transport := recordTransport(func(req *http.Request) (*http.Response, error) {
		grant := req.Header.Get("x-rpc-challenge") != ""
		endpoint := req.URL.Scheme + "://" + req.URL.Host + req.URL.Path
		if grant && !strings.HasPrefix(endpoint, recordEndpoint) {
			t.Fatal("credential scope")
		}
		switch endpoint {
		case rolesEndpoint:
			bindings++
			return recordResponse(0, `{"list":[{"game_biz":"nap_cn","game_uid":"123","region":"prod_gf_cn"}]}`), nil
		case recordEndpoint + "avatar/basic":
			lists++
			return recordResponse(0, members), nil
		case recordEndpoint + "avatar/info":
			id := req.URL.Query().Get("id_list[]")
			reads = append(reads, id)
			if req.URL.Query().Get("need_wiki") != "true" {
				t.Fatal("incomplete detail request")
			}
			if id == "2" && !grant {
				return recordResponse(10035, "{}"), nil
			}
			if grant {
				used++
			}
			return recordResponse(0, fmt.Sprintf(`{"avatar_list":[{"id":%s,"full_name_mi18n":"角色","properties":[],"equip":[]}]}`, id)), nil
		case riskEndpoint + "createGeetest":
			if req.Header.Get("x-rpc-challenge_trace") != "fixture" {
				t.Fatal("missing trace on challenge")
			}
			return recordResponse(0, `{"v4":{"captcha_id":"widget","risk_type":"slide"}}`), nil
		case riskEndpoint + "verifyGeetest":
			var submission struct{ V4 map[string]string }
			if req.Method != "POST" || json.NewDecoder(req.Body).Decode(&submission) != nil || submission.V4["captcha_output"] != "fixture" {
				t.Fatal("invalid one-time verification request")
			}
			return recordResponse(0, `{"challenge":"fixture-credential"}`), nil
		default:
			t.Fatalf("unexpected upstream path %s", req.URL.Path)
			return nil, nil
		}
	})
	call := func(op string, args map[string]any, out any) error {
		api := recordAPI{client: &http.Client{Transport: transport}}
		return api.read(context.Background(), op, args, out, func(RosterProgress) {})
	}
	var paused, done recordReply
	if err := call("roster", map[string]any{}, &paused); err != nil || paused.Action == nil || paused.Action.Kind != "captcha" || !strings.Contains(paused.Action.Stage, "2/3") {
		t.Fatalf("list/detail stage, error %v", err)
	}
	var receipt recordReceipt
	if err := call("roster", map[string]any{"proof": map[string]string{"captcha_output": "fixture"}, "path": paused.Path, "trace": paused.Trace}, &receipt); err != nil {
		t.Fatal(err)
	}
	if err := call("roster", map[string]any{"progress": paused.Progress, "approved": receipt.Approved, "approvedUID": "123"}, &done); err != nil {
		t.Fatal(err)
	}
	if done.Action != nil || done.UID != "123" || len(done.Members) != 3 || bindings != 1 || lists != 1 || used != 2 || done.Audit.GrantReads != 2 || !reflect.DeepEqual(reads, []string{"1", "2", "2", "3"}) {
		t.Fatalf("unexpected resume stages %v, bindings %d, lists %d, grants %d", reads, bindings, lists, used)
	}
}

func TestRecordFailureClassification(t *testing.T) {
	for _, code := range []int{-100, 10001, 10103, 10101, 10041, 502} {
		api := recordAPI{client: &http.Client{Transport: recordTransport(func(*http.Request) (*http.Response, error) {
			if code == 502 {
				return nil, errors.New("connection reset")
			}
			return recordResponse(code, "{}"), nil
		})}}
		var r recordReply
		err := api.read(context.Background(), "roster", nil, &r, func(RosterProgress) {})
		expired := code == -100 || code == 10001
		if errors.Is(err, errLoginExpired) != expired {
			t.Errorf("account stage code %d", code)
		}
		if code == 10041 && (r.Action == nil || r.Action.Kind != "restricted") {
			t.Fatal("access restriction stage")
		}
		if !expired && code != 10041 && (r.RetryError == "" || len(r.Progress) == 0) {
			t.Errorf("retry stage code %d", code)
		}
	}
}

func TestNativeRecordFields(t *testing.T) {
	const snapshot = `{"id":2,"full_name_mi18n":"角色","rank":2,"level":60,
		"avatar_profession":5,"element_type":201,"properties":[{"property_id":"3","property_name":"防御力","base":"800","final":"1,050"}],
		"weapon":{"name":"测试音擎","star":2,"level":45,"rarity":"S","profession":5,"main_properties":[{"property_name":"攻击力","base":"316"}],"properties":[{"property_name":"暴击率","base":"4.8%"}],"talent_title":"测试技能","talent_content":"测试描述"},
		"equip":[{"equipment_type":2,"level":15,"rarity":"S","equip_suit":{"name":"极地重金属","desc1":"冰伤"},"main_properties":[{"property_id":12103,"base":"316"}],"properties":[{"property_id":"20103","base":"4.8%","add":1,"valid":true},{"property_id":13103,"base":"15"}]}],
		"equip_plan_info":{"valid_property_cnt":2,"plan_effective_property_list":[{"id":"20103","full_name":"暴击率"},{"id":12102,"full_name":"攻击力百分比"}]},
		"skill_awaken":{"has_awaken_system":true,"awaken_level":4,"awaken_max_level":6,"skill_awaken_items":[{"awaken_level":5},{"awaken_level":4,"level_show_name":"第四阶","awaken_skill_items":[{"skill_type":0,"awaken_simple_info":"普攻强化","skill_items":[{"title":"强化普攻","text":"连续攻击"}]}]}]}}`
	var r recordAgent
	if err := json.Unmarshal([]byte(snapshot), &r); err != nil {
		t.Fatal(err)
	}
	m := r.member()
	a := m.Agent
	if a.GameID != 2 || a.EngineLevel != 45 || a.EngineRank != 2 || a.EngineDetail.Specialty != "defense" || a.EngineDetail.Advanced[0].Value != "4.8%" || m.Base["defense"] != 800 || m.Final["defense"] != 1050 {
		t.Fatal("weapon or panel mapping")
	}
	p := a.EffectivePlan
	if *a.Potential != 4 || a.PotentialStages[0].Skills[0].Items[0].Title != "强化普攻" || *p.ReportedHits != 2 || !p.Substats["attack_bonus"] || p.Substats["attack"] {
		t.Fatal("potential or effective affix mapping")
	}
	d := m.Discs[0]
	if d.Set != "极地重金属" || d.Sub["critical_rate"] != .048 || d.Main["attack"] != 316 || !reflect.DeepEqual(d.SubOrder.Roster, []string{"critical_rate", "defense"}) || d.SubUpgrades["critical_rate"].Count != 1 {
		t.Fatal("equipment mapping")
	}
}
