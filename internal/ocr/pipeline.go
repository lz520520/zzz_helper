package ocr

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"math"
	"slices"
	"strings"
)

// Word coordinates are relative to the input image's top-left pixel.
type Word struct {
	Box   image.Rectangle
	Text  string
	Score float64
}

func Pixels(img image.Image) *image.NRGBA {
	if p, ok := img.(*image.NRGBA); ok && p.Bounds().Min == (image.Point{}) {
		return p
	}
	r := img.Bounds()
	p := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(p, p.Bounds(), img, r.Min, draw.Src)
	return p
}
func Crop(img *image.NRGBA, rect image.Rectangle) *image.NRGBA { return Pixels(img.SubImage(rect)) }
func Resize(img *image.NRGBA, width, height int) *image.NRGBA {
	if img.Rect.Dx() == width && img.Rect.Dy() == height {
		return img
	}
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	type sample struct {
		lo, hi int
		weight float64
	}
	axis := func(a, b int) []sample {
		m := make([]sample, b)
		for i := range m {
			v := max(0, min(float64(a-1), (float64(i)+.5)*float64(a)/float64(b)-.5))
			k := int(v)
			m[i] = sample{k, min(k+1, a-1), v - float64(k)}
		}
		return m
	}
	xs, ys := axis(img.Rect.Dx(), width), axis(img.Rect.Dy(), height)
	for y, b := range ys {
		for x, a := range xs {
			src := img.Pix
			d := y*dst.Stride + 4*x
			for k := 0; k < 3; k++ {
				u, v := a.lo*4+k, a.hi*4+k
				top := float64(src[b.lo*img.Stride+u])*(1-a.weight) + float64(src[b.lo*img.Stride+v])*a.weight
				bottom := float64(src[b.hi*img.Stride+u])*(1-a.weight) + float64(src[b.hi*img.Stride+v])*a.weight
				dst.Pix[d+k] = byte(math.Round(top*(1-b.weight) + bottom*b.weight))
			}
			dst.Pix[d+3] = 255
		}
	}
	return dst
}
func tensor(img *image.NRGBA, stride int, bgr bool) []float32 {
	h, w := img.Rect.Dy(), img.Rect.Dx()
	plane := h * stride
	v := make([]float32, plane*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			src := y*img.Stride + x*4
			d := y*stride + x
			for c := 0; c < 3; c++ {
				ch := c
				if bgr {
					ch = 2 - c
				}
				v[c*plane+d] = float32(img.Pix[src+ch])/127.5 - 1
			}
		}
	}
	return v
}
func (e *Engine) Line(img *image.NRGBA, bgr bool) (string, float64, error) {
	if img.Rect.Empty() {
		return "", 0, nil
	}
	w := int(math.Ceil(48 * float64(img.Rect.Dx()) / float64(img.Rect.Dy())))
	if w > 8192 {
		return "", 0, fmt.Errorf("OCR text line is too wide")
	}
	span := max(320, w)
	buf := tensor(Resize(img, w, 48), span, bgr)
	var s strings.Builder
	sum, n := 0.0, 0
	classes := len(e.alphabet)
	err := e.infer(e.rec, buf, 48, span, func(p []float32) error {
		if len(p)%classes != 0 {
			return fmt.Errorf("OCR alphabet mismatch")
		}
		prev := -1
		for i := 0; i < len(p); i += classes {
			row := p[i : i+classes]
			best := 0
			for j, v := range row {
				if v > row[best] {
					best = j
				}
			}
			if best != 0 && best != prev {
				s.WriteString(e.alphabet[best])
				sum += float64(row[best])
				n++
			}
			prev = best
		}
		return nil
	})
	if n == 0 {
		return "", 0, err
	}
	return s.String(), sum / float64(n), err
}

// Components returns the eight-connected components of a binary mask. A
// component's bounds include every pixel and use image.Rectangle's open Max.
func Components(mask []byte, w, h int) []image.Rectangle {
	var out []image.Rectangle
	var q []int
	for i, v := range mask {
		if v == 0 {
			continue
		}
		mask[i] = 0
		q = append(q[:0], i)
		x, y := i%w, i/w
		r := image.Rect(x, y, x+1, y+1)
		for off := 0; off < len(q); off++ {
			k := q[off]
			x, y = k%w, k/w
			r.Min.X = min(r.Min.X, x)
			r.Max.X = max(r.Max.X, x+1)
			r.Min.Y = min(r.Min.Y, y)
			r.Max.Y = max(r.Max.Y, y+1)
			for py := max(y-1, 0); py <= min(y+1, h-1); py++ {
				for px := max(x-1, 0); px <= min(x+1, w-1); px++ {
					j := py*w + px
					if mask[j] != 0 {
						mask[j] = 0
						q = append(q, j)
					}
				}
			}
		}
		out = append(out, r)
	}
	return out
}

func (e *Engine) Words(ctx context.Context, img *image.NRGBA, bgr bool) ([]Word, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w < 1 || h < 1 {
		return nil, nil
	}
	originalW, originalH := w, h
	snap := func(n float64) int { return max(32, int(math.RoundToEven(math.Floor(n)/32))*32) }
	if max(w, h) > 2000 || min(w, h) < 30 {
		scale := min(1., 2000/float64(max(w, h)))
		scale = max(scale, 30/float64(min(w, h)))
		w, h = snap(float64(w)*scale), snap(float64(h)*scale)
		if int64(w)*int64(h) > 20_000_000 {
			return nil, fmt.Errorf("OCR image aspect ratio too large")
		}
		img = Resize(img, w, h)
	}
	pad := 0
	if h <= 30 || w > 8*h {
		pad = (max(w/8, 30)*2 - h) / 2
		if int64(w)*int64(h+2*pad) > 20_000_000 {
			return nil, fmt.Errorf("OCR image aspect ratio too large")
		}
		dst := image.NewNRGBA(image.Rect(0, 0, w, h+pad*2))
		draw.Draw(dst, img.Rect.Add(image.Pt(0, pad)), img, img.Rect.Min, draw.Src)
		img = dst
	}
	height := img.Rect.Dy()
	scale := max(1., 736/float64(min(w, height)))
	dw, dh := snap(float64(w)*scale), snap(float64(height)*scale)
	if int64(dw)*int64(dh) > 12_000_000 {
		return nil, fmt.Errorf("OCR detection image too large")
	}
	buf := tensor(Resize(img, dw, dh), dw, bgr)
	var boxes []image.Rectangle
	err := e.infer(e.det, buf, dh, dw, func(p []float32) error {
		if len(p) != dw*dh {
			return fmt.Errorf("OCR detector returned %d pixels for %dx%d", len(p), dw, dh)
		}
		mask := make([]byte, len(p))
		for i, v := range p {
			if v > .3 {
				x, y := i%dw, i/dw
				for yy := y; yy <= min(y+1, dh-1); yy++ {
					for xx := x; xx <= min(x+1, dw-1); xx++ {
						mask[yy*dw+xx] = 1
					}
				}
			}
		}
		for _, r := range Components(mask, dw, dh) {
			rw, rh := r.Dx()-1, r.Dy()-1
			if min(rw, rh) < 3 {
				continue
			}
			var sum float64
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for _, v := range p[y*dw+r.Min.X : y*dw+r.Max.X] {
					sum += float64(v)
				}
			}
			if sum/float64(r.Dx()*r.Dy()) < .5 {
				continue
			}
			d := int(math.Round(float64(rw*rh) * 1.6 / float64(2*(rw+rh))))
			r.Min = r.Min.Sub(image.Pt(d, d))
			r.Max = r.Max.Add(image.Pt(d-1, d-1))
			to := func(n, from, to int) int {
				return max(0, min(to-1, int(math.RoundToEven(float64(n*to)/float64(from)))))
			}
			r = image.Rect(to(r.Min.X, dw, w), to(r.Min.Y, dh, height), to(r.Max.X, dw, w), to(r.Max.Y, dh, height))
			if min(r.Dx(), r.Dy()) > 3 {
				boxes = append(boxes, r)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(boxes, func(a, b image.Rectangle) int { return a.Min.Y - b.Min.Y })
	var words []Word
	for _, r := range boxes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		txt, score, err := e.Line(Crop(img, r), bgr)
		if err != nil {
			return nil, err
		}
		if txt == "" || score < .5 {
			continue
		}
		r = r.Sub(image.Pt(0, pad))
		r.Min.X = r.Min.X * originalW / w
		r.Max.X = r.Max.X * originalW / w
		r.Min.Y = r.Min.Y * originalH / h
		r.Max.Y = r.Max.Y * originalH / h
		words = append(words, Word{r, txt, score})
	}
	return words, nil
}
