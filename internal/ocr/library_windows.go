package ocr

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

func openRuntime(dir string) (uintptr, error) {
	h, err := windows.LoadLibraryEx(filepath.Join(dir, "onnxruntime.dll"), 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return 0, err
	}
	addr, err := windows.GetProcAddress(h, "OrtGetApiBase")
	if err != nil {
		windows.FreeLibrary(h)
	}
	return addr, err
}
