package gamewindow

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var combase = windows.NewLazySystemDLL("combase.dll")
var d3d = windows.NewLazySystemDLL("d3d11.dll")
var frameBounds = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")

// Interfaces from windows.graphics.capture.interop.h, windows.graphics.capture.h
// and windows.graphics.directx.direct3d11.interop.h in the Windows SDK.
var itemInterop = guid("{3628E81B-3CAC-4C60-B7F4-23CE0E0C3356}")
var itemIID = guid("{79C3F95B-31F7-4EC2-A464-632EF5D30760}")
var poolStatics = guid("{589B103F-6BBC-5DF5-A991-02E28B3B66D5}")
var dxgiDevice = guid("{54EC77FA-1377-44E6-8C32-88FD5F44C84C}")
var dxgiAccess = guid("{A9B3D012-3DF2-4EE3-B8D1-8695F457D3C1}")
var textureIID = guid("{6F15AAF2-D208-4E89-9AB4-489535D34F9C}")
var closable = guid("{30D5A829-7FA4-4026-83BB-D75BAE4EA99E}")
var sessionCursor = guid("{2C39AE40-7D2E-5044-804E-8B6799D4CF9E}")
var sessionBorder = guid("{F2CDD966-22AE-5EA1-9596-3A289344C3BE}")

func guid(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

type comObject struct{ table *[128]uintptr }

// Win32 writes through the pointers passed in args during this synchronous call.
//
//go:uintptrescapes
func (c *comObject) call(index int, args ...uintptr) uintptr {
	a := append([]uintptr{uintptr(unsafe.Pointer(c))}, args...)
	r, _, _ := syscall.SyscallN(c.table[index], a...)
	return r
}
func (c *comObject) release() {
	if c != nil {
		c.call(2)
	}
}
func (c *comObject) query(iid *windows.GUID) (*comObject, error) {
	var r *comObject
	err := hr("QueryInterface", c.call(0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&r))))
	return r, err
}
func (c *comObject) close() {
	if c == nil {
		return
	}
	if q, e := c.query(&closable); e == nil {
		q.call(6)
		q.release()
	}
	c.release()
}
func hr(stage string, r uintptr) error {
	if int32(r) < 0 {
		return fmt.Errorf("%s HRESULT 0x%08x", stage, uint32(r))
	}
	return nil
}
func factory(name string, id *windows.GUID) (*comObject, error) {
	str, _ := windows.UTF16FromString(name)
	var h uintptr
	r, _, _ := combase.NewProc("WindowsCreateString").Call(uintptr(unsafe.Pointer(&str[0])), uintptr(len(str)-1), uintptr(unsafe.Pointer(&h)))
	if err := hr("WindowsCreateString", r); err != nil {
		return nil, err
	}
	defer combase.NewProc("WindowsDeleteString").Call(h)
	var out *comObject
	r, _, _ = combase.NewProc("RoGetActivationFactory").Call(h, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&out)))
	return out, hr("RoGetActivationFactory", r)
}

type textureDesc struct{ Width, Height, Mips, Array, Format, Samples, Quality, Usage, Bind, CPU, Misc uint32 }
type stream struct {
	dev, immediate, rtdev, item, pool, session, staging *comObject
	hwnd                                                uintptr
	w, h                                                int
}

func (s *stream) close() {
	s.session.close()
	s.pool.close()
	s.item.release()
	s.staging.release()
	s.rtdev.release()
	s.immediate.release()
	s.dev.release()
	*s = stream{}
}
func (s *stream) start(c client) error {
	create := d3d.NewProc("D3D11CreateDevice")
	var level uint32
	r, _, _ := create.Call(0, 1, 0, 0x20, 0, 0, 7, uintptr(unsafe.Pointer(&s.dev)), uintptr(unsafe.Pointer(&level)), uintptr(unsafe.Pointer(&s.immediate)))
	if int32(r) < 0 {
		r, _, _ = create.Call(0, 5, 0, 0x20, 0, 0, 7, uintptr(unsafe.Pointer(&s.dev)), uintptr(unsafe.Pointer(&level)), uintptr(unsafe.Pointer(&s.immediate)))
	}
	if err := hr("D3D11CreateDevice", r); err != nil {
		return err
	}
	dx, err := s.dev.query(&dxgiDevice)
	if err != nil {
		return err
	}
	defer dx.release()
	r, _, _ = d3d.NewProc("CreateDirect3D11DeviceFromDXGIDevice").Call(uintptr(unsafe.Pointer(dx)), uintptr(unsafe.Pointer(&s.rtdev)))
	if err = hr("CreateDirect3D11DeviceFromDXGIDevice", r); err != nil {
		return err
	}
	item, err := factory("Windows.Graphics.Capture.GraphicsCaptureItem", &itemInterop)
	if err != nil {
		return err
	}
	defer item.release()
	if err = hr("CreateForWindow", item.call(3, c.handle, uintptr(unsafe.Pointer(&itemIID)), uintptr(unsafe.Pointer(&s.item)))); err != nil {
		return err
	}
	var size struct{ Width, Height int32 }
	if err = hr("get_Size", s.item.call(7, uintptr(unsafe.Pointer(&size)))); err != nil {
		return err
	}
	f, err := factory("Windows.Graphics.Capture.Direct3D11CaptureFramePool", &poolStatics)
	if err != nil {
		return err
	}
	defer f.release()
	packed := uintptr(uint64(uint32(size.Height))<<32 | uint64(uint32(size.Width)))
	if err = hr("CreateFreeThreaded", f.call(6, uintptr(unsafe.Pointer(s.rtdev)), 87, 2, packed, uintptr(unsafe.Pointer(&s.pool)))); err != nil {
		return err
	}
	if err = hr("CreateCaptureSession", s.pool.call(10, uintptr(unsafe.Pointer(s.item)), uintptr(unsafe.Pointer(&s.session)))); err != nil {
		return err
	}
	for _, iid := range []*windows.GUID{&sessionCursor, &sessionBorder} {
		if o, e := s.session.query(iid); e == nil {
			o.call(7, 0)
			o.release()
		}
	}
	if err = hr("StartCapture", s.session.call(6)); err != nil {
		return err
	}
	s.hwnd, s.w, s.h = c.handle, c.Width, c.Height
	return nil
}
func (s *stream) next() (*comObject, error) {
	var f *comObject
	err := hr("TryGetNextFrame", s.pool.call(7, uintptr(unsafe.Pointer(&f))))
	return f, err
}
func (s *stream) read(ctx context.Context, c client) (*image.NRGBA, error) {
	fresh := s.hwnd != c.handle || s.w != c.Width || s.h != c.Height
	for attempt := 0; attempt < 2; attempt++ {
		if fresh || attempt > 0 {
			s.close()
			if err := s.start(c); err != nil {
				s.close()
				return nil, err
			}
		} else {
			// Discard queued pre-click frames. A still surface is reopened below.
			for i := 0; i < 2; i++ {
				f, err := s.next()
				if err != nil {
					s.close()
					return nil, err
				}
				if f == nil {
					break
				}
				f.close()
			}
		}
		wait := time.Second
		if fresh || attempt > 0 {
			wait = 8 * time.Second
		}
		until := time.Now().Add(wait)
		for time.Now().Before(until) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			f, err := s.next()
			if err != nil {
				s.close()
				return nil, err
			}
			if f != nil {
				defer f.close()
				return s.pixels(c, f)
			}
			if err = delay(ctx, 15*time.Millisecond); err != nil {
				return nil, err
			}
		}
	}
	return nil, errors.New("游戏窗口未返回画面，请还原窗口再试")
}
func (s *stream) pixels(c client, f *comObject) (*image.NRGBA, error) {
	var surface *comObject
	if err := hr("get_Surface", f.call(6, uintptr(unsafe.Pointer(&surface)))); err != nil {
		return nil, err
	}
	defer surface.release()
	access, err := surface.query(&dxgiAccess)
	if err != nil {
		return nil, err
	}
	defer access.release()
	var src *comObject
	if err = hr("GetInterface", access.call(3, uintptr(unsafe.Pointer(&textureIID)), uintptr(unsafe.Pointer(&src)))); err != nil {
		return nil, err
	}
	defer src.release()
	var desc textureDesc
	src.call(10, uintptr(unsafe.Pointer(&desc)))
	if desc.Width == 0 || desc.Height == 0 || uint64(desc.Width)*uint64(desc.Height) > 32000000 {
		return nil, errors.New("游戏窗口纹理尺寸无效")
	}
	if s.staging != nil {
		var prev textureDesc
		s.staging.call(10, uintptr(unsafe.Pointer(&prev)))
		if prev.Width != desc.Width || prev.Height != desc.Height {
			s.staging.release()
			s.staging = nil
		}
	}
	if s.staging == nil {
		desc.Usage, desc.Bind, desc.CPU, desc.Misc = 3, 0, 0x20000, 0
		if err = hr("CreateTexture2D", s.dev.call(5, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&s.staging)))); err != nil {
			return nil, err
		}
	}
	s.immediate.call(47, uintptr(unsafe.Pointer(s.staging)), uintptr(unsafe.Pointer(src)))
	var mapped struct {
		Data                 unsafe.Pointer
		RowPitch, DepthPitch uint32
	}
	if err = hr("Map", s.immediate.call(14, uintptr(unsafe.Pointer(s.staging)), 0, 1, 0, uintptr(unsafe.Pointer(&mapped)))); err != nil {
		return nil, err
	}
	defer s.immediate.call(15, uintptr(unsafe.Pointer(s.staging)), 0)
	x, y := 0, 0
	if c.Width != int(desc.Width) || c.Height != int(desc.Height) {
		var box rect
		var p point
		r, _, _ := frameBounds.Call(c.handle, 9, uintptr(unsafe.Pointer(&box)), unsafe.Sizeof(box))
		ok, _, _ := clientToScreen.Call(c.handle, uintptr(unsafe.Pointer(&p)))
		if int32(r) < 0 || ok == 0 {
			return nil, errors.New("无法确定游戏客户区")
		}
		x, y = int(p.X-box.Left), int(p.Y-box.Top)
	}
	if x < 0 || y < 0 || x+c.Width > int(desc.Width) || y+c.Height > int(desc.Height) || int(mapped.RowPitch) < int(desc.Width)*4 {
		return nil, fmt.Errorf("游戏客户区 %dx%d 位于 (%d,%d)，超出 %dx%d 截图范围，请重新采集", c.Width, c.Height, x, y, desc.Width, desc.Height)
	}
	img := image.NewNRGBA(image.Rect(0, 0, c.Width, c.Height))
	buf := unsafe.Slice((*byte)(mapped.Data), int(mapped.RowPitch)*int(desc.Height))
	for row := 0; row < c.Height; row++ {
		base := (y+row)*int(mapped.RowPitch) + 4*x
		line := buf[base : base+4*c.Width]
		dest := img.Pix[row*img.Stride:]
		for i := 0; i < len(line); i += 4 {
			dest[i], dest[i+1], dest[i+2], dest[i+3] = line[i+2], line[i+1], line[i], 255
		}
	}
	var sum, sq [3]float64
	for iy := 0; iy < 45; iy++ {
		for ix := 0; ix < 80; ix++ {
			i := img.PixOffset(ix*c.Width/80, iy*c.Height/45)
			for ch := range sum {
				v := float64(img.Pix[i+ch])
				sum[ch] += v
				sq[ch] += v * v
			}
		}
	}
	for i := range sum {
		if sq[i]/3600-math.Pow(sum[i]/3600, 2) >= 4 {
			return img, nil
		}
	}
	return nil, errors.New("游戏窗口返回空白帧，请尝试窗口化或无边框模式")
}

type frameRequest struct {
	ctx   context.Context
	reply chan frameReply
}
type frameReply struct {
	img *image.NRGBA
	err error
}
type reader struct {
	requests chan frameRequest
	done     chan struct{}
	once     sync.Once
}

func NewFrames() Frames {
	r := &reader{requests: make(chan frameRequest), done: make(chan struct{})}
	go r.run()
	return r
}
func (r *reader) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(r.done)
	result, _, _ := combase.NewProc("RoInitialize").Call(1)
	initErr := hr("RoInitialize", result)
	if initErr == nil {
		defer combase.NewProc("RoUninitialize").Call()
	}
	var s stream
	defer s.close()
	for req := range r.requests {
		var res frameReply
		res.err = initErr
		if res.err == nil {
			var c client
			c, res.err = usable()
			if res.err == nil {
				res.img, res.err = s.read(req.ctx, c)
			}
		}
		req.reply <- res
	}
}
func (r *reader) Read(ctx context.Context) (*image.NRGBA, error) {
	reply := make(chan frameReply, 1)
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r.requests <- frameRequest{ctx, reply}:
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-reply:
		return res.img, res.err
	}
}
func (r *reader) Close() { r.once.Do(func() { close(r.requests); <-r.done }) }
