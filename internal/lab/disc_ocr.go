package lab

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
	"zzz_helper/internal/ocr"
)

var (
	discTitleRE = regexp.MustCompile(`([\p{Han}·]{2,16})[\[【(]([1-6])[]】)]?`)
	levelRE     = regexp.MustCompile(`(?i)(?:等级|lv\.?)?(\d{1,2})/(\d{1,2})`)
	rollRE      = regexp.MustCompile(`^\+(\d)`)
	numberRE    = regexp.MustCompile(`^\d+(?:\.\d+)?%?$`)
)

const lowConfidence = "识别置信度偏低，请核对原图"

func cleanWord(s string) string { return strings.Join(strings.Fields(norm.NFKC.String(s)), "") }
func midY(w ocr.Word) int       { return (w.Box.Min.Y + w.Box.Max.Y) / 2 }
func nearSet(s, known string) bool {
	a, b := []rune(s), []rune(known)
	n := 0
	if len(a) == len(b) && len(a) >= 4 {
		for i, r := range a {
			if r != b[i] {
				n++
			}
		}
		return n == 1
	}
	if len(a) >= 3 && len(b) == len(a)+1 {
		for i := range b {
			if string(b[:i])+string(b[i+1:]) == s {
				return true
			}
		}
	}
	return false
}

func parseWords(words []ocr.Word, sets []string, readValue func(int, int) (string, float64)) inventoryReading {
	var out inventoryReading
	var raw []string
	slices.SortStableFunc(words, func(a, b ocr.Word) int { return midY(a) - midY(b) })
	for i := range words {
		words[i].Text = cleanWord(words[i].Text)
		raw = append(raw, words[i].Text)
	}
	out.Text = strings.Join(raw, "\n")
	review := func(reason string) inventoryReading { out.Reason = reason; return out }
	var title, main, sub, lvl ocr.Word
	var name string
	slot, sections := 0, 0
	for _, m := range words {
		if m.Text != "主属性" {
			continue
		}
		var last ocr.Word
		for _, w := range words {
			if midY(w) >= midY(m) {
				break
			}
			if absInt(w.Box.Min.X-m.Box.Min.X) < 6*m.Box.Dy() && discTitleRE.MatchString(w.Text) {
				last = w
			}
		}
		if last.Text == "" {
			continue
		}
		for _, w := range words {
			if midY(w) > midY(m) && w.Text == "副属性" && absInt(w.Box.Min.X-m.Box.Min.X) < 4*m.Box.Dy() {
				title, main, sub = last, m, w
				sections++
				parts := discTitleRE.FindStringSubmatch(title.Text)
				name = parts[1]
				slot, _ = strconv.Atoi(parts[2])
				break
			}
		}
	}
	if sections != 1 {
		return review("请打开一张驱动盘的详情，或裁剪至单张盘面")
	}
	if !slices.Contains(sets, name) {
		var matches []string
		for _, v := range sets {
			if nearSet(name, v) {
				matches = append(matches, v)
			}
		}
		if len(matches) == 1 {
			name = matches[0]
		}
	}
	var level []string
	for _, w := range words {
		if midY(title) < midY(w) && midY(w) < midY(main) {
			if m := levelRE.FindStringSubmatch(w.Text); m != nil {
				level = m
				lvl = w
				break
			}
		}
	}
	if level == nil {
		return review("未能完整定位等级、主属性和副属性")
	}
	if level[1] != "15" {
		out.Status = "skipped"
		out.Text = ""
		return review("仅采集 15 级驱动盘")
	}
	d := &Disc{Set: name, Slot: slot, Level: 15, Rarity: map[string]string{"15": "S", "12": "A", "9": "B"}[level[2]], Main: Stats{}, Sub: Stats{}, Unverified: true}
	out.Disc = d
	end := int(^uint(0) >> 1)
	for _, w := range words {
		if w.Text == "套装效果" && midY(w) > midY(sub) && absInt(w.Box.Min.X-sub.Box.Min.X) < sub.Box.Dy()*4 {
			end = midY(w)
			break
		}
	}
	conf, numeric := min(main.Score, sub.Score, title.Score), 1.
	total := 0.
	for _, row := range words {
		y, x, h := midY(row), row.Box.Min.X, row.Box.Dy()
		if y <= midY(main) || y >= end || x < main.Box.Min.X-h*2 || x > main.Box.Min.X+h*5 {
			continue
		}
		txt := strings.ReplaceAll(strings.ReplaceAll(row.Text, "以太属性伤害加成", "以太伤害加成"), "生命值上限", "生命值")
		label := ""
		for _, def := range StatDefs {
			if len(def.Label) > len(label) && strings.HasPrefix(txt, def.Label) {
				label = def.Label
			}
		}
		if label == "" {
			continue
		}
		suffix := strings.TrimPrefix(txt, label)
		roll := rollRE.FindStringSubmatch(suffix)
		if roll != nil {
			suffix = strings.TrimPrefix(suffix, roll[0])
		}
		valueConf := row.Score
		if !numberRE.MatchString(suffix) {
			var near *ocr.Word
			for i := range words {
				b := &words[i]
				if float64(b.Box.Min.X) <= float64(row.Box.Max.X)-float64(h)*.15 || float64(absInt(midY(*b)-y)) >= .6*float64(max(h, b.Box.Dy())) || !numberRE.MatchString(b.Text) {
					continue
				}
				if near == nil || b.Box.Min.X < near.Box.Min.X {
					near = b
				}
			}
			if near == nil {
				if readValue != nil && y > midY(sub) {
					suffix, valueConf = readValue(y, h)
				}
				if !numberRE.MatchString(suffix) {
					return review("未读到" + label + "的数值")
				}
			} else {
				suffix, valueConf = near.Text, near.Score
				if y < midY(sub) {
					cx := float64(near.Box.Max.X) - .3*float64(lvl.Box.Dy())
					cy := float64(midY(lvl))
					r := .88 * float64(lvl.Box.Dy())
					out.BadgeBounds = []int{int(cx - r), int(cy - r), int(cx + r), int(cy + r)}
				}
			}
		}
		conf = min(conf, valueConf, row.Score)
		numeric = min(numeric, valueConf)
		percent := strings.HasSuffix(suffix, "%")
		value, _ := strconv.ParseFloat(strings.TrimSuffix(suffix, "%"), 64)
		if percent {
			value = math.Round(value*1e6) / 1e8
		}
		var def StatDef
		for _, s := range StatDefs {
			if s.Label == label && s.Percent == percent {
				def = s
				break
			}
		}
		if def.Key == "" {
			return review(label + "的数值或百分号需要复核")
		}
		isSub := y >= midY(sub)
		sec := d.Main
		if isSub {
			sec = d.Sub
		}
		if _, ok := sec[def.Key]; ok {
			return review(label + "重复，请核对该行")
		}
		sec[def.Key] = value
		if isSub {
			d.SubOrder.Game = append(d.SubOrder.Game, def.Key)
			count := 0
			if roll != nil {
				count, _ = strconv.Atoi(roll[1])
				if d.SubUpgrades == nil {
					d.SubUpgrades = map[string]SubUpgrade{}
				}
				d.SubUpgrades[def.Key] = SubUpgrade{Count: count}
			}
			if d.Rarity == "S" && def.Roll > 0 {
				n := value / def.Roll
				if math.Abs(math.Round(n)-n) > .04 || roll != nil && int(math.Round(n)) != count+1 {
					return review(label + "的强化次数与数值不一致")
				}
				total += n
			}
		}
	}
	out.Confidence = math.Round(conf*10000) / 10000
	if !slices.Contains(sets, name) {
		return review("套装尚未收入目录，请核对名称后保存")
	}
	if len(d.Main) != 1 || len(d.Sub) < 1 || len(d.Sub) > 4 {
		return review("词条行数不完整")
	}
	if d.Rarity == "S" && (len(d.Sub) != 4 || total < 7.96 || total > 9.04) {
		return review("副词条数量或强化次数与当前等级不符")
	}
	if numeric < .88 || conf < .73 {
		return review(lowConfidence)
	}
	return out
}
func absInt(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func badgePresent(img *image.NRGBA, b []int) bool {
	if len(b) != 4 {
		return true
	}
	r := image.Rect(b[0], b[1], b[2], b[3])
	if r.Empty() || !r.In(img.Rect) {
		return true
	}
	count := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			i := img.PixOffset(x, y)
			p := img.Pix[i : i+3]
			hi := max(p[0], p[1], p[2])
			if hi > 100 || hi-min(p[0], p[1], p[2]) > 35 {
				count++
			}
		}
	}
	return float64(count) > .045*float64(r.Dx()*r.Dy())
}

func discRecognition(ctx context.Context, raw []byte, sets []string, detail bool) (inventoryReading, error) {
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return inventoryReading{}, err
	}
	engine, err := ocr.Open()
	if err != nil {
		return inventoryReading{}, err
	}
	img := ocr.Pixels(src)
	parse := func(p *image.NRGBA, bgr bool, reader func(int, int) (string, float64)) (inventoryReading, error) {
		words, err := engine.Words(ctx, p, bgr)
		if err != nil {
			return inventoryReading{}, err
		}
		return parseWords(words, sets, reader), nil
	}
	var result inventoryReading
	normalized := false
	if detail {
		if clean, _ := inventoryText(img); clean != nil {
			result, err = parse(clean, false, nil)
			if err != nil {
				return result, err
			}
			normalized = result.Disc != nil && result.Reason == ""
		}
		if !normalized {
			rows := ocr.Crop(img, image.Rect(0, 0, img.Rect.Dx(), int(math.Round(float64(img.Rect.Dy())*.64))))
			result, err = parse(rows, false, func(y, h int) (string, float64) { return readDiscValue(engine, img, y, h) })
			if err != nil {
				return result, err
			}
		}
	}
	if !detail || result.Reason != "" {
		result, err = parse(img, true, nil)
		normalized = false
		if err != nil {
			return result, err
		}
	}
	if result.Disc != nil && result.Reason == lowConfidence && img.Rect.Dx()*img.Rect.Dy() < 2000000 {
		check, err := parse(ocr.Resize(img, int(math.Round(1.4*float64(img.Rect.Dx()))), int(math.Round(1.4*float64(img.Rect.Dy())))), false, nil)
		if err != nil {
			return result, err
		}
		if check.Reason == "" && reflect.DeepEqual(result.Disc, check.Disc) {
			result.Reason = ""
			result.Confidence = check.Confidence
		}
	}
	if result.Disc != nil {
		result.Disc.Unverified = badgePresent(img, result.BadgeBounds)
	}
	if !normalized {
		result.BadgeBounds = nil
	}
	return result, nil
}

func readDiscValue(e *ocr.Engine, p *image.NRGBA, y, h int) (string, float64) {
	w := p.Rect.Dx()
	box := image.Rect(int(.71*float64(w)), max(0, y-int(.8*float64(h))), int(.985*float64(w)), min(p.Rect.Dy(), y+int(.8*float64(h))))
	var bounds image.Rectangle
	gray := func(x, y int) uint8 {
		c := p.NRGBAAt(x, y)
		return uint8((299*int(c.R) + 587*int(c.G) + 114*int(c.B) + 500) / 1000)
	}
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if gray(x, y) > 165 {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if bounds.Empty() {
		return "", 0
	}
	glyph := image.NewNRGBA(image.Rect(0, 0, bounds.Dx()+10, bounds.Dy()+10))
	for y := 0; y < bounds.Dy(); y++ {
		for x := 0; x < bounds.Dx(); x++ {
			v := gray(x+bounds.Min.X, y+bounds.Min.Y)
			i := glyph.PixOffset(x+5, y+5)
			copy(glyph.Pix[i:i+4], []byte{v, v, v, 255})
		}
	}
	var first string
	confidence := 1.
	for _, s := range []int{2, 3} {
		text, c, err := e.Line(ocr.Resize(glyph, glyph.Rect.Dx()*s, glyph.Rect.Dy()*s), false)
		text = cleanWord(text)
		if err != nil || c < .98 || !numberRE.MatchString(text) || first != "" && first != text {
			return "", 0
		}
		first = text
		confidence = min(c, confidence)
	}
	return first, confidence
}

// Report when both attribute headings are opaque. Small windows can still be
// read by OCR, but their glyphs have too few pixels for a reliable cache key.
func inventoryText(p *image.NRGBA) (*image.NRGBA, bool) {
	w, h := p.Rect.Dx(), p.Rect.Dy()
	if w == 0 || h == 0 || math.Abs(float64(w)/float64(h)-.488) > .014 {
		return nil, false
	}
	round := func(v float64, n int) int { return int(math.RoundToEven(v * float64(n))) }
	out := image.NewNRGBA(image.Rect(0, 0, w, round(.60, h)))
	region := func(a, b, c, d float64) image.Rectangle {
		return image.Rect(round(a, w), round(b, h), round(c, w), round(d, h))
	}
	drawMask := func(r image.Rectangle, threshold byte) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				i := p.PixOffset(x, y)
				rgb := p.Pix[i : i+3]
				if max(rgb[0], rgb[1], rgb[2]) > threshold {
					j := out.PixOffset(x, y)
					copy(out.Pix[j:j+4], []byte{255, 255, 255, 255})
				}
			}
		}
	}
	drawMask(region(.035, .008, .98, .081), 249)
	drawMask(region(.16, .083, .79, .15), 170)
	for _, ys := range [][2]float64{{.157, .201}, {.28, .324}} {
		r := region(.037, ys[0], .24, ys[1])
		var counts [256]int
		best := 0
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				i := p.PixOffset(x, y)
				g := p.Pix[i]
				if g >= 100 && g <= 180 && g == p.Pix[i+1] && g == p.Pix[i+2] {
					counts[g]++
					if counts[g] > counts[best] {
						best = int(g)
					}
				}
			}
		}
		if r.Empty() || float64(counts[best]) < .03*float64(r.Dx()*r.Dy()) {
			return nil, false
		}
		width := max(1, int(math.RoundToEven(float64(h)/535)))
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				i := p.PixOffset(x, y)
				if int(p.Pix[i]) == best && p.Pix[i] == p.Pix[i+1] && p.Pix[i] == p.Pix[i+2] {
					for j := max(r.Min.X, x-(width-1)/2); j <= min(r.Max.X-1, x+width/2); j++ {
						k := out.PixOffset(j, y)
						copy(out.Pix[k:k+4], []byte{255, 255, 255, 255})
					}
				}
			}
		}
	}
	if w < 220 {
		return nil, true
	}
	drawMask(region(.076, .21, .955, .265), 150)
	for _, top := range []float64{.327, .392, .457, .522} {
		drawMask(region(.076, top, .955, top+.055), 150)
	}
	return out, true
}

func assignReading(r inventoryReading, out any) error {
	switch v := out.(type) {
	case *Scan:
		*v = r.Scan
	case *inventoryReading:
		*v = r
	default:
		return fmt.Errorf("unexpected OCR response %T", out)
	}
	return nil
}
