// Package gamewindow operates only on the verified ZZZ game client.
package gamewindow

import (
	"context"
	"image"
)

type Window struct {
	Running   bool `json:"running"`
	Minimized bool `json:"minimized"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
}
type Action struct {
	Key  string   `json:"key" jsonschema:"up, down, left, right, enter, escape, inventory, click, discs_next or discs_previous"`
	Mode string   `json:"mode,omitempty" jsonschema:"background for game window messages; foreground for input verified on the game window"`
	X    *float64 `json:"x,omitempty"`
	Y    *float64 `json:"y,omitempty"`
}
type Frames interface {
	Read(context.Context) (*image.NRGBA, error)
	Close()
}
