//go:build !windows

package ocr

import (
	"path/filepath"
	"runtime"

	"github.com/ebitengine/purego"
)

func openRuntime(dir string) (uintptr, error) {
	name := "libonnxruntime.so.1.32.0"
	if runtime.GOOS == "darwin" {
		name = "libonnxruntime.1.32.0.dylib"
	}
	h, err := purego.Dlopen(filepath.Join(dir, name), purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return 0, err
	}
	return purego.Dlsym(h, "OrtGetApiBase")
}
