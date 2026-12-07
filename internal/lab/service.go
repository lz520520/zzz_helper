package lab

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"zzz_helper/modules/zzz/models"
)

//go:embed vision.py
var visionWorker string

//go:embed roster.py
var rosterWorker string

// Send the embedded source before the request. Passing an entire worker to -c
// exceeds the Windows command-line limit as the vision rules grow.
const pythonBootstrap = "import json,sys;exec(compile(json.loads(sys.stdin.readline()),'<zzz-helper>','exec'))"

type Service struct {
	plans       planWorker
	Store       *Store
	profileID   string
	Catalog     *Catalog
	python      string
	ocrSlot     chan struct{}
	gameMu      sync.Mutex
	watchMu     sync.Mutex
	watch       WatchState
	cancelWatch context.CancelFunc
	account     accountSession
}

func NewService(s *Store, c *Catalog, python string) *Service {
	if python == "" {
		relative := ".venv/bin/python"
		if runtime.GOOS == "windows" {
			relative = ".venv/Scripts/python.exe"
		}
		if p, e := filepath.Abs(relative); e == nil {
			if _, err := os.Stat(p); err == nil {
				python = p
			}
		}
		if python == "" {
			python = "python"
		}
	}
	return &Service{Store: s, Catalog: c, python: python, ocrSlot: make(chan struct{}, 1)}
}
func (s *Service) helper(ctx context.Context, op string, in, out any) error {
	source := visionWorker
	timeout := time.Minute
	if op == "inventory_filter" || op == "inventory_slot" {
		timeout = 3 * time.Minute
	}
	if op == "roster" || op == "account_profile" {
		source = rosterWorker
		timeout = 5 * time.Minute
	}
	if op == "ocr" {
		select {
		case s.ocrSlot <- struct{}{}:
			defer func() { <-s.ocrSlot }()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, s.python, "-X", "utf8", "-c", pythonBootstrap, op)
	header, _ := json.Marshal(source)
	cmd.Stdin = io.MultiReader(bytes.NewReader(header), bytes.NewReader([]byte{'\n'}), bytes.NewReader(body))
	if op == "roster" {
		cmd.Stderr = &progressWriter{publish: s.setRosterProgress}
	}
	raw, err := cmd.Output()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("本地 %s 组件启动失败，请按 requirements.txt 安装依赖并核对 Python 路径：%w", op, err)
	}
	return decodeHelperReply(op, raw, out)
}

func decodeHelperReply(op string, raw []byte, out any) error {
	var status struct {
		Error        string `json:"error"`
		LoginExpired bool   `json:"loginExpired"`
	}
	if err := json.Unmarshal(raw, &status); err != nil {
		return fmt.Errorf("本地 %s 返回了无效数据", op)
	}
	if (op == "roster" || op == "account_profile") && status.LoginExpired {
		return errLoginExpired
	}
	if status.Error != "" {
		return fmt.Errorf("%s", status.Error)
	}
	return json.Unmarshal(raw, out)
}

type Workspace struct {
	MoveVariants    map[string][]string                 `json:"moveVariants,omitempty"`
	SetTriggers     map[string]*models.FourPieceTrigger `json:"setTriggers,omitempty"`
	TriggerSettings []EquipmentTriggerSetting           `json:"triggerSettings,omitempty"`
	Plans           []BuildPlan                         `json:"plans"`
	ProfileID       string                              `json:"profileId"`
	SetDescriptions map[string]SetDescription           `json:"setDescriptions,omitempty"`
	Rules           []SetRule                           `json:"rules"`
	Agents          []Agent                             `json:"agents"`
	Discs           []Disc                              `json:"discs"`
	Weights         []Weights                           `json:"weights"`
	History         []Report                            `json:"history"`
	Reviews         []ReviewSummary                     `json:"reviews"`
	AgentNames      []string                            `json:"agentNames"`
	EngineNames     []string                            `json:"engineNames"`
	EngineRules     []models.WeaponEngineInfo           `json:"engineRules"`
	Sets            []string                            `json:"sets"`
	Stats           []StatDef                           `json:"stats"`
	Moves           []string                            `json:"moves"`
	Watch           WatchState                          `json:"watch"`
	Account         AccountState                        `json:"account"`
}

func (s *Service) Workspace(ctx context.Context) (Workspace, error) {
	w := Workspace{ProfileID: s.profileID, Stats: StatDefs, Moves: Moves, Watch: s.WatchStatus(), Account: s.accountState(ctx), EngineRules: s.Catalog.Engines}
	w.MoveVariants = moveVariants
	for _, a := range s.Catalog.Agents {
		w.AgentNames = append(w.AgentNames, a.Name)
	}
	for _, a := range s.Catalog.Engines {
		w.EngineNames = append(w.EngineNames, a.Name)
	}

	err := s.Store.transaction(ctx, func(tx *sql.Tx) (err error) {
		catalog, err := s.catalogFor(ctx, tx)
		if err != nil {
			return err
		}
		if w.Sets, err = knownSetNames(ctx, tx, catalog.Sets); err != nil {
			return err
		}
		w.SetDescriptions = catalog.SetDescriptions
		if w.TriggerSettings, err = catalog.triggerSettings(ctx, tx); err != nil {
			return err
		}
		w.SetTriggers = map[string]*models.FourPieceTrigger{}
		for _, set := range catalog.Sets {
			for key, t := range set.Triggers() {
				w.SetTriggers[key] = t
			}
		}
		if w.Plans, err = listRecords[BuildPlan](ctx, tx, "plan"); err != nil {
			return err
		}
		if w.Rules, err = listRecords[SetRule](ctx, tx, "rule"); err != nil {
			return err
		}
		if w.Agents, err = listRecords[Agent](ctx, tx, "agent"); err != nil {
			return err
		}
		if w.Discs, err = scanDiscs(ctx, tx, ""); err != nil {
			return err
		}
		worn := equippedSlots(w.Discs)
		if w.Weights, err = catalog.weightProfiles(ctx, tx, w.Agents); err != nil {
			return err
		}
		for i := range w.Agents {
			a := &w.Agents[i]
			a.Recorded, a.Skills, a.PanelStats = nil, nil, nil
			a.PotentialStages = nil
			a.EffectiveHits = a.EffectivePlan.countHits(worn[a.Name])
		}
		if err = fillDiscIcons(ctx, tx, w.Discs); err != nil {
			return err
		}
		if w.Reviews, err = reviewList(ctx, tx); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT json_extract(body,'$.id'),json_extract(body,'$.agent'),json_extract(body,'$.kind'),json_extract(body,'$.at'),json_extract(body,'$.gainPct') FROM lab_record WHERE kind='report' ORDER BY julianday(json_extract(body,'$.at')) DESC, key DESC LIMIT 80`)
		if err != nil {
			return err
		}
		defer rows.Close()
		w.History = []Report{}
		for rows.Next() {
			var r Report
			if err = rows.Scan(&r.ID, &r.Agent, &r.Kind, &r.At, &r.GainPct); err != nil {
				return err
			}
			w.History = append(w.History, r)
		}
		return rows.Err()
	})
	return w, err
}
func (s *Store) Report(ctx context.Context, id string) (SavedReport, error) {
	var r SavedReport
	var raw []byte
	err := s.db.QueryRowContext(ctx, "SELECT body FROM lab_record WHERE kind='report' AND key=?", id).Scan(&raw)
	if err == nil {
		err = json.Unmarshal(raw, &r)
	}
	if result := r.Result; err == nil && result != nil {
		inferSlotUpgrades(result.Baseline.Discs)
		if result.Alternative != nil {
			inferSlotUpgrades(result.Alternative.Discs)
		}
		for _, member := range result.TeamLoadouts {
			inferSlotUpgrades(member.Discs)
		}
	}
	if err == nil && r.Result != nil && r.Result.Pool != nil && r.Result.Pool.BySet == nil {
		r.Result.Pool.summarizeSets(r.Result.Input, r.Result.Baseline.Sets)
	}
	// Older reports recorded only the original gains. They are also exact for
	// a recommendation that kept the same six disc instances in that snapshot.
	if result := r.Result; err == nil && result != nil && result.Alternative != nil && len(result.AlternativeRolls) == 0 &&
		result.Baseline.Score > 0 && result.Alternative.Slots == result.Baseline.Slots && result.Alternative.Score == result.Baseline.Score {
		result.AlternativeRolls = result.Rolls
	}
	return r, err
}
func (s *Store) DeleteDisc(ctx context.Context, id string) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE lab_image SET review='' WHERE json_extract(nullif(review,''),'$.disc.id')=?`, id); err != nil {
			return err
		}
		r, err := tx.ExecContext(ctx, "DELETE FROM lab_disc WHERE id=?", id)
		if err != nil {
			return err
		}
		n, err := r.RowsAffected()
		if n == 0 {
			return errors.New("未找到驱动盘")
		}
		return err
	})
}
