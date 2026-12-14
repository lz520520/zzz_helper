package web

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"zzz_helper/internal/lab"
	"zzz_helper/res"
)

type Server struct {
	profiles *lab.Profiles
	svc      *lab.Service
	rest     *http.ServeMux
	mcp      *mcp.Server
}
type empty struct{}
type idInput struct {
	ID string `json:"id"`
}
type transportKey struct{}

func configSource(ctx context.Context) string {
	if ctx.Value(transportKey{}) != nil {
		return "agent"
	}
	return "user"
}

func operation[I, O any](s *Server, name, description string, fn func(context.Context, I) (O, error)) {
	run := func(ctx context.Context, in I) (O, error) {
		if name != "profile_switch" && name != "profile_add" {
			release, err := s.profiles.Use(s.svc)
			if err != nil {
				var zero O
				return zero, err
			}
			defer release()
		}
		return fn(ctx, in)
	}
	s.rest.HandleFunc("POST /api/op/"+name, func(w http.ResponseWriter, r *http.Request) {
		var in I
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			fail(w, 400, err)
			return
		}
		if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
			fail(w, 400, fmt.Errorf("请求仅接受一个 JSON 对象"))
			return
		}
		if name == "optimize" && r.Header.Get("Accept") == searchStreamType {
			streamSearch(w, r, func(ctx context.Context) (O, error) { return run(ctx, in) })
			return
		}
		out, err := run(r.Context(), in)
		if err != nil {
			code := 422
			if errors.Is(err, sql.ErrNoRows) {
				code = 404
			}
			fail(w, code, err)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(out)
	})
	mcp.AddTool(s.mcp, &mcp.Tool{Name: name, Description: description}, func(ctx context.Context, _ *mcp.CallToolRequest, in I) (*mcp.CallToolResult, any, error) {
		out, err := run(context.WithValue(ctx, transportKey{}, true), in)
		if err != nil {
			return nil, nil, err
		}
		if img, ok := any(out).(lab.Image); ok {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "image_id=" + img.ID}, &mcp.ImageContent{Data: img.Data, MIMEType: img.MIME}}}, nil, nil
		}
		return nil, out, nil
	})
}
func fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

type Access struct {
	Token   string
	Clients []netip.Addr
}

// Trust the TCP peer, never a client-supplied forwarding header.
func (a Access) allowsPeer(remote string, local netip.Addr) bool {
	addr, err := netip.ParseAddrPort(remote)
	if err != nil {
		return false
	}
	peer := addr.Addr().Unmap().WithZone("")
	return peer.IsLoopback() || peer == local || slices.Contains(a.Clients, peer)
}

func directServiceHost(authority string, local netip.Addr) bool {
	host := (&url.URL{Host: authority}).Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	ip = ip.Unmap().WithZone("")
	return ip.IsLoopback() || ip == local
}

func New(profiles *lab.Profiles, frontend fs.FS, access Access) http.Handler {
	var mu sync.Mutex
	handlers := map[*lab.Service]http.Handler{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if access.Token == "" {
			var local netip.Addr
			if dest, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok {
				local = dest.AddrPort().Addr().Unmap().WithZone("")
			}
			if !access.allowsPeer(r.RemoteAddr, local) {
				fail(w, http.StatusForbidden, fmt.Errorf("此客户端 IP 未获准访问"))
				return
			}
			if !directServiceHost(r.Host, local) {
				fail(w, http.StatusForbidden, fmt.Errorf("请使用游戏主机的 IP 地址或 localhost 访问"))
				return
			}
		}
		svc, id := profiles.Active()
		mu.Lock()
		h := handlers[svc]
		if h == nil {
			h = profileHandler(profiles, svc, id, frontend, access.Token)
			handlers[svc] = h
		}
		mu.Unlock()
		h.ServeHTTP(w, r)
	})
}

func profileHandler(profiles *lab.Profiles, svc *lab.Service, id string, frontend fs.FS, token string) http.Handler {
	s := &Server{rest: http.NewServeMux(), mcp: mcp.NewServer(&mcp.Implementation{Name: "zzz-drive-lab", Version: "1.0.0"}, &mcp.ServerOptions{Instructions: "先读取 workspace。截图工具返回可供视觉分析的 PNG。优先复核低置信度记录，词条百分比用小数。evaluate 和 optimize 按代理人和场景取招式占比与套装触发估算。有循环依据时可用 weights_save 和 set_trigger_save 分别缓存。计算不会改动实际佩戴。"})}
	s.profiles, s.svc = profiles, svc
	operation(s, "profile_list", "列出本机独立的账号库存与当前选择。", func(ctx context.Context, _ empty) ([]lab.Profile, error) { return profiles.List(ctx) })
	operation(s, "profile_add", "添加并切换到一个独立账号库存。", func(ctx context.Context, in struct {
		Label string `json:"label"`
	}) (lab.Profile, error) {
		return profiles.Select(ctx, svc, "", in.Label, true)
	})
	operation(s, "profile_switch", "切换当前 Web 与 MCP 使用的库存，停用原账号的战绩验证与采集。", func(ctx context.Context, in idInput) (lab.Profile, error) {
		return profiles.Select(ctx, svc, in.ID, "", false)
	})
	operation(s, "account_profile", "手动读取已登录米游社用户资料及绝区零绑定角色。", func(ctx context.Context, _ empty) (lab.AccountIdentity, error) { return svc.RefreshIdentity(ctx) })
	operation(s, "workspace", "读取当前账号的代理人、实物盘、占用、待复核截图和历史。weights 包含个人设置、Agent 估算和按本账号有效技能等级计算的参考手法。set_preview.weights 返回选定配队和场景实际采用的占比。", func(ctx context.Context, _ empty) (lab.Workspace, error) { return svc.Workspace(ctx) })
	operation(s, "agent_save", "新增或编辑代理人。base 可填不含装备和被动的基础属性。", svc.Store.SaveAgent)
	operation(s, "model_catalog", "列出当前程序加载的代理人、驱动盘套装和音擎通用模型，包括覆盖的规则、待补机制、参考手法和出处。账号持有情况可结合 workspace 查看。", func(_ context.Context, _ empty) ([]lab.ModelEntry, error) { return svc.Catalog.ModelEntries(), nil })
	operation(s, "training_preview", "按本次的等级、突破、核心技、影画和音擎预览角色本体、音擎和无盘面板。可直接查看项目目录中的角色，账号内已有的角色默认使用实装练度。", svc.PreviewTraining)
	operation(s, "agent_read", "读取单个代理人的缓存战绩、潜能觉醒档位与各档强化说明、技能说明和配装基线。", func(ctx context.Context, in struct {
		Name string `json:"name"`
	}) (lab.Agent, error) {
		return svc.Store.Agent(ctx, in.Name)
	})
	operation(s, "disc_list", "分页筛选盘实例。指定 agent 时只返回自己佩戴或已确认空闲的盘。", svc.Store.ListDiscs)
	operation(s, "disc_page", "驱动盘库组合筛选，返回匹配总数和当前页。支持套装、槽位、稀有度、等级、主副词条和佩戴者。", svc.Store.DiscPage)
	operation(s, "agent_basis", "读取零驱动盘局外面板，与 evaluate、optimize 共用。返回来源、扣除盘数和未识别效果。", func(ctx context.Context, in struct {
		Name string `json:"name"`
	}) (lab.DiscFreeBasis, error) {
		return svc.DiscFree(ctx, in.Name)
	})
	operation(s, "disc_save", "保存或修正实物盘。同来源已知的副词条顺序可区分数值相同的盘。手动确认另有一张同属性同序或顺序未知的实物时使用 distinct。", svc.Store.SaveDisc)
	operation(s, "disc_equip", "设置本地库存佩戴关系，自动释放原槽位。空 owner 表示卸下。", svc.Store.Equip)
	operation(s, "disc_delete", "删除指定库存盘实例。", func(ctx context.Context, in idInput) (empty, error) { return empty{}, svc.Store.DeleteDisc(ctx, in.ID) })
	operation(s, "weights_save", "按代理人和场景缓存一组招式伤害占比（总和 1）及依据。forReference 可限定适用手法。人工设置优先。", func(ctx context.Context, w lab.Weights) (lab.Weights, error) {
		w.Source = configSource(ctx)
		return svc.SaveWeights(ctx, w)
	})
	for _, equipment := range []struct{ kind, label string }{{"set", "四件套的伤害覆盖率（0 至 1）或平均层数"}, {"engine", "音擎条件的受益覆盖率或层数，条件键、范围及整数要求见 set_preview 或 team_preview"}} {
		operation(s, equipment.kind+"_trigger_save", "按代理人和场景保存"+equipment.label+"及估算依据，人工设置优先。", func(ctx context.Context, setting lab.EquipmentTriggerSetting) (lab.EquipmentTriggerSetting, error) {
			if equipment.kind == "set" && setting.Set == "" || equipment.kind == "engine" && setting.Engine == "" {
				return setting, fmt.Errorf("缺少 %s 参数", equipment.kind)
			}
			setting.Source = configSource(ctx)
			return svc.SaveEquipmentTrigger(ctx, setting)
		})
		operation(s, equipment.kind+"_trigger_reset", "撤销当前来源为该代理人和场景保存的"+equipment.label+"。", func(ctx context.Context, key lab.EquipmentTriggerKey) (empty, error) {
			if equipment.kind == "set" && key.Set == "" || equipment.kind == "engine" && key.Engine == "" {
				return empty{}, fmt.Errorf("缺少 %s 参数", equipment.kind)
			}
			return empty{}, svc.ResetEquipmentTrigger(ctx, key, configSource(ctx))
		})
	}
	operation(s, "weights_reset", "撤销当前来源对该代理人、该场景的招式占比设置，自动使用其余估算或角色预设。", func(ctx context.Context, in struct {
		Agent        string `json:"agent"`
		Scenario     string `json:"scenario,omitempty"`
		ForReference string `json:"forReference,omitempty"`
	}) (empty, error) {
		return empty{}, svc.Store.ResetWeights(ctx, in.Agent, in.Scenario, configSource(ctx), in.ForReference)
	})
	operation(s, "team_preview", "预览方案内的队友六盘、音擎、各来源增益及缺失规则。支持模拟换装，不写入装备或历史。", svc.PreviewTeam)
	operation(s, "set_preview", "只读预览。传 comparison 可固定四件比两件或固定两件比四件。传 mainStatComparison 指定 4、5、6 号位之一，保持实装套装、副属性和练度，只替换主属性。两种对比都返回面板、伤害期望及相对参照的提升。sets 的独立收益以关闭佩戴者全部套装效果为基准。", svc.PreviewSets)
	operation(s, "evaluate", "计算当前配装的下一条副词条收益 rolls。提供 candidate 实例 ID 时，另返回替换配装自身的收益 alternativeRolls。支持模拟队友装备及局内外额外属性。", func(ctx context.Context, in lab.AnalysisInput) (lab.Result, error) {
		return svc.Analyze(ctx, in, false)
	})
	operation(s, "optimize", "精确搜索当前库存并返回原配装和推荐配装的下一条副词条收益。指定四件和两件候选时，setComparisons 同时给出库存最高分 bestScore 与沿用原六盘主副词条的理论分 sameStatsScore。setTriggers 为四件效果的伤害覆盖率（0–1）或啄木鸟平均层数（0–3），engineStacks 为音擎层数。", func(ctx context.Context, in lab.AnalysisInput) (lab.Result, error) {
		notify, _ := ctx.Value(searchProgressKey{}).(func(lab.SearchProgress))
		return svc.Optimize(ctx, in, notify)
	})
	operation(s, "plan_save", "保存当前账号的可重复配装方案。同代理人、同名方案可更新，队友练度和装备在每次运行时读取。", svc.SavePlan)
	operation(s, "plan_start", "运行已保存方案。inventory 使用库存，capture 从游戏驱动盘替换页自动筛选、逐槽截图并仅用本轮实物求解，resume 在截图复核后继续。返回进度，使用 plan_status 和 history_read 验收。", svc.StartPlan)
	operation(s, "plan_status", "读取方案的采集进度、待复核截图或已完成的报告编号。", func(ctx context.Context, in idInput) (lab.PlanStatus, error) { return svc.PlanStatus(ctx, in.ID) })
	operation(s, "history_read", "读取已保存计算的参数、面板、收益和占比依据。", func(ctx context.Context, in idInput) (lab.SavedReport, error) { return svc.Store.Report(ctx, in.ID) })
	operation(s, "game_detect", "按游戏进程识别 Windows 游戏窗口及客户区尺寸。", func(ctx context.Context, _ empty) (lab.Window, error) { return svc.Detect(ctx) })
	operation(s, "game_capture", "抓取游戏窗口，返回可直接分析的图片和持久化 image ID。", func(ctx context.Context, _ empty) (lab.Image, error) { return svc.Capture(ctx) })
	operation(s, "game_action", "向指定游戏窗口发送导航输入。支持方向键、enter、escape、驱动盘翻页 discs_next / discs_previous，或使用 0–1 坐标的 click。", svc.Action)
	operation(s, "image_read", "读取原始截图。", func(ctx context.Context, in idInput) (lab.Image, error) { return svc.Store.Image(ctx, in.ID) })
	operation(s, "disc_scan", "从已有图片 ID、base64 图片或当前游戏窗口识别驱动盘，可靠结果自动入库，其余待复核。", svc.Scan)
	operation(s, "disc_scan_range", "按当前游戏筛选与序号采集。先核对缩略卡等级，只打开已确认的 15 级盘，截取详情栏核对套装和槽位。", svc.ScanRange)
	operation(s, "review_read", "读取识别原文与待复核字段，配合 image_read 和 disc_save 修正。", func(ctx context.Context, in idInput) (lab.Scan, error) { return svc.Store.Review(ctx, in.ID) })
	operation(s, "watch_set", "开启或停止游戏窗口自动采集，浏览驱动盘详情时识别并保存。", func(_ context.Context, in lab.WatchInput) (lab.WatchState, error) { return svc.Watch(in) })
	operation(s, "login_start", "生成国服米游社扫码链接，由账户持有人扫码确认。", func(ctx context.Context, _ empty) (lab.AccountState, error) { return svc.Login(ctx, true) })
	operation(s, "login_poll", "查询扫码和本机保存的登录状态。下次启动可复用已确认的登录。", func(ctx context.Context, _ empty) (lab.AccountState, error) { return svc.Login(ctx, false) })
	operation(s, "login_forget", "退出本机米游社登录，清除已保存的凭据和当前二维码，保留角色与装备。", func(ctx context.Context, _ empty) (lab.AccountState, error) { return svc.ForgetLogin(ctx) })
	operation(s, "roster_sync", "手动读取本人全部代理人与装备。status 为 action_required 时请账户持有人打开网页「米游社账号」按提示操作，synced 表示库存已更新。多 UID 时指定 uid。", svc.Sync)
	operation(s, "roster_status", "读取战绩同步阶段、已完成与总角色数、当前代理人及提交结果。", func(_ context.Context, _ empty) (lab.RosterProgress, error) { return svc.RosterStatus(), nil })
	operation(s, "catalog", "读取可计算的盘套装效果及适用的招式。", func(ctx context.Context, _ empty) (any, error) { return svc.EffectiveSets(ctx) })
	operation(s, "set_rule_save", "保存套装二件套基础效果与特定招式增伤，来源和依据可追溯，人工配置优先。", func(ctx context.Context, r lab.SetRule) (lab.SetRule, error) {
		r.Source = "user"
		if ctx.Value(transportKey{}) != nil {
			r.Source = "agent"
		}
		return svc.SaveRule(ctx, r)
	})
	s.rest.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s.mcp }, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: 20 << 20,
		// An authenticated reverse proxy may forward a public Host over loopback.
		// The outer handler checks the bearer token and browser Origin first.
		DisableLocalhostProtection: token != "",
	}))
	s.rest.HandleFunc("GET /api/art/{id}", func(w http.ResponseWriter, r *http.Request) {
		data, err := svc.Store.Art(r.Context(), r.PathValue("id"))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				fail(w, 404, err)
			} else {
				fail(w, 502, fmt.Errorf("暂时无法读取战绩素材"))
			}
			return
		}
		w.Header().Set("Content-Type", http.DetectContentType(data))
		w.Header().Set("Cache-Control", "private, max-age=604800")
		_, _ = w.Write(data)
	})
	s.rest.HandleFunc("GET /api/image/{id}", func(w http.ResponseWriter, r *http.Request) {
		img, err := svc.Store.Image(r.Context(), r.PathValue("id"))
		if err != nil {
			fail(w, 404, err)
			return
		}
		w.Header().Set("Content-Type", img.MIME)
		_, _ = w.Write(img.Data)
	})
	s.rest.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	})
	s.rest.HandleFunc("/api/op/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			fail(w, http.StatusMethodNotAllowed, fmt.Errorf("研究室操作接口需要使用 POST"))
			return
		}
		fail(w, http.StatusNotFound, fmt.Errorf("当前服务没有此操作接口，请核对网页与 Go 服务版本"))
	})
	files := http.FileServerFS(frontend)
	s.rest.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Cache-Control", "no-cache")
			if _, err := fs.Stat(frontend, "index.html"); err != nil {
				http.Error(w, "找不到网页入口 index.html", http.StatusServiceUnavailable)
				return
			}
		}
		files.ServeHTTP(w, r)
	})
	webVersion := strings.TrimSpace(res.WebAPIVersion)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !strings.EqualFold(u.Host, r.Host) {
				fail(w, 403, fmt.Errorf("请使用同源页面访问"))
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/mcp" {
			w.Header().Set("Cache-Control", "no-store")
			if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
				fail(w, 401, fmt.Errorf("请输入服务访问令牌"))
				return
			}
			if strings.HasPrefix(r.URL.Path, "/api/op/") {
				w.Header().Set("X-ZZZ-Web-API", webVersion)
				if version := r.Header.Get("X-ZZZ-Web-API"); version != "" && version != webVersion {
					fail(w, http.StatusPreconditionFailed, fmt.Errorf("网页与 Go 服务的接口版本不一致，请从同一发布目录启动服务后刷新页面"))
					return
				}
			}
			r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
			if expected := r.Header.Get("X-ZZZ-Profile"); expected != "" && expected != id {
				fail(w, 409, fmt.Errorf("另一个页面已切换账号，请刷新后重试"))
				return
			}
		}
		s.rest.ServeHTTP(w, r)
	})
}
