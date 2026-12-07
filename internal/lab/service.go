package lab

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sync"
	"time"
	"zzz_helper/modules/zzz/models"
)

type Service struct {
	plans       planWorker
	Store       *Store
	profileID   string
	Catalog     *Catalog
	ocrSlot     chan struct{}
	gameMu      sync.Mutex
	watchMu     sync.Mutex
	watch       WatchState
	cancelWatch context.CancelFunc
	account     accountSession
}

func NewService(s *Store, c *Catalog) *Service {
	return &Service{Store: s, Catalog: c, ocrSlot: make(chan struct{}, 1)}
}
func (s *Service) helper(ctx context.Context, op string, in, out any) error {
	if op == "roster" || op == "account_profile" {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		return s.recordCall(ctx, op, in.(map[string]any), out)
	}
	b := visionBatch{service: s}
	defer b.close()
	return b.call(ctx, op, in, out)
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
