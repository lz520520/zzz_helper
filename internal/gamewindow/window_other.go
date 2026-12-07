//go:build !windows

package gamewindow

import (
	"context"
	"errors"
	"image"
)

var errPlatform = errors.New("自动窗口采集需要 Windows 游戏主机")

func Detect() (Window, error)             { return Window{}, errPlatform }
func Input(context.Context, Action) error { return errPlatform }

type noFrames struct{}

func NewFrames() Frames                                     { return noFrames{} }
func (noFrames) Read(context.Context) (*image.NRGBA, error) { return nil, errPlatform }
func (noFrames) Close()                                     {}
