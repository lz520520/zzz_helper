package lab

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// This record describes the text seen by the OCR engine. A fresh capture
// supplies occupancy and the inventory reconciler assigns a physical disc ID.
type inventoryReading struct {
	Scan
	BadgeBounds []int `json:"badgeBounds"`
}

// Bump when recognition, normalization or row validation changes.
const visionRevision = "ppocr-v6-small-go-1"

func (s *Service) inventoryOCR(ctx context.Context, call visionCall, imageID string, scope ScanRangeInput, sets []string, request map[string]any) (Scan, error) {
	sorted := slices.Clone(sets)
	slices.Sort(sorted)
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(visionRevision+"\x00"+strings.Join(sorted, "\x00")+"\x00"+scope.readingKey)))
	reading, err := stored[inventoryReading](ctx, s.Store.db, "inventory_ocr", key)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Scan{}, err
	}
	if err == nil && scope.matches(reading.Disc) && len(reading.BadgeBounds) == 4 {
		var badge struct{ Unverified bool }
		if err := call(ctx, "inventory_badge", map[string]any{"captureId": imageID, "bounds": reading.BadgeBounds}, &badge); err != nil {
			return Scan{}, err
		}
		reading.Disc.Unverified = badge.Unverified
		reading.cached = true
		return reading.Scan, nil
	}
	reading = inventoryReading{}
	if err := call(ctx, "ocr", request, &reading); err != nil {
		return Scan{}, err
	}
	if len(reading.BadgeBounds) == 4 && reading.Reason == "" && scope.matches(reading.Disc) && reading.Disc.validate() == nil {
		// The only reusable inputs are confirmed on this exact text raster.
		// Color-image fallbacks never return badge bounds for the cache.
		badge := reading.Disc.Unverified
		reading.Disc.Unverified = false
		err = s.Store.transaction(ctx, func(tx *sql.Tx) error { return putRecord(ctx, tx, "inventory_ocr", key, reading) })
		reading.Disc.Unverified = badge
		if err != nil {
			return Scan{}, err
		}
	}
	return reading.Scan, nil
}
