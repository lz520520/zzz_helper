// Command prepare-ocr builds the platform's embedded resource archive. The upstream
// wheels are ZIP containers for the official binaries. No interpreter is used.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

type source struct{ location, digest string }

var models = source{"59/07/203065283bba0c5e9c10af3602dc25ab3e59ee54dc2d1d22c8faeabf5ed8/rapidocr-3.10.0-py3-none-any.whl", "2fc34e26cd0f48514804a94f8832283039c7334076bff60768b1fed9ad068050"}
var runtimes = map[string]source{
	"windows-amd64": {"6f/ee/a776ccc71ba54de3739c20c7c815d9695c55db1d08e2b3c621452676c23f/onnxruntime-1.32.0-cp313-cp313-win_amd64.whl", "c7f9aa98036ba2a47aa041a4a8c6d0a1f7bfe1bde44c131dcd15ce334f2f148d"},
	"windows-arm64": {"9b/08/9474c3f1a098da173cfd91047e1c6badaf0cfb4f5bd5598c54581a24c6d2/onnxruntime-1.32.0-cp313-cp313-win_arm64.whl", "29e4b0fdd3bea834ace358bd8c48641266ec327f730363ab0ab5d0ca574d38fe"},
	"linux-amd64":   {"92/74/1f7c51522822e93aa91f633ebcd75688e2deebeca5901b2e6da8a8c5ad7c/onnxruntime-1.32.0-cp313-cp313-manylinux_2_28_x86_64.whl", "02ea12a28c069ea8510093d95a7f6ff8126bfd9fc5c0d3381c03b80fb2b424ba"},
	"linux-arm64":   {"96/c7/26be6be3ebe42597a521645a7bb18701ce0716af87af0cd2c9281d2e84a5/onnxruntime-1.32.0-cp313-cp313-manylinux_2_28_aarch64.whl", "54d02baff2df38777b4c3cc7af326406fe8b8a48f54720f4c446d2d327920a79"},
	"darwin-arm64":  {"f1/0c/97eb4ac42266545d7630e8231f8cc969f5c3f144d2ee6cb568ef45f81360/onnxruntime-1.32.0-cp313-cp313-macosx_14_0_arm64.whl", "27bf5dad46355a8a435c9c4e1556464d99ca834ea44e0f452909712068b8821b"},
}

func (s source) pieces(z *zip.Writer, files map[string]string) error {
	client := http.Client{Timeout: 3 * time.Minute}
	resp, err := client.Get("https://files.pythonhosted.org/packages/" + s.location)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s: HTTP %d", path.Base(s.location), resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 128<<20))
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != s.digest {
		return fmt.Errorf("SHA-256 mismatch for %s", path.Base(s.location))
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	for _, f := range reader.File {
		name, ok := files[f.Name]
		if !ok {
			continue
		}
		header := f.FileHeader
		header.Name = name
		header.Extra = nil
		header.Comment = ""
		w, err := z.CreateRaw(&header)
		if err != nil {
			return err
		}
		r, err := f.OpenRaw()
		if err != nil {
			return err
		}
		if _, err = io.Copy(w, r); err != nil {
			return err
		}
		delete(files, f.Name)
	}
	if len(files) > 0 {
		return fmt.Errorf("upstream archive missing %v", files)
	}
	return nil
}

func addWindowsCRT(z *zip.Writer, arch, dir string) error {
	if dir == "" {
		finder := filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft Visual Studio", "Installer", "vswhere.exe")
		b, err := exec.Command(finder, "-latest", "-products", "*", "-requires", "Microsoft.VisualStudio.Component.VC.Tools.x86.x64", "-property", "installationPath").Output()
		if err != nil {
			return fmt.Errorf("locate Visual C++ redistributable, or set -crt to the Microsoft.VC*.CRT folder: %w", err)
		}
		cpu := map[string]string{"amd64": "x64", "arm64": "arm64"}[arch]
		dirs, _ := filepath.Glob(filepath.Join(strings.TrimSpace(string(b)), "VC", "Redist", "MSVC", "14.*", cpu, "Microsoft.VC*.CRT"))
		if len(dirs) == 0 {
			return fmt.Errorf("missing Visual C++ redistributable for %s, specify -crt", arch)
		}
		slices.Sort(dirs)
		dir = dirs[len(dirs)-1]
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.dll"))
	if err != nil {
		return err
	}
	needed := map[string]bool{"msvcp140.dll": true, "msvcp140_1.dll": true, "vcruntime140.dll": true, "vcruntime140_1.dll": true}
	for _, p := range files {
		name := strings.ToLower(filepath.Base(p))
		if !needed[name] {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		if _, err = w.Write(b); err != nil {
			return err
		}
		delete(needed, name)
	}
	if len(needed) > 0 {
		return fmt.Errorf("missing Visual C++ redistributable files: %v", needed)
	}
	return nil
}

func prepare(platform, arch, crt string) error {
	key := platform + "-" + arch
	s, ok := runtimes[key]
	if !ok {
		return fmt.Errorf("unsupported embedded OCR target %s", key)
	}
	dir := "internal/ocr/assets"
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, "resource-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	z := zip.NewWriter(file)
	err = models.pieces(z, map[string]string{"rapidocr/models/PP-OCRv6_det_small.onnx": "det.onnx", "rapidocr/models/PP-OCRv6_rec_small.onnx": "rec.onnx", "rapidocr-3.10.0.dist-info/licenses/LICENSE": "PaddleOCR-LICENSE", "rapidocr-3.10.0.dist-info/licenses/MODEL_LICENSES.md": "MODEL_LICENSES.md"})
	if err != nil {
		return err
	}
	names := map[string]string{"onnxruntime/LICENSE": "ONNX-LICENSE", "onnxruntime/ThirdPartyNotices.txt": "ThirdPartyNotices.txt"}
	switch platform {
	case "windows":
		names["onnxruntime/capi/onnxruntime.dll"] = "onnxruntime.dll"
		names["onnxruntime/capi/onnxruntime_providers_shared.dll"] = "onnxruntime_providers_shared.dll"
	case "linux":
		names["onnxruntime/capi/libonnxruntime.so.1.32.0"] = "libonnxruntime.so.1.32.0"
		names["onnxruntime/capi/libonnxruntime_providers_shared.so"] = "libonnxruntime_providers_shared.so"
	case "darwin":
		names["onnxruntime/capi/libonnxruntime.1.32.0.dylib"] = "libonnxruntime.1.32.0.dylib"
	}
	if err = s.pieces(z, names); err != nil {
		return err
	}
	if platform == "windows" {
		if err = addWindowsCRT(z, arch, crt); err != nil {
			return err
		}
	}
	if err = z.Close(); err != nil {
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, key+".zip"))
}
func main() {
	target := flag.String("os", runtime.GOOS, "target operating system")
	arch := flag.String("arch", runtime.GOARCH, "target architecture")
	crt := flag.String("crt", "", "Visual Studio redistributable CRT directory for Windows")
	flag.Parse()
	if err := prepare(*target, *arch, *crt); err != nil {
		log.Fatal(err)
	}
}
