package gamewindow

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var user = windows.NewLazySystemDLL("user32.dll")
var enumWindows = user.NewProc("EnumWindows")
var visible = user.NewProc("IsWindowVisible")
var minimized = user.NewProc("IsIconic")
var processID = user.NewProc("GetWindowThreadProcessId")
var clientRect = user.NewProc("GetClientRect")
var clientToScreen = user.NewProc("ClientToScreen")
var foreground = user.NewProc("GetForegroundWindow")
var getAncestor = user.NewProc("GetAncestor")
var windowAt = user.NewProc("WindowFromPoint")
var cursor = user.NewProc("SetCursorPos")
var post = user.NewProc("PostMessageW")
var mouse = user.NewProc("mouse_event")
var keybd = user.NewProc("keybd_event")
var dpi sync.Once

type rect struct{ Left, Top, Right, Bottom int32 }
type point struct{ X, Y int32 }
type client struct {
	handle uintptr
	Window
}

func enableDPIAwareness() {
	dpi.Do(func() {
		p := user.NewProc("SetProcessDpiAwarenessContext")
		if p.Find() == nil {
			p.Call(^uintptr(3))
		}
	})
}

func gameClient() (client, error) {
	enableDPIAwareness()
	var best client
	r, _, err := enumWindows.Call(enumProc, uintptr(unsafe.Pointer(&best)))
	if r == 0 {
		return best, fmt.Errorf("枚举游戏窗口: %w", err)
	}
	return best, nil
}

var enumProc = syscall.NewCallback(func(h uintptr, best *client) uintptr {
	v, _, _ := visible.Call(h)
	if v == 0 {
		return 1
	}
	var pid uint32
	processID.Call(h, uintptr(unsafe.Pointer(&pid)))
	ph, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 1
	}
	defer windows.CloseHandle(ph)
	var path [1024]uint16
	sz := uint32(len(path))
	if windows.QueryFullProcessImageName(ph, 0, &path[0], &sz) != nil {
		return 1
	}
	name := strings.ToLower(filepath.Base(windows.UTF16ToString(path[:sz])))
	if name != "zenlesszonezero.exe" && name != "绝区零.exe" {
		return 1
	}
	var r rect
	ok, _, _ := clientRect.Call(h, uintptr(unsafe.Pointer(&r)))
	if ok == 0 || r.Right <= 200 || r.Bottom <= 150 {
		return 1
	}
	if int(r.Right)*int(r.Bottom) > best.Width*best.Height {
		icon, _, _ := minimized.Call(h)
		*best = client{h, Window{true, icon != 0, int(r.Right), int(r.Bottom)}}
	}
	return 1
})

func Detect() (Window, error) { c, err := gameClient(); return c.Window, err }
func usable() (client, error) {
	c, err := gameClient()
	if err != nil {
		return c, err
	}
	if !c.Running {
		return c, errors.New("未检测到绝区零游戏窗口")
	}
	if c.Minimized {
		return c, errors.New("请还原游戏窗口后再采集")
	}
	return c, nil
}
func delay(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
func Input(ctx context.Context, a Action) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c, err := usable()
	if err != nil {
		return err
	}
	h := c.handle
	if a.Mode != "" && a.Mode != "foreground" && a.Mode != "background" {
		return errors.New("请选择前台或后台输入")
	}
	active := func() bool { v, _, _ := foreground.Call(); return v == h }
	fg := a.Mode == "foreground"
	if fg && !active() {
		user.NewProc("SetForegroundWindow").Call(h)
		if err := delay(ctx, 120*time.Millisecond); err != nil {
			return err
		}
		if !active() {
			return errors.New("游戏未取得焦点，已取消输入")
		}
	}
	send := func(msg, w, l uintptr) error {
		r, _, err := post.Call(h, msg, w, l)
		if r == 0 {
			return fmt.Errorf("游戏窗口拒绝输入: %w", err)
		}
		return nil
	}
	if a.Key == "click" || a.Key == "scroll_list" {
		if a.X == nil || a.Y == nil || math.IsNaN(*a.X) || math.IsNaN(*a.Y) || *a.X < 0 || *a.X > 1 || *a.Y < 0 || *a.Y > 1 {
			return errors.New("点击位置须为 0 到 1 的客户区坐标")
		}
		p := point{int32(math.Round(*a.X * float64(c.Width-1))), int32(math.Round(*a.Y * float64(c.Height-1)))}
		if fg {
			ok, _, _ := clientToScreen.Call(h, uintptr(unsafe.Pointer(&p)))
			at, _, _ := windowAt.Call(uintptr(uint32(p.X)) | uintptr(uint64(uint32(p.Y))<<32))
			root, _, _ := getAncestor.Call(at, 2)
			if ok == 0 || root != h {
				return errors.New("点击位置被其他窗口遮挡")
			}
			ok, _, _ = cursor.Call(uintptr(p.X), uintptr(p.Y))
			if ok == 0 || !active() {
				return errors.New("游戏未取得焦点，已取消点击")
			}
			if a.Key == "scroll_list" {
				delta := int32(-360)
				mouse.Call(0x800, 0, 0, uintptr(uint32(delta)), 0)
				return nil
			}
			mouse.Call(2, 0, 0, 0, 0)
			defer mouse.Call(4, 0, 0, 0, 0)
			return delay(ctx, 50*time.Millisecond)
		}
		if a.Key == "scroll_list" {
			return errors.New("套装翻页需要前台游戏输入")
		}
		l := uintptr(uint32(p.Y)<<16 | uint32(p.X))
		if err = send(0x200, 0, l); err != nil {
			return err
		}
		if err = send(0x201, 1, l); err != nil {
			return err
		}
		return send(0x202, 0, l)
	}
	vk := map[string]uintptr{"up": 38, "down": 40, "left": 37, "right": 39, "enter": 13, "escape": 27, "inventory": 66}[a.Key]
	if vk == 0 {
		return errors.New("未识别的游戏窗口操作")
	}
	scan, _, _ := user.NewProc("MapVirtualKeyW").Call(vk, 0)
	if fg {
		if !active() {
			return errors.New("游戏未取得焦点，已取消输入")
		}
		keybd.Call(vk, scan, 0, 0)
		defer keybd.Call(vk, scan, 2, 0)
		return delay(ctx, 60*time.Millisecond)
	}
	l := scan<<16 | 1
	if err = send(0x100, vk, l); err != nil {
		return err
	}
	return send(0x101, vk, l|3<<30)
}
