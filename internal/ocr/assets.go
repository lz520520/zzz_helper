package ocr

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

//go:embed assets/*.zip
var bundles embed.FS

func unpack() (string, error) {
	platform := runtime.GOOS + "-" + runtime.GOARCH
	b, err := bundles.ReadFile("assets/" + platform + ".zip")
	if err != nil {
		return "", fmt.Errorf("构建缺少 %s 的 OCR 资源: %w", platform, err)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	id := sha256.Sum256(b)
	dir := filepath.Join(cache, "zzz_helper", "ocr", fmt.Sprintf("%x", id[:16]))
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", err
	}
	for _, item := range z.File {
		if item.Name != filepath.Base(item.Name) {
			return "", fmt.Errorf("invalid resource %q", item.Name)
		}
		src, err := item.Open()
		if err != nil {
			return "", err
		}
		raw, err := io.ReadAll(src)
		src.Close()
		if err != nil {
			return "", err
		}
		dest := filepath.Join(dir, item.Name)
		if err = installFile(dest, raw); err != nil {
			return "", err
		}
	}
	return dir, nil
}

func installFile(dest string, data []byte) error {
	matches := func() bool {
		f, err := os.Open(dest)
		if err != nil {
			return false
		}
		defer f.Close()
		h := sha256.New()
		n, err := io.Copy(h, f)
		want := sha256.Sum256(data)
		return err == nil && n == int64(len(data)) && bytes.Equal(h.Sum(nil), want[:])
	}
	if matches() {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(dest), "unpack-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), dest); err != nil && !matches() {
		return err
	}
	return nil
}
