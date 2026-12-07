package lab

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"time"
)

const MaxImage = 12 << 20

type Image struct {
	ID   string `json:"id,omitempty"`
	MIME string `json:"mime,omitempty"`
	Data []byte `json:"data"`
}
type Scan struct {
	cached         bool
	OwnerAmbiguous bool    `json:"ownerAmbiguous,omitempty"`
	Badge          *bool   `json:"badge,omitempty"`
	Image          string  `json:"image"`
	Disc           *Disc   `json:"disc,omitempty"`
	Text           string  `json:"text"`
	Reason         string  `json:"reason,omitempty"`
	Confidence     float64 `json:"confidence"`
	Status         string  `json:"status"`
}
type ReviewSummary struct {
	Image  string `json:"image"`
	Reason string `json:"reason"`
}
type ScanInput struct {
	Unequipped bool   `json:"unequipped,omitempty" jsonschema:"set only if the source explicitly shows the disc is unequipped"`
	Image      string `json:"image,omitempty" jsonschema:"stored image ID; alternatively supply data"`
	Data       []byte `json:"data,omitempty" jsonschema:"base64 PNG or JPEG"`
	Owner      string `json:"owner,omitempty" jsonschema:"only set when the pictured owner is known"`
}
type Window struct {
	Running   bool `json:"running"`
	Minimized bool `json:"minimized"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
}
type Action struct {
	Key  string   `json:"key" jsonschema:"up, down, left, right, enter, escape, inventory, click, discs_next or discs_previous"`
	Mode string   `json:"mode,omitempty" jsonschema:"background for game window messages; foreground for input verified on the game window"`
	X    *float64 `json:"x,omitempty"`
	Y    *float64 `json:"y,omitempty"`
}

func imageInfo(b []byte) (Image, error) {
	if len(b) == 0 || len(b) > MaxImage {
		return Image{}, fmt.Errorf("图像不能为空或超过 12 MiB")
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 20000000 {
		return Image{}, fmt.Errorf("请提供有效的 PNG/JPEG 图片，最多 2000 万像素")
	}
	hash := sha256.Sum256(b)
	return Image{hex.EncodeToString(hash[:]), "image/" + kind, b}, nil
}
func insertImage(ctx context.Context, tx *sql.Tx, i Image) error {
	_, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO lab_image(id,mime,data,created) VALUES(?,?,?,?)", i.ID, i.MIME, i.Data, now())
	return err
}
func (s *Store) Image(ctx context.Context, id string) (Image, error) {
	out := Image{ID: id}
	err := s.db.QueryRowContext(ctx, "SELECT mime,data FROM lab_image WHERE id=?", id).Scan(&out.MIME, &out.Data)
	return out, err
}
func (s *Service) Detect(ctx context.Context) (Window, error) {
	var out Window
	err := s.helper(ctx, "detect", struct{}{}, &out)
	return out, err
}
func (s *Service) Action(ctx context.Context, in Action) (map[string]bool, error) {
	s.gameMu.Lock()
	defer s.gameMu.Unlock()
	out := map[string]bool{}
	err := s.helper(ctx, "action", in, &out)
	return out, err
}
func (s *Service) capture(ctx context.Context) (Image, error) {
	var img Image
	if err := s.helper(ctx, "capture", struct{}{}, &img); err != nil {
		return img, err
	}
	return imageInfo(img.Data)
}
func (s *Service) Capture(ctx context.Context) (Image, error) {
	img, err := s.capture(ctx)
	if err == nil {
		err = s.Store.transaction(ctx, func(tx *sql.Tx) error { return insertImage(ctx, tx, img) })
	}
	return img, err
}
func (s *Service) Scan(ctx context.Context, in ScanInput) (Scan, error) {
	var img Image
	var err error
	if in.Image != "" && len(in.Data) > 0 {
		return Scan{}, fmt.Errorf("请选择已有截图或上传图片")
	}
	if in.Image != "" {
		img, err = s.Store.Image(ctx, in.Image)
	} else if len(in.Data) > 0 {
		img, err = imageInfo(in.Data)
	} else {
		img, err = s.capture(ctx)
	}
	if err != nil {
		return Scan{}, err
	}
	return s.scanImage(ctx, s.helper, img, in.Owner, in.Unequipped, nil, nil, nil)
}
func (s *Service) scanImage(ctx context.Context, call visionCall, img Image, owner string, unequipped bool, previous *Scan, scope *ScanRangeInput, seen map[string]bool) (Scan, error) {
	var r Scan
	var cached []byte
	err := s.Store.db.QueryRowContext(ctx, "SELECT review FROM lab_image WHERE id=? AND review!=''", img.ID).Scan(&cached)
	if err == nil && owner == "" && !unequipped {
		err = json.Unmarshal(cached, &r)
		r.cached = err == nil
		if err == nil && r.Disc != nil && r.Disc.Level != 15 {
			return Scan{cached: true, Status: "skipped", Reason: "仅采集 15 级驱动盘"}, nil
		}
		if scope != nil && r.Disc != nil && !scope.matches(r.Disc) {
			if scope.strict && (r.Status == "review" || !slices.Contains(scope.Sets, r.Disc.Set) || r.Disc.Slot != scope.Slot) {
				r.Status, r.Reason = "review", "缓存盘面与游戏筛选不符，请核对截图"
				return s.persistObservation(ctx, img, r, nil, "")
			}
			r.Status, r.Reason = "skipped", "不符合采集范围"
		}
		if err != nil || r.Status != "saved" || r.Disc == nil {
			return r, err
		}
		if scope == nil {
			// Reopening a historical image must not undo a later roster sync.
			live, err := scanDiscs(ctx, s.Store.db, "WHERE id=?", r.Disc.ID)
			if err != nil {
				return r, err
			}
			if len(live) == 1 {
				r.Disc = &live[0]
				if r.OwnerAmbiguous {
					r.Disc.Owner = ""
					r.Disc.Unverified = true
				}
			} else {
				r.Status, r.Reason = "review", "原库存实例已移除，请核对截图"
				r.Disc.ID, r.Disc.Owner, r.Disc.LastOwner = "", "", ""
			}
			return r, nil
		}
		// It is a newly observed grid position. Reuse the OCR, then match
		// against today's inventory and the positions already seen in this pass.
		prior := r.Disc.ID
		if len(r.Disc.SubOrder.Game) == 0 && len(r.Disc.Sub) > 1 {
			// Older saved images have amounts but no row order. Only enrich a
			// reviewed record if the pixels confirm those same amounts.
			read, err := s.readDiscImage(ctx, call, img, scope)
			if err != nil {
				return r, err
			}
			if read.Reason == "" && read.Disc != nil && read.Disc.fingerprint() == r.Disc.fingerprint() {
				r.Disc.SubOrder.Game = read.Disc.SubOrder.Game
			}
			r.cached = read.cached
		}
		r.Disc.SubOrder.Roster = nil // The image only attests to the game order.
		badge := r.Disc.Unverified || r.Disc.Owner != ""
		if r.Badge != nil {
			badge = *r.Badge
		}
		r.Badge = &badge
		r.Disc.ID, r.Disc.Owner, r.Disc.LastOwner = "", "", ""
		r.Disc.Unverified, r.Disc.Image = badge, img.ID
		return s.persistObservation(ctx, img, r, seen, prior)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return r, err
	}
	r, err = s.readDiscImage(ctx, call, img, scope)
	if err != nil {
		return r, err
	}
	if r.Status == "skipped" {
		return r, nil
	}
	if scope != nil && r.Disc != nil && !scope.matches(r.Disc) {
		if scope.strict && (!slices.Contains(scope.Sets, r.Disc.Set) || r.Disc.Slot != scope.Slot || r.Reason != "") {
			r.Reason = "识别结果与游戏中已确认的筛选范围不符，请核对截图"
		} else {
			return Scan{Status: "skipped", Reason: "不符合采集范围"}, nil
		}
	}
	r.Image = img.ID
	r.Status = "review"
	if r.Disc != nil {
		badge := r.Disc.Unverified
		r.Badge = &badge
		r.Disc.Image = img.ID
		r.Disc.Owner = owner
		if owner != "" || unequipped {
			r.Disc.Unverified = false
		}
		if err = r.Disc.validate(); err != nil && r.Reason == "" {
			r.Reason = err.Error()
		}
	}
	// Do not archive arbitrary gameplay while observing an inventory.
	if previous != nil && r.Disc == nil {
		r.Status = "skipped"
		return r, nil
	}
	if previous != nil && previous.Disc != nil && r.Disc != nil && previous.Disc.fingerprint() == r.Disc.fingerprint() && slices.Equal(previous.Disc.SubOrder.Game, r.Disc.SubOrder.Game) && previous.Reason == r.Reason && previous.Disc.Unverified == r.Disc.Unverified {
		r.Image = previous.Image
		r.Status = "unchanged"
		return r, nil
	}
	r, err = s.persistObservation(ctx, img, r, seen, "")
	if previous != nil && err == nil {
		*previous = r
	}
	return r, err
}

func (s *Service) readDiscImage(ctx context.Context, call visionCall, img Image, scope *ScanRangeInput) (Scan, error) {
	catalog, err := s.EffectiveSets(ctx)
	if err != nil {
		return Scan{}, err
	}
	sets, err := knownSetNames(ctx, s.Store.db, catalog)
	if err != nil {
		return Scan{}, err
	}
	request := map[string]any{"stats": StatDefs, "sets": sets}
	if scope != nil {
		request["captureId"], request["inventoryDetail"] = img.ID, true
		if scope.readingKey != "" {
			return s.inventoryOCR(ctx, call, img.ID, *scope, sets, request)
		}
	} else {
		request["data"] = img.Data
	}
	var r Scan
	err = call(ctx, "ocr", request, &r)
	return r, err
}

func (s *Service) persistObservation(ctx context.Context, img Image, r Scan, seen map[string]bool, preferred string) (Scan, error) {
	err := s.Store.transaction(ctx, func(tx *sql.Tx) error {
		if err := insertImage(ctx, tx, img); err != nil {
			return err
		}
		if r.Reason == "" && r.Disc != nil {
			observed := *r.Disc
			unknownWearer := observed.Owner == "" && observed.Unverified
			d, err := reconcileDisc(ctx, tx, DiscInput{Disc: observed}, seen, preferred)
			if err != nil {
				return err
			}
			// A cached image can only vouch for the order actually read from it.
			d.SubOrder.Game = observed.SubOrder.Game
			r.Disc = &d
			r.OwnerAmbiguous = false
			if unknownWearer && d.Owner != "" {
				matches, err := scanDiscs(ctx, tx, "WHERE signature=? AND owner!=''", d.fingerprint())
				if err != nil {
					return err
				}
				n := 0
				for _, m := range matches {
					if m.copyMatch(observed) != incompatibleCopy {
						n++
					}
				}
				if n > 1 {
					r.OwnerAmbiguous = true
					d.Owner = ""
					d.Unverified = true
					d.SubOrder = observed.SubOrder
				}
			}
			r.Status = "saved"
		}
		b, err := json.Marshal(r)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE lab_image SET review=? WHERE id=?", string(b), img.ID)
		return err
	})
	if seen != nil && err == nil && r.Status == "saved" {
		seen[r.Disc.ID] = true
	}
	return r, err
}
func (s *Store) Review(ctx context.Context, id string) (Scan, error) {
	var r Scan
	var raw []byte
	err := s.db.QueryRowContext(ctx, "SELECT review FROM lab_image WHERE id=? AND review!=''", id).Scan(&raw)
	if err == nil {
		err = json.Unmarshal(raw, &r)
	}
	return r, err
}
func reviewList(ctx context.Context, q queryer) ([]ReviewSummary, error) {
	rows, err := q.QueryContext(ctx, `SELECT id,json_extract(nullif(review,''),'$.reason') FROM lab_image WHERE json_extract(nullif(review,''),'$.status')='review' ORDER BY created DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReviewSummary{}
	for rows.Next() {
		var v ReviewSummary
		if err = rows.Scan(&v.Image, &v.Reason); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type WatchState struct {
	Active bool   `json:"active"`
	Last   string `json:"last,omitempty"`
	Image  string `json:"image,omitempty"`
	Count  int    `json:"count"`
}
type WatchInput struct {
	Enabled  bool `json:"enabled"`
	Interval int  `json:"interval,omitempty" jsonschema:"seconds between samples, 2 to 60"`
}

func (s *Service) WatchStatus() WatchState {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	return s.watch
}
func (s *Service) Watch(in WatchInput) (WatchState, error) {
	if in.Interval == 0 {
		in.Interval = 4
	}
	if in.Interval < 2 || in.Interval > 60 {
		return WatchState{}, fmt.Errorf("采集间隔为 2–60 秒")
	}
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	if s.cancelWatch != nil {
		s.cancelWatch()
		s.cancelWatch = nil
	}
	s.watch = WatchState{Active: in.Enabled}
	if !in.Enabled {
		return s.watch, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancelWatch = cancel
	go func() {
		last := ""
		var previous Scan
		for ctx.Err() == nil {
			img, err := s.capture(ctx)
			var r Scan
			if err == nil && img.ID != last {
				r, err = s.scanImage(ctx, s.helper, img, "", false, &previous, nil, nil)
				if err == nil {
					last = img.ID
				}
			}
			s.watchMu.Lock()
			if ctx.Err() != nil {
				s.watchMu.Unlock()
				return
			}
			if err != nil {
				s.watch.Last = err.Error()
			} else if r.Status != "" {
				s.watch.Last = r.Status
				if r.Reason != "" {
					s.watch.Last = r.Reason
				}
				if r.Status != "skipped" {
					s.watch.Image = r.Image
				}
				if r.Status == "saved" {
					s.watch.Count++
				}
			}
			s.watchMu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(in.Interval) * time.Second):
			}
		}
	}()
	return s.watch, nil
}
