package lab

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"zzz_helper/internal/gamewindow"
	"zzz_helper/internal/ocr"
)

type screenRegion [4]float64

func (r screenRegion) rect(p *image.NRGBA) image.Rectangle {
	w, h := float64(p.Rect.Dx()), float64(p.Rect.Dy())
	return image.Rect(int(math.RoundToEven(r[0]*w)), int(math.RoundToEven(r[1]*h)), int(math.RoundToEven(r[2]*w)), int(math.RoundToEven(r[3]*h))).Intersect(p.Rect)
}

type position struct{ x, y float64 }

var sockets = [6]position{{.642, .290}, {.591, .496}, {.642, .700}, {.812, .700}, {.868, .496}, {.812, .290}}

func after(ctx context.Context, d time.Duration) error {
	if d == 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
func clickGame(ctx context.Context, mode string, p position) error {
	return gamewindow.Input(ctx, Action{Key: "click", Mode: mode, X: &p.x, Y: &p.y})
}

// HSV uses the OpenCV byte scale, with hue in [0,180).
func hsv(p *image.NRGBA, x, y int) (int, int, int) {
	i := p.PixOffset(x, y)
	r, g, b := int(p.Pix[i]), int(p.Pix[i+1]), int(p.Pix[i+2])
	v := max(r, g, b)
	d := v - min(r, g, b)
	if d == 0 {
		return 0, 0, v
	}
	var h float64
	switch v {
	case r:
		h = 30 * float64(g-b) / float64(d)
	case g:
		h = 60 + 30*float64(b-r)/float64(d)
	default:
		h = 120 + 30*float64(r-g)/float64(d)
	}
	if h < 0 {
		h += 180
	}
	return int(math.Round(h)) % 180, (255*d + v/2) / v, v
}

func selectedSocket(p *image.NRGBA) (int, error) {
	w, h := float64(p.Rect.Dx()), float64(p.Rect.Dy())
	if math.Abs(w/h-16./9) > .035 {
		return 0, errors.New("暂未标定此宽高比的驱动盘替换界面")
	}
	best, second, slot := 0, 0, 0
	for i, c := range sockets {
		hits := 0
		for j := 0; j < 100; j++ {
			sin, cos := math.Sincos(2 * math.Pi * float64(j) / 100)
			for k := 0; k < 16; k++ {
				r := (.077 + .019*float64(k)/15) * h
				x, y := int(math.Round(c.x*w+r*cos)), int(math.Round(c.y*h+r*sin))
				hue, sat, v := hsv(p, x, y)
				if hue >= 18 && hue <= 40 && sat >= 100 && v >= 145 {
					hits++
					break
				}
			}
		}
		if hits > best {
			second, best, slot = best, hits, i+1
		} else if hits > second {
			second = hits
		}
	}
	if best >= 55 && best-second >= 25 {
		return slot, nil
	}
	return 0, errors.New("请打开代理人的驱动盘替换界面，露出右侧六个盘位")
}
func inventoryGrid(p *image.NRGBA) (cells, selected []position, err error) {
	w, h := p.Rect.Dx(), p.Rect.Dy()
	gw := int(.315 * float64(w))
	strip, outline := make([]byte, gw*h), make([]byte, gw*h)
	for y := 0; y < h; y++ {
		for x := 0; x < gw; x++ {
			hh, s, v := hsv(p, x, y)
			if ((hh >= 15 && hh <= 23) || (hh > 90 && hh < 164)) && s > 105 && v > 170 && y >= int(.095*float64(h)) && y < int(.9*float64(h)) {
				strip[y*gw+x] = 1
			}
			if hh >= 22 && hh <= 40 && s >= 95 && v >= 165 {
				outline[y*gw+x] = 1
			}
		}
	}
	fw, fh := float64(w), float64(h)
	for _, r := range ocr.Components(strip, gw, h) {
		a, b := float64(r.Dx()), float64(r.Dy())
		if a > .048*fw && a < .067*fw && b > .006*fh && b < .033*fh {
			cells = append(cells, position{(float64(r.Min.X) + a/2) / fw, (float64(r.Max.Y) - a*.51) / fh})
		}
	}
	for _, r := range ocr.Components(outline, gw, h) {
		a, b := float64(r.Dx()), float64(r.Dy())
		if r.Max.X < gw && float64(r.Min.X) < .31*fw && a > .05*fw && a < .077*fw && b > .082*fh && b < .133*fh {
			c := position{(float64(r.Min.X) + a/2) / fw, (float64(r.Min.Y) + b/2) / fh}
			selected = append(selected, c)
			if !hasCell(c, cells) {
				cells = append(cells, c)
			}
		}
	}
	if len(cells) == 0 || len(cells) > 24 {
		return nil, nil, errors.New("请打开游戏内驱动盘列表并关闭筛选弹窗")
	}
	slices.SortStableFunc(cells, func(a, b position) int {
		if a.y < b.y {
			return -1
		}
		if a.y > b.y {
			return 1
		}
		return 0
	})
	for i := 0; i < len(cells); {
		j := i + 1
		for j < len(cells) && cells[j].y-cells[i].y <= .035 {
			j++
		}
		slices.SortFunc(cells[i:j], func(a, b position) int {
			if a.x < b.x {
				return -1
			}
			if a.x > b.x {
				return 1
			}
			return 0
		})
		i = j
	}
	return cells, selected, nil
}
func hasCell(p position, points []position) bool {
	return slices.ContainsFunc(points, func(q position) bool { return math.Abs(q.x-p.x) < .018 && math.Abs(q.y-p.y) < .035 })
}
func labelImage(frame *image.NRGBA, p position) *image.NRGBA {
	w, h := float64(frame.Rect.Dx()), float64(frame.Rect.Dy())
	return ocr.Crop(frame, image.Rect(int((p.x-.030)*w), int((p.y+.057)*h), int((p.x+.030)*w), int((p.y+.088)*h)))
}
func brightness(p []byte) byte {
	return byte((299*int(p[0]) + 587*int(p[1]) + 114*int(p[2]) + 500) / 1000)
}
func labelStamp(img *image.NRGBA) string {
	mask := make([]byte, len(img.Pix)/4)
	for i := range mask {
		if brightness(img.Pix[i*4:]) > 165 {
			mask[i] = 1
		}
	}
	d := sha256.Sum256(mask)
	return fmt.Sprintf("%x", d[:12])
}

var sleeveLevelRE = regexp.MustCompile(`^等[级級]([0-9]{1,2})$`)

func sleeveLevel(text string) int {
	m := sleeveLevelRE.FindStringSubmatch(cleanWord(text))
	if m == nil {
		return -1
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n > 15 {
		return -1
	}
	return n
}

func readSleeveLevels(ctx context.Context, labels []*image.NRGBA) ([]int, error) {
	e, err := ocr.Open()
	if err != nil {
		return nil, err
	}
	const tileW, tileH = 230, 54
	sheet := image.NewNRGBA(image.Rect(0, 0, 2*tileW, tileH*((len(labels)+1)/2)))
	for i, label := range labels {
		tile := ocr.Resize(label, tileW-12, tileH-8)
		pos := image.Pt(i%2*tileW+6, i/2*tileH+4)
		draw.Draw(sheet, tile.Rect.Add(pos), tile, image.Point{}, draw.Src)
	}
	words, err := e.Words(ctx, sheet, false)
	if err != nil {
		return nil, err
	}
	hits := make([]int, len(labels))
	levels := make([]int, len(labels))
	for _, word := range words {
		n := sleeveLevel(word.Text)
		if n < 0 || word.Score < .98 {
			continue
		}
		center := word.Box.Min.Add(word.Box.Max).Div(2)
		index := center.Y/tileH*2 + center.X/tileW
		if index >= 0 && index < len(labels) {
			hits[index]++
			levels[index] = n
		}
	}
	for i, label := range labels {
		if hits[i] == 1 {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		levels[i] = -1
		gray := image.NewNRGBA(label.Rect)
		lo, hi := byte(255), byte(0)
		for j := 0; j < len(label.Pix); j += 4 {
			v := brightness(label.Pix[j:])
			gray.Pix[j] = v
			lo, hi = min(lo, v), max(hi, v)
		}
		if lo == hi {
			continue
		}
		for j := 0; j < len(gray.Pix); j += 4 {
			v := byte((int(gray.Pix[j]) - int(lo)) * 255 / int(hi-lo))
			gray.Pix[j], gray.Pix[j+1], gray.Pix[j+2], gray.Pix[j+3] = v, v, v, 255
		}
		for _, size := range [][2]int{{240, 64}, {320, 88}} {
			text, score, err := e.Line(ocr.Resize(gray, size[0], size[1]), false)
			if err != nil {
				return nil, err
			}
			if n := sleeveLevel(text); score >= .97 && n >= 0 {
				levels[i] = n
				break
			}
		}
	}
	return levels, nil
}

type sleeveKey struct {
	width, height int
	digest        [32]byte
}

func (b *visionBatch) levels(ctx context.Context, frame *image.NRGBA, cells []position) ([]int, []string, error) {
	if b.knownLevels == nil {
		b.knownLevels = map[sleeveKey]int{}
	}
	stamps := make([]string, len(cells))
	keys := make([]sleeveKey, len(cells))
	missing := map[sleeveKey]int{}
	var labels []*image.NRGBA
	for i, c := range cells {
		img := labelImage(frame, c)
		stamps[i] = labelStamp(img)
		key := sleeveKey{img.Rect.Dx(), img.Rect.Dy(), sha256.Sum256(img.Pix)}
		keys[i] = key
		if _, cached := b.knownLevels[key]; cached {
			continue
		}
		if _, pending := missing[key]; !pending {
			missing[key] = len(labels)
			labels = append(labels, img)
		}
	}
	resolved := make([]int, len(cells))
	for i, key := range keys {
		resolved[i] = b.knownLevels[key]
	}
	if len(labels) == 0 {
		return resolved, stamps, nil
	}
	levels, err := readSleeveLevels(ctx, labels)
	if err != nil {
		return nil, nil, err
	}
	if len(b.knownLevels)+len(labels) > 512 {
		clear(b.knownLevels)
	}
	for i, key := range keys {
		if j, ok := missing[key]; ok {
			resolved[i] = levels[j]
			if levels[j] >= 0 {
				b.knownLevels[key] = levels[j]
			}
		}
	}
	return resolved, stamps, nil
}

type inventoryCell struct {
	Count         int
	Data          []byte
	Levels        []int
	Stamps        []string
	PinnedOutside bool
	ReadingKey    string
}

func (b *visionBatch) cell(ctx context.Context, args map[string]any) (inventoryCell, error) {
	var r inventoryCell
	p, err := b.frame(ctx)
	if err != nil {
		return r, err
	}
	slot, err := selectedSocket(p)
	if err != nil {
		return r, err
	}
	if want, _ := args["slot"].(int); want != 0 && want != slot {
		return r, errors.New("当前游戏槽位与采集范围不同")
	}
	cells, selected, err := inventoryGrid(p)
	if err != nil {
		return r, err
	}
	r.Count = len(cells)
	i, _ := args["index"].(int)
	if i < 0 {
		return r, errors.New("盘位序号无效")
	}
	if i == 0 {
		if args["levels"] == true {
			r.Levels, r.Stamps, err = b.levels(ctx, p, cells)
		}
		return r, err
	}
	if count, ok := args["expectedCount"].(int); i > len(cells) || ok && count != r.Count {
		return r, nil
	}
	target := cells[i-1]
	stamp, _ := args["labelStamp"].(string)
	if stamp == "" || stamp != labelStamp(labelImage(p, target)) {
		levels, _, err := b.levels(ctx, p, []position{target})
		if err != nil {
			return r, err
		}
		if levels[0] != 15 {
			return r, errors.New("点击前无法确认当前卡片为 15 级，已停止")
		}
	}
	if !hasCell(target, selected) {
		mode, _ := args["mode"].(string)
		if err = clickGame(ctx, mode, target); err != nil {
			return r, err
		}
		bounds := p.Rect
		for _, delay := range []time.Duration{240, 350, 500} {
			if err = after(ctx, delay*time.Millisecond); err != nil {
				return r, err
			}
			p, err = b.frame(ctx)
			if err != nil {
				return r, err
			}
			if p.Rect != bounds {
				return r, errors.New("游戏窗口大小已改变，请重新开始本页采集")
			}
			_, selected, err = inventoryGrid(p)
			if err != nil {
				return r, err
			}
			if hasCell(target, selected) {
				break
			}
		}
		if !hasCell(target, selected) {
			return r, errors.New("游戏没有选中目标盘")
		}
		now, err := selectedSocket(p)
		if err != nil || now != slot {
			return r, errors.New("选盘后游戏槽位已变化")
		}
	}
	// The selection outline appears before the right-hand panel finishes fading in.
	// Both attribute headings must be opaque in the frame used for OCR and caching.
	detailRegion := (screenRegion{.309, .097, .513, .84}).rect(p)
	detail := ocr.Crop(p, detailRegion)
	normalized, ready := inventoryText(detail)
	for _, delay := range []time.Duration{120, 200, 320, 480, 700} {
		if ready {
			break
		}
		if err = after(ctx, delay*time.Millisecond); err != nil {
			return r, err
		}
		next, err := b.frame(ctx)
		if err != nil {
			return r, err
		}
		if next.Rect != p.Rect {
			return r, errors.New("等待词条显示时游戏窗口大小已改变")
		}
		active, err := selectedSocket(next)
		if err != nil || active != slot {
			return r, errors.New("等待词条显示时游戏槽位已变化")
		}
		grid, marked, err := inventoryGrid(next)
		if err != nil || len(grid) != r.Count || !hasCell(target, marked) {
			return r, errors.New("等待词条显示时所选驱动盘已变化")
		}
		p = next
		detail = ocr.Crop(p, detailRegion)
		normalized, ready = inventoryText(detail)
	}
	if !ready {
		return r, errors.New("主、副属性栏未完整显示，已停在当前盘")
	}
	if scope, ok := args["pinnedScope"].(map[string]any); i == 1 && ok {
		r.PinnedOutside, err = b.pinned(ctx, p, scope)
		if err != nil || r.PinnedOutside {
			return r, err
		}
	}
	var data bytes.Buffer
	if err = png.Encode(&data, detail); err != nil {
		return r, err
	}
	r.Data = data.Bytes()
	b.detailID = fmt.Sprintf("%x", sha256.Sum256(r.Data))
	b.detail, b.detailPNG = detail, r.Data
	if normalized != nil {
		h := sha256.New()
		fmt.Fprintf(h, "%dx%d:", normalized.Rect.Dx(), normalized.Rect.Dy())
		h.Write(normalized.Pix)
		r.ReadingKey = fmt.Sprintf("%x", h.Sum(nil))
	}
	return r, nil
}

type inventoryPage struct {
	Moved          bool
	Advance, Count int
}
type pageLayout struct{ top, bottom, rows, columns, count, selected int }

func (b *visionBatch) layout(ctx context.Context) (pageLayout, error) {
	var l pageLayout
	p, err := b.frame(ctx)
	if err != nil {
		return l, err
	}
	if _, err = selectedSocket(p); err != nil {
		return l, err
	}
	cells, marked, err := inventoryGrid(p)
	if err != nil {
		return l, err
	}
	l.count = len(cells)
	l.selected = -1
	if len(marked) == 1 {
		for i, cell := range cells {
			if hasCell(cell, marked) {
				l.selected = i
				break
			}
		}
	}
	thumb := ocr.Resize(p, 1120, 630)
	start := -1
	for y := 78; y <= 551; y++ {
		bright := 0
		for x := 32; x < 34; x++ {
			v := thumb.NRGBAAt(x, y)
			bright += int(v.R) + int(v.G) + int(v.B)
		}
		if y < 551 && bright > 6*70 {
			if start < 0 {
				start = y
			}
		} else if start >= 0 {
			if y-start > l.bottom-l.top+1 {
				l.top, l.bottom = start, y-1
			}
			start = -1
		}
	}
	if l.bottom-l.top+1 < 12 {
		return l, errors.New("无法定位驱动盘列表滚动条")
	}
	for i := 0; i < len(cells); {
		j := i + 1
		for j < len(cells) && math.Abs(cells[j].y-cells[i].y) < .035 {
			j++
		}
		l.columns = max(l.columns, j-i)
		l.rows++
		i = j
	}
	return l, nil
}
func (b *visionBatch) page(ctx context.Context, mode string, forward bool) (inventoryPage, error) {
	var out inventoryPage
	l, err := b.layout(ctx)
	if err != nil {
		return out, err
	}
	out.Count = l.count
	if forward && l.bottom >= 542 || !forward && l.top <= 87 {
		return out, nil
	}
	// A track click in a long inventory advances a full screen. The foreground
	// wheel moves a few rows, leaving a visible card as an overlap anchor.
	if forward && mode == "foreground" && l.rows >= 4 {
		x, y := .19, .53
		err = gamewindow.Input(ctx, Action{Key: "scroll_list", Mode: mode, X: &x, Y: &y})
	} else {
		y := l.top - 6
		if forward {
			y = l.bottom + 6
		}
		err = clickGame(ctx, mode, position{32.5 / 1120, float64(y) / 630})
	}
	if err != nil {
		return out, err
	}
	if err = after(ctx, 1300*time.Millisecond); err != nil {
		return out, err
	}
	for i := 0; i < 4; i++ {
		n, err := b.layout(ctx)
		if err != nil {
			return out, err
		}
		if forward && n.top > l.top || !forward && n.top < l.top {
			if absInt((n.bottom-n.top)-(l.bottom-l.top)) > 2 {
				return out, errors.New("翻页时筛选列表发生变化")
			}
			if l.selected >= 0 && n.selected >= 0 {
				advance := l.selected - n.selected
				if !forward {
					advance = -advance
				}
				if advance > 0 && advance < l.count && advance%l.columns == 0 {
					return inventoryPage{true, advance, n.count}, nil
				}
			}
			rows := int(math.RoundToEven(float64(l.rows*absInt(n.top-l.top)) / float64(l.bottom-l.top+1)))
			// Rewinding only needs verified movement towards the first page.
			if rows < 1 || forward && rows >= l.rows {
				return out, errors.New("无法确认两页重叠的盘位")
			}
			return inventoryPage{true, rows * l.columns, n.count}, nil
		}
		if err = after(ctx, 200*time.Millisecond); err != nil {
			return out, err
		}
	}
	return out, errors.New("列表未翻页，请核对游戏焦点或选择前台输入")
}

type screenWord struct {
	position
	text       string
	confidence float64
}

func screenWords(ctx context.Context, p *image.NRGBA, r screenRegion, zoom int) ([]screenWord, error) {
	box := r.rect(p)
	crop := ocr.Crop(p, box)
	zoom = max(1, zoom, int(math.Round(34/(float64(p.Rect.Dy())*.026))))
	if zoom > 1 {
		crop = ocr.Resize(crop, crop.Rect.Dx()*zoom, crop.Rect.Dy()*zoom)
	}
	e, err := ocr.Open()
	if err != nil {
		return nil, err
	}
	words, err := e.Words(ctx, crop, false)
	if err != nil {
		return nil, err
	}
	var out []screenWord
	for _, t := range words {
		x := float64(box.Min.X) + float64(t.Box.Min.X+t.Box.Max.X)/float64(2*zoom)
		y := float64(box.Min.Y) + float64(t.Box.Min.Y+t.Box.Max.Y)/float64(2*zoom)
		out = append(out, screenWord{position{x / float64(p.Rect.Dx()), y / float64(p.Rect.Dy())}, cleanWord(t.Text), t.Score})
	}
	return out, nil
}
func findText(ws []screenWord, label string, confidence float64) (position, bool) {
	var p position
	count := 0
	for _, w := range ws {
		if w.text == label && w.confidence >= confidence {
			p = w.position
			count++
		}
	}
	return p, count == 1
}
func (b *visionBatch) pinned(ctx context.Context, frame *image.NRGBA, scope map[string]any) (bool, error) {
	labels, err := screenWords(ctx, frame, screenRegion{.311, .102, .508, .165}, 1)
	if err != nil {
		return false, err
	}
	var name string
	n := 0
	for _, w := range labels {
		m := discTitleRE.FindStringSubmatch(w.text)
		if w.confidence >= .88 && m != nil && m[0] == w.text {
			slot, _ := strconv.Atoi(m[2])
			if slot != scope["slot"] {
				return false, nil
			}
			name = m[1]
			n++
		}
	}
	if n != 1 || slices.Contains(scope["sets"].([]string), name) {
		return false, nil
	}
	for _, c := range []struct {
		r     screenRegion
		label string
	}{{screenRegion{.713, .918, .836, .986}, "卸下"}, {screenRegion{.311, .54, .509, .651}, name}} {
		ws, err := screenWords(ctx, frame, c.r, 1)
		if err != nil {
			return false, err
		}
		if _, ok := findText(ws, c.label, .88); !ok {
			return false, nil
		}
	}
	return true, nil
}
func (b *visionBatch) selectSlot(ctx context.Context, slot int) error {
	if slot < 1 || slot > 6 {
		return errors.New("槽位无效")
	}
	active := func(want int) (int, error) {
		for _, d := range []time.Duration{0, 160, 250, 400, 550} {
			if err := after(ctx, d*time.Millisecond); err != nil {
				return 0, err
			}
			p, err := b.frame(ctx)
			if err != nil {
				return 0, err
			}
			if s, err := selectedSocket(p); err == nil && (want == 0 || want == s) {
				return s, nil
			}
		}
		return 0, errors.New("未能确认装备圆环上的选中槽位")
	}
	s, err := active(0)
	if err != nil {
		return err
	}
	if s != slot {
		if err = clickGame(ctx, "foreground", sockets[slot-1]); err != nil {
			return err
		}
		if err = after(ctx, 480*time.Millisecond); err != nil {
			return err
		}
	}
	if _, err = active(slot); err != nil {
		return err
	}
	for i := 0; i < 64; i++ {
		p, err := b.page(ctx, "foreground", false)
		if err != nil {
			return err
		}
		if !p.Moved {
			return nil
		}
	}
	return errors.New("未能回到当前槽位的第一页")
}
func allText(words []screenWord, labels ...string) bool {
	for _, label := range labels {
		if _, ok := findText(words, label, .82); !ok {
			return false
		}
	}
	return true
}
func (b *visionBatch) filter(ctx context.Context, sets []string, uid string) error {
	click := func(p position) error {
		if err := clickGame(ctx, "foreground", p); err != nil {
			return err
		}
		return after(ctx, 320*time.Millisecond)
	}
	words := func(r screenRegion) ([]screenWord, error) {
		frame, err := b.frame(ctx)
		if err != nil {
			return nil, err
		}
		return screenWords(ctx, frame, r, 1)
	}
	button := func(label string, r screenRegion, press bool) error {
		ws, err := words(r)
		if err != nil {
			return err
		}
		p, ok := findText(ws, label, .8)
		if !ok {
			return fmt.Errorf("未定位到游戏控件「%s」，采集已停止", label)
		}
		if press {
			return click(p)
		}
		return nil
	}
	header := screenRegion{.64, .005, .85, .09}
	entry := screenRegion{.082, .008, .223, .085}
	ws, err := words(header)
	if err != nil {
		return err
	}
	_, sidebar := findText(ws, "驱动盘筛选", .8)
	if !sidebar {
		p, err := b.frame(ctx)
		if err != nil {
			return err
		}
		_, socketErr := selectedSocket(p)
		ws, err = screenWords(ctx, p, entry, 1)
		if err != nil {
			return err
		}
		_, present := findText(ws, "筛选", .8)
		if socketErr != nil || !present {
			footer := screenRegion{.028, .84, .95, .998}
			menu, err := words(footer)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(menu, func(w screenWord) bool { return w.confidence >= .82 && strings.Contains(w.text, "快捷轮盘") }) {
				if err = gamewindow.Input(ctx, Action{Key: "escape", Mode: "foreground"}); err != nil {
					return err
				}
				if err = after(ctx, 850*time.Millisecond); err != nil {
					return err
				}
				menu, err = words(footer)
				if err != nil {
					return err
				}
			}
			if allText(menu, "代理人", "仓库", "设置") {
				pos, _ := findText(menu, "代理人", .82)
				pos.y -= .052
				if err = click(pos); err != nil {
					return err
				}
				if err = after(ctx, 650*time.Millisecond); err != nil {
					return err
				}
			}
			tabs, err := words(screenRegion{.50, .69, .69, .944})
			if err != nil {
				return err
			}
			if allText(tabs, "装备", "基础", "技能") {
				pos, _ := findText(tabs, "装备", .82)
				if err = click(pos); err != nil {
					return err
				}
				if err = after(ctx, 680*time.Millisecond); err != nil {
					return err
				}
			}
			equip, err := words(screenRegion{.525, .86, .944, .966})
			if err != nil {
				return err
			}
			if !allText(equip, "装备", "基础", "技能") {
				return errors.New("请打开游戏主菜单、代理人装备或驱动盘替换界面")
			}
			if err = click(sockets[0]); err != nil {
				return err
			}
			if err = after(ctx, 620*time.Millisecond); err != nil {
				return err
			}
			p, err = b.frame(ctx)
			if err != nil {
				return err
			}
			if _, err = selectedSocket(p); err != nil {
				return err
			}
		}
	}
	if uid != "" {
		p, err := b.frame(ctx)
		if err != nil {
			return err
		}
		ws, err := screenWords(ctx, p, screenRegion{.9315, .961, 1, 1}, 3)
		if err != nil {
			return err
		}
		ok := slices.ContainsFunc(ws, func(w screenWord) bool {
			return w.confidence >= .84 && strings.ReplaceAll(strings.ToUpper(w.text), ":", "") == "UID"+uid
		})
		if !ok {
			return errors.New("当前游戏窗口 UID 与库存档案未能核对")
		}
	}
	if !sidebar {
		if err = button("筛选", entry, true); err != nil {
			return err
		}
	}
	for _, step := range []struct {
		name  string
		r     screenRegion
		press bool
	}{{"驱动盘筛选", header, false}, {"重置", screenRegion{.68, .912, .817, .996}, true}, {"点击选择", screenRegion{.67, .19, .96, .38}, true}, {"套装筛选", screenRegion{.196, .146, .38, .247}, false}} {
		if err = button(step.name, step.r, step.press); err != nil {
			return err
		}
	}
	remaining := map[string]bool{}
	for _, s := range sets {
		remaining[s] = true
	}
	last := ""
	for page := 0; page < 16; page++ {
		ws, err := words(screenRegion{.425, .332, .778, .765})
		if err != nil {
			return err
		}
		var signature strings.Builder
		for _, w := range ws {
			fmt.Fprintf(&signature, "%s@%.2f/", w.text, w.y)
			if remaining[w.text] && w.confidence >= .84 {
				p := w.position
				p.y -= .035
				if err = click(p); err != nil {
					return err
				}
				delete(remaining, w.text)
			}
		}
		if len(remaining) == 0 {
			break
		}
		if page > 0 && signature.String() == last {
			break
		}
		last = signature.String()
		x, y := .66, .61
		if err = gamewindow.Input(ctx, Action{Key: "scroll_list", Mode: "foreground", X: &x, Y: &y}); err != nil {
			return err
		}
		if err = after(ctx, 550*time.Millisecond); err != nil {
			return err
		}
	}
	if len(remaining) > 0 {
		return fmt.Errorf("未在套装选择中确认全部候选套装")
	}
	if err = button("确认筛选", screenRegion{.506, .77, .696, .84}, true); err != nil {
		return err
	}
	verified := false
	for i := 0; i < 5 && !verified; i++ {
		p, err := b.frame(ctx)
		if err != nil {
			return err
		}
		w, h := p.Rect.Dx(), p.Rect.Dy()
		mask := make([]byte, w*h)
		for y := h / 5; y < h*9/10; y++ {
			for x := w * 65 / 100; x < w; x++ {
				hh, s, v := hsv(p, x, y)
				if hh >= 91 && hh <= 116 && s >= 145 && v >= 140 {
					mask[y*w+x] = 1
				}
			}
		}
		var chips []image.Rectangle
		fw, fh := float64(w), float64(h)
		for _, r := range ocr.Components(mask, w, h) {
			x, y, cw, ch := float64(r.Min.X)/fw, float64(r.Min.Y)/fh, float64(r.Dx())/fw, float64(r.Dy())/fh
			if x > .66 && x < .71 && y > .20 && y < .86 && cw > .24 && cw < .32 && ch > .022 && ch < .07 {
				chips = append(chips, r)
			}
		}
		if len(chips) == len(sets) {
			seen := map[string]bool{}
			for _, r := range chips {
				x, y, cw, ch := float64(r.Min.X), float64(r.Min.Y), float64(r.Dx()), float64(r.Dy())
				ws, err := screenWords(ctx, p, screenRegion{(x + .12*cw) / fw, (y - .12*ch) / fh, (x + .88*cw) / fw, (y + 1.12*ch) / fh}, 2)
				if err != nil {
					return err
				}
				for _, word := range ws {
					for _, set := range sets {
						if word.confidence >= .76 && strings.HasPrefix(word.text, set) {
							tail := strings.TrimPrefix(word.text, set)
							if tail == "" || !hanStart(tail) {
								seen[set] = true
							}
						}
					}
				}
			}
			verified = len(seen) == len(sets)
		}
		if !verified {
			if err = after(ctx, 360*time.Millisecond); err != nil {
				return err
			}
		}
	}
	if !verified {
		return errors.New("未能核对游戏中已选套装")
	}
	if err = button("驱动盘筛选", header, false); err != nil {
		return err
	}
	if err = click(position{.942, .047}); err != nil {
		return err
	}
	p, err := b.frame(ctx)
	if err != nil {
		return err
	}
	_, err = selectedSocket(p)
	return err
}
func hanStart(s string) bool {
	for _, r := range s {
		return r >= 0x3400 && r <= 0x9fff
	}
	return false
}
