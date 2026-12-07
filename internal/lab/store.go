package lab

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

type Store struct {
	db            *sql.DB
	path          string
	userConfigDir string
}
type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
CREATE TABLE IF NOT EXISTS lab_record (kind TEXT NOT NULL, key TEXT NOT NULL, body TEXT NOT NULL, PRIMARY KEY(kind,key));
CREATE TABLE IF NOT EXISTS lab_login (id INTEGER PRIMARY KEY CHECK(id=1), revision TEXT NOT NULL, sealed BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS lab_disc (id TEXT PRIMARY KEY, owner TEXT NOT NULL DEFAULT '', slot INTEGER NOT NULL CHECK(slot BETWEEN 1 AND 6), signature TEXT NOT NULL, body TEXT NOT NULL);
CREATE UNIQUE INDEX IF NOT EXISTS lab_equipment ON lab_disc(owner,slot) WHERE owner!='';
CREATE INDEX IF NOT EXISTS lab_signature ON lab_disc(signature);
CREATE TABLE IF NOT EXISTS lab_image (id TEXT PRIMARY KEY, mime TEXT NOT NULL, data BLOB NOT NULL, created TEXT NOT NULL, review TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS lab_art (id TEXT PRIMARY KEY, url TEXT NOT NULL, data BLOB);
`)
	// Older plans kept the last completed capture alongside, rather than inside,
	// its report. Preserve that evidence before a subsequent run replaces it.
	if err == nil {
		_, err = db.Exec(`UPDATE lab_record AS report SET body=json_set(report.body,'$.result.capture',
			json_object('visited',json_extract(run.body,'$.visited'),'opened',json_extract(run.body,'$.opened'),
			'skipped',json_extract(run.body,'$.skipped'),'observed',json_extract(run.body,'$.observed')))
			FROM lab_record AS run WHERE run.kind='plan_run' AND json_extract(run.body,'$.state')='complete'
			AND json_extract(run.body,'$.observed')>0 AND report.kind='report' AND report.key=json_extract(run.body,'$.reportId')
			AND json_type(report.body,'$.result')='object' AND json_type(report.body,'$.result.capture') IS NULL
			AND json_type(report.body,'$.result.pool') IS NULL`)
	}
	// A matching roster revision is an exact source for properties omitted
	// from older reports. Never substitute a more recent agent's training.
	if err == nil {
		_, err = db.Exec(`UPDATE lab_record AS report SET body=json_set(report.body,
			'$.result.agent.panelStats',json_extract(agent.body,'$.panelStats'))
			FROM lab_record AS agent WHERE report.kind='report' AND agent.kind='agent'
			AND agent.key=json_extract(report.body,'$.result.agent.name')
			AND json_extract(agent.body,'$.updated')=json_extract(report.body,'$.result.agent.updated')
			AND json_extract(agent.body,'$.updated')!='' AND json_array_length(agent.body,'$.panelStats')>0
			AND json_type(report.body,'$.result.agent.panelStats') IS NULL`)
	}
	userConfigDir, _ := os.UserConfigDir()
	s := &Store{db: db, path: path, userConfigDir: userConfigDir}
	if err == nil {
		err = s.migrateLegacy(filepath.Join(filepath.Dir(filepath.Dir(path)), "cache"))
	}
	if err == nil {
		ctx := context.Background()
		err = s.transaction(ctx, func(tx *sql.Tx) error {
			var migrated bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM lab_record WHERE kind='meta' AND key='disc-signature-v2')").Scan(&migrated); err != nil || migrated {
				return err
			}
			discs, err := scanDiscs(ctx, tx, "")
			if err != nil {
				return err
			}
			for _, d := range discs {
				if err = putDisc(ctx, tx, d); err != nil {
					return err
				}
			}
			return putRecord(ctx, tx, "meta", "disc-signature-v2", true)
		})
	}
	if err == nil {
		ctx := context.Background()
		err = s.transaction(ctx, func(tx *sql.Tx) error { return restoreArchivedOrders(ctx, tx) })
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }
func (s *Store) transaction(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func listRecords[T any](ctx context.Context, q queryer, kind string) ([]T, error) {
	rows, err := q.QueryContext(ctx, "SELECT body FROM lab_record WHERE kind=? ORDER BY key", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var raw []byte
		var v T
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func putRecord(ctx context.Context, tx *sql.Tx, kind, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO lab_record(kind,key,body) VALUES(?,?,?) ON CONFLICT(kind,key) DO UPDATE SET body=excluded.body", kind, key, string(b))
	return err
}

func scanDiscs(ctx context.Context, q queryer, where string, args ...any) ([]Disc, error) {
	return queryDiscs(ctx, q, where+" ORDER BY slot,id", args...)
}

func queryDiscs(ctx context.Context, q queryer, clause string, args ...any) ([]Disc, error) {
	rows, err := q.QueryContext(ctx, "SELECT id,owner,body FROM lab_disc "+clause, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Disc{}
	for rows.Next() {
		var d Disc
		var id, owner, body string
		if err = rows.Scan(&id, &owner, &body); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(body), &d); err != nil {
			return nil, err
		}
		d.ID = id
		d.Owner = owner
		d.inferUpgrades()
		out = append(out, d)
	}
	return out, rows.Err()
}

// Scanned inventory can share the official art supplied by another piece of the same set.
func fillDiscIcons(ctx context.Context, q queryer, discs []Disc) error {
	sets := make(map[string]string)
	for _, d := range discs {
		if d.Icon == "" {
			sets[d.Set] = ""
		}
	}
	if len(sets) == 0 {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT json_extract(body,'$.set'), max(json_extract(body,'$.icon'))
		FROM lab_disc WHERE json_extract(body,'$.icon') <> '' GROUP BY json_extract(body,'$.set')`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var set, icon string
		if err := rows.Scan(&set, &icon); err != nil {
			return err
		}
		sets[set] = icon
	}
	for i := range discs {
		if discs[i].Icon == "" {
			discs[i].Icon = sets[discs[i].Set]
		}
	}
	return rows.Err()
}

type DiscFilter struct {
	Query    string `json:"query,omitempty"`
	Rarity   string `json:"rarity,omitempty"`
	Owner    string `json:"owner,omitempty"`
	Status   string `json:"status,omitempty" jsonschema:"free, equipped, or unverified"`
	Main     string `json:"main,omitempty"`
	Sub      string `json:"sub,omitempty"`
	MinLevel *int   `json:"minLevel,omitempty"`
	MaxLevel *int   `json:"maxLevel,omitempty"`
	Agent    string `json:"agent,omitempty" jsonschema:"return only this agent's worn discs and confirmed free inventory"`
	Set      string `json:"set,omitempty"`
	Slot     int    `json:"slot,omitempty"`
	Offset   int    `json:"offset,omitempty"`
	Limit    int    `json:"limit,omitempty"`
}

func (s *Store) ListDiscs(ctx context.Context, in DiscFilter) ([]Disc, error) {
	page, err := s.DiscPage(ctx, in)
	return page.Discs, err
}

type DiscPage struct {
	Discs  []Disc `json:"discs"`
	Total  int    `json:"total"`
	Offset int    `json:"offset"`
}

func (s *Store) DiscPage(ctx context.Context, in DiscFilter) (page DiscPage, err error) {
	if in.Limit == 0 {
		in.Limit = 50
	}
	if in.Offset < 0 || in.Limit < 1 || in.Limit > 250 || in.Slot < 0 || in.Slot > 6 {
		return page, fmt.Errorf("槽位、偏移或页大小无效（每页 1–250）")
	}
	clauses := []string{"1=1"}
	var args []any
	add := func(expr string, values ...any) { clauses = append(clauses, expr); args = append(args, values...) }
	const free = "(owner='' AND coalesce(json_extract(body,'$.unverified'),0)=0)"
	if in.Agent != "" {
		add("(owner=? OR "+free+")", in.Agent)
	}
	if in.Owner != "" {
		add("owner=?", in.Owner)
	}
	if in.Set != "" {
		add("json_extract(body,'$.set')=?", in.Set)
	}
	if in.Slot != 0 {
		add("slot=?", in.Slot)
	}
	if in.Rarity != "" {
		add("coalesce(json_extract(body,'$.rarity'),'unknown')=?", in.Rarity)
	}
	if term := strings.TrimSpace(in.Query); term != "" {
		add("(instr(json_extract(body,'$.set'),?)>0 OR instr(id,?)>0 OR instr(owner,?)>0)", term, term, term)
	}
	switch in.Status {
	case "":
	case "free":
		add(free)
	case "equipped":
		add("owner<>''")
	case "unverified":
		add("json_extract(body,'$.unverified')=1")
	default:
		return page, fmt.Errorf("未知的佩戴状态")
	}
	for _, n := range []*int{in.MinLevel, in.MaxLevel} {
		if n != nil && (*n < 0 || *n > 15) {
			return page, fmt.Errorf("驱动盘等级范围为 0–15")
		}
	}
	if in.MinLevel != nil && in.MaxLevel != nil && *in.MinLevel > *in.MaxLevel {
		return page, fmt.Errorf("最低等级不能大于最高等级")
	}
	if in.MinLevel != nil {
		add("json_extract(body,'$.level')>=?", *in.MinLevel)
	}
	if in.MaxLevel != nil {
		add("json_extract(body,'$.level')<=?", *in.MaxLevel)
	}
	if in.Main != "" {
		add("EXISTS(SELECT 1 FROM json_each(body,'$.main') WHERE key=?)", in.Main)
	}
	if in.Sub != "" {
		add("EXISTS(SELECT 1 FROM json_each(body,'$.sub') WHERE key=?)", in.Sub)
	}
	where := " WHERE " + strings.Join(clauses, " AND ")
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM lab_disc"+where, args...).Scan(&page.Total); err != nil {
			return err
		}
		page.Offset = in.Offset
		var err error
		page.Discs, err = queryDiscs(ctx, tx, where+" ORDER BY slot,id LIMIT ? OFFSET ?", append(args, in.Limit, page.Offset)...)
		if err != nil {
			return err
		}
		return fillDiscIcons(ctx, tx, page.Discs)
	})
	return page, err
}
func readStoredAgent(ctx context.Context, tx *sql.Tx, name string) (Agent, error) {
	var raw []byte
	var a Agent
	if err := tx.QueryRowContext(ctx, "SELECT body FROM lab_record WHERE kind='agent' AND key=?", name).Scan(&raw); err != nil {
		return a, err
	}
	err := json.Unmarshal(raw, &a)
	return a, err
}

func (s *Store) Agent(ctx context.Context, name string) (Agent, error) {
	var a Agent
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		var err error
		if a, err = readStoredAgent(ctx, tx, name); err != nil {
			return err
		}
		formatSkills(a.Skills, true)
		if a.EffectivePlan != nil {
			ds, err := scanDiscs(ctx, tx, "WHERE owner=?", name)
			if err != nil {
				return err
			}
			a.EffectiveHits = a.EffectivePlan.countHits(equippedSlots(ds)[name])
		}
		return nil
	})
	return a, err
}

func putDisc(ctx context.Context, tx *sql.Tx, d Disc) error {
	d.Set = strings.TrimSpace(d.Set)
	id, owner := d.ID, d.Owner
	d.ID = ""
	d.Owner = ""
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO lab_disc(id,owner,slot,signature,body) VALUES(?,?,?,?,?)
	ON CONFLICT(id) DO UPDATE SET owner=excluded.owner,slot=excluded.slot,signature=excluded.signature,body=excluded.body`, id, owner, d.Slot, d.fingerprint(), string(b))
	return err
}

func agentExists(ctx context.Context, q queryer, name string) error {
	var found int
	if err := q.QueryRowContext(ctx, "SELECT 1 FROM lab_record WHERE kind='agent' AND key=?", name).Scan(&found); errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("未找到代理人 %q", name)
	} else {
		return err
	}
}

func (s *Store) SaveAgent(ctx context.Context, a Agent) (Agent, error) {
	a.EffectivePlan, a.EffectiveHits = nil, nil
	a.PotentialMax, a.PotentialStages = nil, nil
	a.Updated = now()
	a.Name = strings.TrimSpace(a.Name)
	if err := a.validate(); err != nil {
		return a, err
	}
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		// Account evidence is refreshed only by the roster synchronizer.
		var raw []byte
		err := tx.QueryRowContext(ctx, "SELECT body FROM lab_record WHERE kind='agent' AND key=?", a.Name).Scan(&raw)
		if err == nil {
			var old Agent
			if err = json.Unmarshal(raw, &old); err != nil {
				return err
			}
			a.GameID = old.GameID
			a.Potential = old.Potential
			a.PotentialMax, a.PotentialStages = old.PotentialMax, old.PotentialStages
			a.Panel = old.Panel
			a.Skills = old.Skills
			a.ShortName, a.Faction, a.Rarity = old.ShortName, old.Faction, old.Rarity
			a.Portrait, a.Banner, a.PanelStats = old.Portrait, old.Banner, old.PanelStats
			if a.Engine == old.Engine {
				a.EngineLevel, a.EngineIcon, a.EngineRarity = old.EngineLevel, old.EngineIcon, old.EngineRarity
				a.EngineLevelKnown, a.EnginePromotion = old.EngineLevelKnown, old.EnginePromotion
				a.EngineDetail = old.EngineDetail
				if a.EngineRank != old.EngineRank && a.EngineDetail != nil {
					a.EngineDetail.Title, a.EngineDetail.Description = "", ""
				}
			} else {
				a.EngineIcon, a.EngineRarity = "", ""
				a.EngineDetail = nil
			}
			a.Recorded = old.Recorded
			a.EffectivePlan = old.EffectivePlan
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return putRecord(ctx, tx, "agent", a.Name, a)
	})
	return a, err
}

type DiscInput struct {
	Disc     Disc `json:"disc"`
	Distinct bool `json:"distinct,omitempty" jsonschema:"create a separate physical copy even when its attributes match"`
}

func saveDisc(ctx context.Context, tx *sql.Tx, in DiscInput) (Disc, error) {
	return reconcileDisc(ctx, tx, in, nil, "")
}

// A traversal reserves each physical copy once. preferred is a previous association
// with the same observed image, never evidence that two grid positions are one copy.
func reconcileDisc(ctx context.Context, tx *sql.Tx, in DiscInput, seen map[string]bool, preferred string) (Disc, error) {
	d := in.Disc
	d.Set = strings.TrimSpace(d.Set)
	if d.Sub == nil {
		d.Sub = Stats{}
	}
	if err := d.validate(); err != nil {
		return d, err
	}
	if d.Image != "" {
		var n int
		if err := tx.QueryRowContext(ctx, "SELECT 1 FROM lab_image WHERE id=?", d.Image).Scan(&n); err != nil {
			return d, fmt.Errorf("未找到截图")
		}
	}
	if d.ID != "" {
		old, err := scanDiscs(ctx, tx, "WHERE id=?", d.ID)
		if err != nil {
			return d, err
		}
		if len(old) != 1 {
			return d, fmt.Errorf("未找到驱动盘实例")
		}
		d.Owner = old[0].Owner
		if old[0].Set == d.Set {
			d.Icon = old[0].Icon
			if d.Rarity == "" {
				d.Rarity = old[0].Rarity
			}
			d.inheritAffixes(old[0])
		}
		d.Unverified = old[0].Unverified
		d.LastOwner = old[0].LastOwner
		if d.Image == "" {
			d.Image = old[0].Image
		}
	} else {
		if !in.Distinct {
			matches, err := scanDiscs(ctx, tx, "WHERE signature=?", d.fingerprint())
			if err != nil {
				return d, err
			}
			best := -1
			bestMatch := incompatibleCopy
			matchIndex := -1
			wearers := 0
			for i, m := range matches {
				match := d.copyMatch(m)
				if match == incompatibleCopy {
					continue
				}
				if m.Owner != "" {
					wearers++
				}
				if seen[m.ID] {
					continue
				}
				rank := 0
				switch {
				case d.Owner != "":
					if m.Owner == d.Owner {
						rank = 4
					} else if m.Owner == "" {
						rank = 2
					} else {
						continue
					}
				case d.Image == "":
					rank = 0
				case m.LastOwner != "" && m.Owner == "":
					rank = 1 // Unseen since removal. Today's badge or loose sleeve resolves its status.
				case d.Unverified == (m.Owner != "" || m.Unverified):
					rank = 3
				default:
					continue
				}
				rank *= 4
				if preferred == m.ID || m.Image == d.Image && d.Image != "" {
					rank += 2
				}
				if match > bestMatch || match == bestMatch && rank > best {
					bestMatch, best, matchIndex = match, rank, i
				}
			}
			if best >= 0 {
				m := matches[matchIndex]
				if d.Owner == "" && d.Image == "" {
					if len(d.SubOrder.Game) == 0 && len(d.SubOrder.Roster) == 0 {
						return m, nil
					}
					m.inheritAffixes(d)
					return m, putDisc(ctx, tx, m)
				}
				if d.Owner == "" && d.Unverified && m.Owner != "" && wearers > 1 {
					return m, nil
				}
				d.ID = m.ID
				if d.Owner == "" {
					d.Owner = m.Owner
				}
				if d.Image == "" {
					d.Image = m.Image
				}
				if d.Rarity == "" {
					d.Rarity = m.Rarity
				}
				if d.Icon == "" {
					d.Icon = m.Icon
				}
				d.inheritAffixes(m)
			}
		}
		if d.ID == "" {
			d.ID = uuid.NewString()
		}
	}
	if d.Owner != "" {
		d.Unverified = false
		d.LastOwner = ""
		if err := agentExists(ctx, tx, d.Owner); err != nil {
			return d, err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE lab_disc SET owner='' WHERE owner=? AND slot=? AND id!=?", d.Owner, d.Slot, d.ID); err != nil {
			return d, err
		}
	}
	d.inferUpgrades()
	return d, putDisc(ctx, tx, d)
}

func (s *Store) SaveDisc(ctx context.Context, in DiscInput) (Disc, error) {
	var out Disc
	err := s.transaction(ctx, func(tx *sql.Tx) (err error) {
		out, err = saveDisc(ctx, tx, in)
		if err != nil || in.Disc.Image == "" {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE lab_image SET review=json_set(review,'$.status','saved','$.reason','','$.disc',json(?)) WHERE id=? AND review!=''`, discJSON(out), in.Disc.Image)
		return err
	})
	return out, err
}

type EquipInput struct {
	ID    string `json:"id"`
	Owner string `json:"owner" jsonschema:"agent name or empty to unequip"`
}

func (s *Store) Equip(ctx context.Context, in EquipInput) (Disc, error) {
	var out Disc
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		ds, err := scanDiscs(ctx, tx, "WHERE id=?", in.ID)
		if err != nil {
			return err
		}
		if len(ds) != 1 {
			return fmt.Errorf("未找到驱动盘")
		}
		out = ds[0]
		out.Owner = in.Owner
		out.Unverified = false
		out.LastOwner = ""
		if in.Owner != "" {
			if err = agentExists(ctx, tx, in.Owner); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE lab_disc SET owner='' WHERE owner=? AND slot=?", in.Owner, out.Slot); err != nil {
				return err
			}
		}
		return putDisc(ctx, tx, out)
	})
	return out, err
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func discJSON(d Disc) string { b, _ := json.Marshal(d); return string(b) }
