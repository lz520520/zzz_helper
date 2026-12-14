package lab

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestInventoryPanelWaitsForBothHeadingsAtEachWindowSize(t *testing.T) {
	for _, size := range []image.Point{{X: 196, Y: 401}, {X: 392, Y: 803}} {
		panel := image.NewNRGBA(image.Rectangle{Max: size})
		heading := image.NewUniform(color.NRGBA{R: 140, G: 140, B: 140, A: 255})
		paint := func(top, bottom float64) {
			r := (screenRegion{.06, top, .20, bottom}).rect(panel)
			draw.Draw(panel, r, heading, image.Point{}, draw.Src)
		}
		paint(.166, .184)
		if _, ready := inventoryText(panel); ready {
			t.Fatalf("%v: main heading alone was accepted", size)
		}
		paint(.290, .306)
		text, ready := inventoryText(panel)
		if !ready || (text != nil) != (size.X >= 220) {
			t.Fatalf("%v: ready=%t, cacheable=%t", size, ready, text != nil)
		}
	}
}

// The manifest is the structured output of the previous PP-OCRv6 reader on
// the checked-in game screenshots. Confidence scores can differ across CPUs.
func TestScreenshotCorpus(t *testing.T) {
	if testing.Short() {
		t.Skip("full OCR reference corpus")
	}
	root := filepath.Join("..", "..", "test")
	manifest, err := os.Open(filepath.Join(root, "ocr_golden.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer manifest.Close()
	records := json.NewDecoder(manifest)
	app := testLab(t)
	var saved, review int
	for {
		var row struct {
			Path, Reason string
			Disc         Disc
		}
		if err := records.Decode(&row); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(row.Path)))
		if err != nil {
			t.Fatal(err)
		}
		got, err := app.Scan(context.Background(), ScanInput{Data: data})
		if err != nil {
			t.Fatalf("%s: %v", row.Path, err)
		}
		if row.Reason != "" {
			if got.Status != "review" || got.Reason != row.Reason {
				t.Errorf("%s: review decision changed (%s, %s)", row.Path, got.Status, got.Reason)
			}
			review++
			continue
		}
		actual, want := got.Disc, row.Disc
		if got.Status != "saved" || actual == nil {
			t.Errorf("%s: expected saved disc, got %s (%s)", row.Path, got.Status, got.Reason)
			continue
		}
		if actual.Set != want.Set || actual.Slot != want.Slot || actual.Level != want.Level || actual.Rarity != want.Rarity ||
			actual.Unverified != want.Unverified || !maps.Equal(actual.Main, want.Main) || !maps.Equal(actual.Sub, want.Sub) || !slices.Equal(actual.SubOrder.Game, want.SubOrder.Game) {
			t.Errorf("%s: got %+v; want %+v", row.Path, actual, want)
		}
		// The reference contains only badge counts actually read. Saving an S
		// disc also fills missing counts from roll values, marking them estimated.
		want.inferUpgrades()
		if !maps.Equal(actual.SubUpgrades, want.SubUpgrades) {
			t.Errorf("%s: upgrade counts or their source changed: %v; want %v", row.Path, actual.SubUpgrades, want.SubUpgrades)
		}
		saved++
	}
	if saved == 0 || review == 0 {
		t.Fatal("expected both saved and review fixtures")
	}
	t.Logf("%d saved, %d for review", saved, review)
}
