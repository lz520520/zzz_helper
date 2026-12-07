package lab

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"time"
	"zzz_helper/internal/gamewindow"
)

type visionCall func(context.Context, string, any, any) error
type visionBatch struct {
	service     *Service
	frames      gamewindow.Frames
	detailID    string
	detail      *image.NRGBA
	detailPNG   []byte
	knownLevels map[sleeveKey]int
}

func (b *visionBatch) frame(ctx context.Context) (*image.NRGBA, error) {
	if b.frames == nil {
		b.frames = gamewindow.NewFrames()
	}
	return b.frames.Read(ctx)
}
func (b *visionBatch) close() {
	if b.frames != nil {
		b.frames.Close()
		b.frames = nil
	}
}
func (b *visionBatch) call(ctx context.Context, op string, input, out any) error {
	timeout := time.Minute
	if op == "inventory_filter" || op == "inventory_slot" {
		timeout = 3 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	switch op {
	case "detect":
		r, err := gamewindow.Detect()
		*out.(*Window) = r
		return err
	case "capture":
		img, err := b.frame(ctx)
		if err != nil {
			return err
		}
		var buf bytes.Buffer
		if err = png.Encode(&buf, img); err != nil {
			return err
		}
		out.(*Image).Data = buf.Bytes()
		return nil
	case "action":
		a := input.(Action)
		posted := true
		if a.Key == "discs_next" || a.Key == "discs_previous" {
			page, err := b.page(ctx, a.Mode, a.Key == "discs_next")
			if err != nil {
				return err
			}
			posted = page.Moved
		} else if err := gamewindow.Input(ctx, a); err != nil {
			return err
		}
		*out.(*map[string]bool) = map[string]bool{"posted": posted}
		return nil
	case "inventory_filter":
		a := input.(map[string]any)
		return b.filter(ctx, a["sets"].([]string), a["uid"].(string))
	case "inventory_slot":
		return b.selectSlot(ctx, input.(map[string]int)["slot"])
	case "inventory_cell":
		r, err := b.cell(ctx, input.(map[string]any))
		*out.(*inventoryCell) = r
		return err
	case "inventory_page":
		r, err := b.page(ctx, input.(map[string]string)["mode"], true)
		*out.(*inventoryPage) = r
		return err
	case "ocr", "inventory_badge":
		args := input.(map[string]any)
		data, _ := args["data"].([]byte)
		if id, ok := args["captureId"].(string); ok {
			if b.detail == nil || id != b.detailID {
				return errors.New("当前盘面截图已变化，请重新读取")
			}
			data = b.detailPNG
		}
		if op == "inventory_badge" {
			out.(*struct{ Unverified bool }).Unverified = badgePresent(b.detail, args["bounds"].([]int))
			return nil
		}
		select {
		case b.service.ocrSlot <- struct{}{}:
			defer func() { <-b.service.ocrSlot }()
		case <-ctx.Done():
			return ctx.Err()
		}
		detail, _ := args["inventoryDetail"].(bool)
		r, err := discRecognition(ctx, data, args["sets"].([]string), detail)
		if err != nil {
			return err
		}
		return assignReading(r, out)
	}
	return fmt.Errorf("未知采集操作 %q", op)
}
