package gamewindow

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// This opt-in integration check needs an interactive Windows desktop. It creates
// its own no-activate window and never searches for or sends input to a game.
func TestCaptureOwnedWindow(t *testing.T) {
	if os.Getenv("ZZZ_TEST_WINDOW_CAPTURE") != "1" {
		t.Skip("requires an interactive Windows desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	enableDPIAwareness()
	result, _, _ := combase.NewProc("RoInitialize").Call(1)
	if err := hr("RoInitialize", result); err != nil {
		t.Fatal(err)
	}
	defer combase.NewProc("RoUninitialize").Call()
	className, _ := windows.UTF16PtrFromString("STATIC")
	title, _ := windows.UTF16PtrFromString("Drive Lab capture test")
	hwnd, _, err := user.NewProc("CreateWindowExW").Call(0x40000, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)), 0x00CF0001, 20, 20, 300, 160, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(err)
	}
	defer user.NewProc("DestroyWindow").Call(hwnd)
	user.NewProc("ShowWindow").Call(hwnd, 4)
	user.NewProc("UpdateWindow").Call(hwnd)
	var area rect
	if ok, _, e := clientRect.Call(hwnd, uintptr(unsafe.Pointer(&area))); ok == 0 {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var s stream
	defer s.close()
	frame, err := s.read(ctx, client{hwnd, Window{Running: true, Width: int(area.Right), Height: int(area.Bottom)}})
	if err != nil {
		t.Fatal(err)
	}
	if frame.Rect.Dx() != int(area.Right) || frame.Rect.Dy() != int(area.Bottom) {
		t.Fatalf("captured %v instead of the client area", frame.Rect)
	}
}
