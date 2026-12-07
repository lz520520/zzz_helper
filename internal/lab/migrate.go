package lab

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"gopkg.in/yaml.v3"
	"os"
	"path/filepath"
)

func (s *Store) migrateLegacy(images string) error {
	ctx := context.Background()
	return s.transaction(ctx, func(tx *sql.Tx) error {
		var done int
		if err := tx.QueryRow("SELECT count(*) FROM lab_record WHERE kind='meta' AND key='legacy'").Scan(&done); err != nil || done != 0 {
			return err
		}
		for _, table := range []string{"driver_cache", "driver_fuzz"} {
			var n int
			if err := tx.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				continue
			}
			if table == "driver_cache" {
				rows, err := tx.Query("SELECT id,data FROM driver_cache ORDER BY rowid")
				if err != nil {
					return err
				}
				for rows.Next() {
					var id, raw string
					if err = rows.Scan(&id, &raw); err != nil {
						rows.Close()
						return err
					}
					var v struct {
						Name      string
						Position  int
						Main, Sub Stats
					}
					if err = yaml.Unmarshal([]byte(raw), &v); err != nil {
						rows.Close()
						return fmt.Errorf("旧库存 %s：%w", id, err)
					}
					d := Disc{ID: id, Set: v.Name, Slot: v.Position, Level: 15, Main: v.Main, Sub: v.Sub}
					if d.Slot < 1 || d.Slot > 6 || d.Set == "" {
						rows.Close()
						return fmt.Errorf("旧盘 %s 的套装或槽位无效", id)
					}
					d.Unverified = true // Legacy records contain no ownership observations.
					if d.Sub == nil {
						d.Sub = Stats{}
					}
					if len(id) == 32 {
						if _, e := hex.DecodeString(id); e == nil {
							if b, e := os.ReadFile(filepath.Join(images, "driver_"+id)); e == nil {
								if img, e := imageInfo(b); e == nil {
									if e = insertImage(ctx, tx, img); e != nil {
										rows.Close()
										return e
									}
									d.Image = img.ID
								}
							}
						}
					}
					if err = putDisc(ctx, tx, d); err != nil {
						rows.Close()
						return err
					}
				}
				err = rows.Err()
				rows.Close()
				if err != nil {
					return err
				}
			} else {
				rows, err := tx.Query("SELECT id,fuzz_param,fuzz_result,timestamp FROM driver_fuzz")
				if err != nil {
					return err
				}
				for rows.Next() {
					var id int
					var p, v, at string
					if err = rows.Scan(&id, &p, &v, &at); err != nil {
						rows.Close()
						return err
					}
					var a struct{ Name string }
					_ = yaml.Unmarshal([]byte(p), &a)
					key := fmt.Sprintf("legacy-%d", id)
					r := SavedReport{Report: Report{ID: key, Agent: a.Name, Kind: "旧版配装", At: at}, LegacyParams: p, LegacyResult: v}
					if err = putRecord(ctx, tx, "report", key, r); err != nil {
						rows.Close()
						return err
					}
				}
				err = rows.Err()
				rows.Close()
				if err != nil {
					return err
				}
			}
		}
		return putRecord(ctx, tx, "meta", "legacy", true)
	})
}
