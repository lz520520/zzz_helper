package lab

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The old OCR saved its text in vertical screen order, even before it saved the
// ordered stat keys. Accept a row only when both its label and displayed value
// match the saved disc. The value box can be slightly higher than the label.
func archivedGameOrder(d Disc, r Scan) []string {
	if d.Image == "" || d.Image != r.Image || r.Status != "saved" || r.OwnerAmbiguous ||
		r.Disc == nil || d.ID == "" || d.ID != r.Disc.ID || d.fingerprint() != r.Disc.fingerprint() ||
		(d.Rarity != "" && r.Disc.Rarity != "" && d.Rarity != r.Disc.Rarity) {
		return nil
	}
	if completeSubOrder(r.Disc.SubOrder.Game, d.Sub) {
		return r.Disc.SubOrder.Game
	}
	_, after, found := strings.Cut(r.Text, "\n副属性\n")
	body, _, end := strings.Cut(after, "\n套装效果")
	if !found || !end {
		return nil
	}
	boxes := strings.Split(body, "\n")
	if len(boxes) != 2*len(d.Sub) {
		return nil
	}
	var order []string
	for i := 0; i < len(boxes); i += 2 {
		label, value := boxes[i], boxes[i+1]
		if label != "" && label[0] >= '0' && label[0] <= '9' {
			label, value = value, label
		}
		name, upgrade, annotated := strings.Cut(label, "+")
		if annotated {
			if n, err := strconv.Atoi(upgrade); err != nil || n < 0 || n > d.Level/3 {
				return nil
			}
		}
		percent := strings.HasSuffix(value, "%")
		amount, err := strconv.ParseFloat(strings.TrimSuffix(value, "%"), 64)
		if err != nil {
			return nil
		}
		if percent {
			amount /= 100
		}
		for _, stat := range StatDefs {
			v, ok := d.Sub[stat.Key]
			if ok && stat.Label == name && stat.Percent == percent && math.Abs(v-amount) < 1e-8 {
				order = append(order, stat.Key)
				break
			}
		}
	}
	if !completeSubOrder(order, d.Sub) {
		return nil
	}
	return order
}

// Only update the currently linked instance and its own review. Keeping the
// numeric inventory, wearers and historical reports intact matters for copies.
func restoreArchivedOrders(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT d.id,d.body,i.review FROM lab_disc AS d
		JOIN lab_image AS i ON i.id=json_extract(d.body,'$.image')
		WHERE coalesce(json_array_length(d.body,'$.subOrder.game'),0)=0 AND i.review!=''`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type repair struct {
		id, image string
		order     []string
		review    bool
	}
	var repairs []repair
	for rows.Next() {
		var d Disc
		var r Scan
		var id string
		var body, review []byte
		if err := rows.Scan(&id, &body, &review); err != nil {
			return err
		}
		if err := json.Unmarshal(body, &d); err != nil {
			return err
		}
		d.ID = id
		if json.Unmarshal(review, &r) != nil {
			continue
		}
		if order := archivedGameOrder(d, r); len(order) > 0 {
			repairs = append(repairs, repair{id, d.Image, order, !slices.Equal(r.Disc.SubOrder.Game, order)})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range repairs {
		keys, err := json.Marshal(item.order)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE lab_disc SET body=json_set(body,'$.subOrder.game',json(?)) WHERE id=?`, string(keys), item.id); err != nil {
			return err
		}
		if item.review {
			if _, err = tx.ExecContext(ctx, `UPDATE lab_image SET review=json_set(review,'$.disc.subOrder.game',json(?)) WHERE id=?`, string(keys), item.image); err != nil {
				return err
			}
		}
	}
	return nil
}
