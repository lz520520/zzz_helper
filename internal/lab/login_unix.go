//go:build !windows

package lab

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func (s *Store) sealLogin(raw []byte) ([]byte, error) {
	gcm, err := s.loginCipher(true)
	if err != nil {
		return nil, err
	}
	return gcm.Seal(nil, nil, raw, nil), nil
}

func (s *Store) unsealLogin(sealed []byte) ([]byte, error) {
	gcm, err := s.loginCipher(false)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nil, sealed, nil)
}

func (s *Store) loginCipher(create bool) (cipher.AEAD, error) {
	if s.userConfigDir == "" {
		return nil, fmt.Errorf("无法定位当前系统用户的配置目录")
	}
	key, err := readLoginKey(filepath.Join(s.userConfigDir, "zzz-drive-lab"), create)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func readLoginKey(dir string, create bool) ([]byte, error) {
	name := filepath.Join(dir, "miyoushe.key")
	if create {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("登录密钥目录需要当前用户专用权限 0700")
	}
	f, err := os.Open(name)
	if errors.Is(err, os.ErrNotExist) && create {
		// Publish a complete key atomically. Two inventories may sign in concurrently.
		key := make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, err
		}
		defer clear(key)
		temp, err := os.CreateTemp(dir, ".miyoushe-")
		if err != nil {
			return nil, err
		}
		defer os.Remove(temp.Name())
		_, err = temp.Write(key)
		if err == nil {
			err = temp.Sync()
		}
		closeErr := temp.Close()
		if err = errors.Join(err, closeErr); err != nil {
			return nil, err
		}
		if err = os.Link(temp.Name(), name); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		f, err = os.Open(name)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() != 32 {
		return nil, fmt.Errorf("登录密钥无效或并非当前用户专用")
	}
	key := make([]byte, 32)
	_, err = io.ReadFull(f, key)
	return key, err
}
