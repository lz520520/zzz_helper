package lab

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

type BuildPlan struct {
	ID    string        `json:"id,omitempty"`
	Name  string        `json:"name"`
	Input AnalysisInput `json:"input"`
}
type PlanRequest struct {
	ID   string `json:"id"`
	Mode string `json:"mode" jsonschema:"inventory, capture, or resume after reviewing uncertain images"`
}
type CaptureSummary struct {
	CaptureMetrics
	Visited  int `json:"visited"`
	Opened   int `json:"opened"`
	Skipped  int `json:"skipped"`
	Observed int `json:"observed"`
}

type CaptureMetrics struct {
	OCRReads  int   `json:"ocrReads"`
	CacheHits int   `json:"cacheHits"`
	ElapsedMS int64 `json:"elapsedMs,omitempty"`
}

func (st PlanStatus) captureSummary() *CaptureSummary {
	return &CaptureSummary{CaptureMetrics: st.CaptureMetrics, Visited: st.Visited, Opened: st.Opened, Skipped: st.Skipped, Observed: st.Observed}
}

type PlanStatus struct {
	CaptureMetrics
	ID       string          `json:"id"`
	Run      string          `json:"run,omitempty"`
	State    string          `json:"state"`
	Stage    string          `json:"stage,omitempty"`
	Slot     int             `json:"slot,omitempty"`
	Position int             `json:"position,omitempty"`
	PageEnd  int             `json:"pageEnd,omitempty"`
	Visited  int             `json:"visited"`
	Skipped  int             `json:"skipped"`
	Observed int             `json:"observed"`
	Opened   int             `json:"opened"`
	Reviews  []string        `json:"reviews,omitempty"`
	ReportID string          `json:"reportId,omitempty"`
	Search   *SearchProgress `json:"search,omitempty"`
	Message  string          `json:"message,omitempty"`
}
type planWorker struct {
	mu     sync.Mutex
	state  PlanStatus
	cancel context.CancelFunc
	done   chan struct{}
}
type observedSleeve struct {
	Image string
	ID    string
	Slot  int
}
type planEvidence struct {
	Signature string
	Sets      []string
	Items     []observedSleeve
}

func stored[T any](ctx context.Context, q queryer, kind, key string) (v T, err error) {
	var raw []byte
	if err = q.QueryRowContext(ctx, "SELECT body FROM lab_record WHERE kind=? AND key=?", kind, key).Scan(&raw); err == nil {
		err = json.Unmarshal(raw, &v)
	}
	return
}
func (s *Service) SavePlan(ctx context.Context, p BuildPlan) (BuildPlan, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || utf8.RuneCountInString(p.Name) > 80 {
		return p, fmt.Errorf("请填写 1 至 80 字的方案名")
	}
	if err := p.Input.validateScope(true); err != nil {
		return p, err
	}
	p.ID = uuid.NewSHA1(uuid.NameSpaceOID, []byte(p.Input.Agent+"\x00"+p.Name)).String()
	p.Input.Candidate = ""
	if len(p.Input.Slots) == 0 {
		p.Input.Slots = nil
	}
	s.plans.mu.Lock()
	defer s.plans.mu.Unlock()
	if s.plans.cancel != nil && s.plans.state.ID == p.ID {
		return p, fmt.Errorf("请等待此方案运行完成后再修改")
	}
	err := s.Store.transaction(ctx, func(tx *sql.Tx) error {
		if err := agentExists(ctx, tx, p.Input.Agent); err != nil {
			return err
		}
		return putRecord(ctx, tx, "plan", p.ID, p)
	})
	return p, err
}
func (s *Service) PlanStatus(ctx context.Context, id string) (PlanStatus, error) {
	s.plans.mu.Lock()
	defer s.plans.mu.Unlock()
	if s.plans.state.ID == id && s.plans.state.Run != "" {
		return s.plans.state, nil
	}
	st, err := stored[PlanStatus](ctx, s.Store.db, "plan_run", id)
	if errors.Is(err, sql.ErrNoRows) {
		return PlanStatus{ID: id, State: "idle"}, nil
	}
	if st.State == "running" {
		st.State, st.Message = "interrupted", "服务已重启，可以重新运行方案"
	}
	return st, err
}
func (s *Service) stopPlan() {
	s.plans.mu.Lock()
	cancel, done := s.plans.cancel, s.plans.done
	s.plans.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}
func (s *Service) StartPlan(ctx context.Context, req PlanRequest) (PlanStatus, error) {
	w := &s.plans
	w.mu.Lock()
	defer w.mu.Unlock()
	if req.Mode != "inventory" && req.Mode != "capture" && req.Mode != "resume" {
		return PlanStatus{}, fmt.Errorf("请选择库存计算、采集并计算或复核后继续")
	}
	if w.cancel != nil {
		if w.state.ID == req.ID {
			return w.state, nil
		}
		return PlanStatus{}, fmt.Errorf("当前档案已有方案正在运行")
	}
	p, err := stored[BuildPlan](ctx, s.Store.db, "plan", req.ID)
	if err != nil {
		return PlanStatus{}, err
	}
	st := PlanStatus{ID: p.ID, Run: uuid.NewString(), State: "running", Stage: "准备"}
	if req.Mode == "resume" {
		old, err := stored[PlanStatus](ctx, s.Store.db, "plan_run", p.ID)
		if err != nil || old.State != "review" {
			return st, fmt.Errorf("此方案没有等待复核的采集")
		}
		st.Run, st.Visited, st.Skipped, st.Observed = old.Run, old.Visited, old.Skipped, old.Observed
		st.Opened = old.Opened
		st.CaptureMetrics = old.CaptureMetrics
	}
	if err = s.Store.transaction(ctx, func(tx *sql.Tx) error { return putRecord(ctx, tx, "plan_run", p.ID, st) }); err != nil {
		return st, err
	}
	runCtx, cancel := context.WithCancel(context.Background())
	w.state, w.cancel, w.done = st, cancel, make(chan struct{})
	go func() {
		err := s.runPlan(runCtx, p, req.Mode, &st)
		cancel()
		if err != nil {
			st.State, st.Message = "failed", err.Error()
		}
		st.Position, st.PageEnd = 0, 0
		w.mu.Lock()
		defer w.mu.Unlock()
		if err := s.Store.transaction(context.Background(), func(tx *sql.Tx) error { return putRecord(context.Background(), tx, "plan_run", p.ID, st) }); err != nil {
			st.State, st.Message = "failed", "方案运行记录保存失败："+err.Error()
		}
		w.state, w.cancel = st, nil
		close(w.done)
	}()
	return w.state, nil
}
func (s *Service) publishPlan(st PlanStatus) {
	s.plans.mu.Lock()
	defer s.plans.mu.Unlock()
	s.plans.state = st
}

func (s *Service) planScope(ctx context.Context, p BuildPlan) (planEvidence, string, error) {
	var ev planEvidence
	roster, err := readMeta[SyncSummary](ctx, s.Store.db, "roster")
	if err != nil {
		return ev, "", err
	}
	worn, err := scanDiscs(ctx, s.Store.db, "WHERE owner=?", p.Input.Agent)
	if err != nil {
		return ev, "", err
	}
	ev.Sets = slices.Clone(p.Input.Sets)
	layout, err := p.Input.setLayout(worn)
	if err != nil {
		return ev, "", err
	}
	if layout.limits != nil {
		if len(ev.Sets) == 0 {
			ev.Sets = slices.Sorted(maps.Keys(layout.limits))
		} else {
			ev.Sets = slices.DeleteFunc(ev.Sets, func(name string) bool { return layout.limits[name] == 0 })
		}
	}
	if len(ev.Sets) == 0 {
		return ev, "", fmt.Errorf("自动采集需要允许的套装，或可确定的完整套装组合")
	}
	type equipped struct{ ID, Signature string }
	equipment := make([]equipped, 0, len(worn))
	for _, d := range worn {
		equipment = append(equipment, equipped{d.ID, d.fingerprint()})
	}
	raw, err := json.Marshal([]any{p, roster.UID, equipment})
	ev.Signature = fmt.Sprintf("%x", sha256.Sum256(raw))
	return ev, roster.UID, err
}
func (s *Service) runPlan(ctx context.Context, p BuildPlan, mode string, st *PlanStatus) error {
	in := p.Input
	if mode != "inventory" {
		if in.Rarity != "" && in.Rarity != "S" {
			return fmt.Errorf("游戏采集仅打开 15 级 S 盘")
		}
		in.MinLevel = 15
		ev, uid, err := s.planScope(ctx, p)
		if err != nil {
			return err
		}
		if mode == "resume" {
			last, err := stored[planEvidence](ctx, s.Store.db, "plan_evidence", p.ID)
			if err != nil {
				return err
			}
			if last.Signature != ev.Signature {
				return fmt.Errorf("方案或角色装备已改变，请重新采集")
			}
			ev = last
		} else {
			if err = s.collectPlan(ctx, in, uid, &ev, st); err != nil {
				return err
			}
			if err = s.Store.transaction(ctx, func(tx *sql.Tx) error { return putRecord(ctx, tx, "plan_evidence", p.ID, ev) }); err != nil {
				return err
			}
		}
		seen := map[string]bool{}
		for _, item := range ev.Items {
			if item.ID != "" {
				seen[item.ID] = true
			}
		}
		var ids, review []string
		for _, item := range ev.Items {
			id := item.ID
			if id == "" {
				scan, err := s.Store.Review(ctx, item.Image)
				if err != nil {
					return err
				}
				if scan.Status != "saved" || scan.Disc == nil {
					review = append(review, item.Image)
					continue
				}
				d := *scan.Disc
				if d.Slot != item.Slot || !slices.Contains(ev.Sets, d.Set) {
					return fmt.Errorf("复核后的盘面与已确认的游戏槽位或套装不符")
				}
				// Manual confirmation can give two identical sleeves one tentative
				// ID. Reconcile each observed grid position with the entire pass.
				if seen[d.ID] {
					d.ID, d.Owner, d.Image = "", "", item.Image
					if scan.Badge != nil {
						d.Unverified = *scan.Badge
					} else {
						d.Unverified = scan.Disc.Owner != "" || scan.Disc.Unverified
					}
					scan.Disc = &d
					scan, err = s.persistObservation(ctx, Image{ID: item.Image}, scan, seen, "")
					if err != nil {
						return err
					}
				}
				id = scan.Disc.ID
			}
			seen[id] = true
			if len(in.IDs) == 0 || slices.Contains(in.IDs, id) {
				ids = append(ids, id)
			}
		}
		if len(review) > 0 {
			st.State, st.Stage, st.Reviews = "review", "等待核对截图", review
			return nil
		}
		current, _, err := s.planScope(ctx, p)
		if err != nil {
			return err
		}
		if current.Signature != ev.Signature {
			return fmt.Errorf("采集期间角色装备或库存档案发生变化，请重新执行方案")
		}
		if len(ids) == 0 {
			return fmt.Errorf("本轮采集范围内没有符合条件的盘")
		}
		in.IDs = ids
		in.capture = st.captureSummary()
	}
	st.Stage = "计算配装"
	s.publishPlan(*st)
	r, err := s.Optimize(ctx, in, func(p SearchProgress) {
		st.Search = &p
		s.publishPlan(*st)
	})
	if err != nil {
		return err
	}
	st.State, st.Stage, st.ReportID = "complete", "完成", r.ReportID
	return nil
}

func (s *Service) collectPlan(ctx context.Context, in AnalysisInput, uid string, ev *planEvidence, st *PlanStatus) error {
	s.gameMu.Lock()
	defer s.gameMu.Unlock()
	start := time.Now()
	defer func() { st.ElapsedMS = time.Since(start).Milliseconds() }()
	b := visionBatch{service: s}
	defer b.close()
	st.Stage = "核对窗口并筛选套装"
	s.publishPlan(*st)
	var reply struct{}
	if err := b.call(ctx, "inventory_filter", map[string]any{"sets": ev.Sets, "uid": uid}, &reply); err != nil {
		return err
	}
	slots := in.Slots
	if len(slots) == 0 {
		slots = []int{1, 2, 3, 4, 5, 6}
	}
	for _, slot := range slots {
		st.Slot, st.Stage, st.Position, st.PageEnd = slot, "读取驱动盘", 0, 0
		s.publishPlan(*st)
		if err := b.call(ctx, "inventory_slot", map[string]int{"slot": slot}, &reply); err != nil {
			return err
		}
		scope := ScanRangeInput{Sets: ev.Sets, Slot: slot, Rarity: in.Rarity, MinLevel: in.MinLevel, AllPages: true, Mode: "foreground", strict: true}
		scope.progress = func(index, end int) {
			st.Position, st.PageEnd = index, end
			st.ElapsedMS = time.Since(start).Milliseconds()
			s.publishPlan(*st)
		}
		result, err := s.scanRange(ctx, scope, b.call)
		st.Opened += result.Opened
		st.OCRReads += result.OCRReads
		st.CacheHits += result.CacheHits
		if err != nil {
			return err
		}
		if result.Stopped != "" {
			return fmt.Errorf("%d 号位采集中断：%s", slot, result.Stopped)
		}
		for _, item := range result.Items {
			st.Visited++
			if item.Status == "skipped" {
				st.Skipped++
				continue
			}
			rec := observedSleeve{Slot: slot, Image: item.Image}
			if item.Status == "saved" && item.Disc != nil {
				rec.ID = item.Disc.ID
			}
			if rec.Image == "" {
				return fmt.Errorf("%d 号位第 %d 张缺少采集证据", slot, item.Index)
			}
			ev.Items = append(ev.Items, rec)
			st.Observed++
		}
	}
	return nil
}
