package lab

import (
	"bytes"
	"errors"
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

func (s *Store) sealLogin(raw []byte) ([]byte, error)      { return dpapiLogin(raw, true) }
func (s *Store) unsealLogin(sealed []byte) ([]byte, error) { return dpapiLogin(sealed, false) }

func dpapiLogin(data []byte, protect bool) ([]byte, error) {
	if len(data) == 0 || uint64(len(data)) > math.MaxUint32 {
		return nil, errors.New("无效的登录记录长度")
	}
	input := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var output windows.DataBlob
	var err error
	if protect {
		// Current-user scope, without prompting on the service desktop.
		err = windows.CryptProtectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output)
	} else {
		err = windows.CryptUnprotectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(output.Data)))
	result := unsafe.Slice(output.Data, output.Size)
	defer clear(result)
	return bytes.Clone(result), nil
}
