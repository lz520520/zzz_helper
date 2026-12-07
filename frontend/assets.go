// Package frontend provides the web application built by Vite.
package frontend

import (
	"embed"
	"io/fs"
)

//go:embed dist
var build embed.FS

func Assets() fs.FS {
	assets, err := fs.Sub(build, "dist")
	if err != nil {
		panic(err)
	}
	return assets
}
