// Package ocr runs the unmodified PP-OCRv6 small models locally with the ONNX
// Runtime C API. Sessions are shared for the lifetime of the process.
package ocr

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/amikos-tech/pure-onnx/ort"
	"github.com/ebitengine/purego"
	"google.golang.org/protobuf/encoding/protowire"
)

type nativeAPI struct {
	createEnv                                                                  func(int32, string, *uintptr) uintptr
	createOpts                                                                 func(*uintptr) uintptr
	threads, interThreads, optimization                                        func(uintptr, int32) uintptr
	createMem                                                                  func(int32, int32, *uintptr) uintptr
	createSession                                                              func(uintptr, []byte, uintptr, uintptr, *uintptr) uintptr
	createTensor                                                               func(uintptr, []float32, uintptr, []int64, uintptr, int32, *uintptr) uintptr
	run                                                                        func(uintptr, uintptr, *unsafe.Pointer, *uintptr, uintptr, *unsafe.Pointer, uintptr, *uintptr) uintptr
	shape, elementCount                                                        func(uintptr, *uintptr) uintptr
	data                                                                       func(uintptr, *unsafe.Pointer) uintptr
	message                                                                    func(uintptr) string
	freeStatus, freeOpts, freeShape, freeTensor, freeSession, freeEnv, freeMem func(uintptr)
}
type Engine struct {
	api                nativeAPI
	env, mem, det, rec uintptr
	alphabet           []string
}

var engineOnce = sync.OnceValues(newEngine)

func Open() (*Engine, error) { return engineOnce() }
func (e *Engine) check(code uintptr) error {
	if code == 0 {
		return nil
	}
	msg := e.api.message(code)
	e.api.freeStatus(code)
	return errors.New(msg)
}
func newEngine() (*Engine, error) {
	dir, err := unpack()
	if err != nil {
		return nil, err
	}
	address, err := openRuntime(dir)
	if err != nil {
		return nil, fmt.Errorf("加载 OCR 运行库: %w", err)
	}
	var base func() *struct{ GetAPI, GetVersion uintptr }
	purego.RegisterFunc(&base, address)
	var getAPI func(uint32) *ort.OrtApi
	purego.RegisterFunc(&getAPI, base().GetAPI)
	api := getAPI(17)
	if api == nil {
		return nil, errors.New("ONNX Runtime C API 17 unavailable")
	}
	e := new(Engine)
	a := &e.api
	for _, binding := range []struct {
		fn   any
		addr uintptr
	}{
		{&a.createEnv, api.CreateEnv}, {&a.createOpts, api.CreateSessionOptions}, {&a.threads, api.SetIntraOpNumThreads}, {&a.interThreads, api.SetInterOpNumThreads}, {&a.optimization, api.SetSessionGraphOptimizationLevel},
		{&a.createMem, api.CreateCpuMemoryInfo}, {&a.createSession, api.CreateSessionFromArray}, {&a.createTensor, api.CreateTensorWithDataAsOrtValue}, {&a.run, api.Run},
		{&a.shape, api.GetTensorTypeAndShape}, {&a.elementCount, api.GetTensorShapeElementCount}, {&a.data, api.GetTensorMutableData}, {&a.message, api.GetErrorMessage},
		{&a.freeStatus, api.ReleaseStatus}, {&a.freeOpts, api.ReleaseSessionOptions}, {&a.freeShape, api.ReleaseTensorTypeAndShapeInfo}, {&a.freeTensor, api.ReleaseValue}, {&a.freeSession, api.ReleaseSession}, {&a.freeEnv, api.ReleaseEnv}, {&a.freeMem, api.ReleaseMemoryInfo},
	} {
		purego.RegisterFunc(binding.fn, binding.addr)
	}
	if err = e.check(a.createEnv(3, "DriveLab", &e.env)); err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			if e.det != 0 {
				a.freeSession(e.det)
			}
			if e.rec != 0 {
				a.freeSession(e.rec)
			}
			if e.mem != 0 {
				a.freeMem(e.mem)
			}
			a.freeEnv(e.env)
		}
	}()
	var opts uintptr
	if err = e.check(a.createOpts(&opts)); err != nil {
		return nil, err
	}
	defer a.freeOpts(opts)
	for _, set := range []struct {
		f func(uintptr, int32) uintptr
		n int32
	}{{a.threads, 2}, {a.interThreads, 1}, {a.optimization, 99}} {
		if err = e.check(set.f(opts, set.n)); err != nil {
			return nil, err
		}
	}
	if err = e.check(a.createMem(1, 0, &e.mem)); err != nil {
		return nil, err
	}
	for _, m := range []struct {
		name   string
		handle *uintptr
	}{{"det.onnx", &e.det}, {"rec.onnx", &e.rec}} {
		raw, err := os.ReadFile(filepath.Join(dir, m.name))
		if err != nil {
			return nil, err
		}
		if m.handle == &e.rec {
			e.alphabet, err = alphabet(raw)
			if err != nil {
				return nil, err
			}
		}
		if err = e.check(a.createSession(e.env, raw, uintptr(len(raw)), opts, m.handle)); err != nil {
			return nil, err
		}
	}
	success = true
	return e, nil
}

// The ONNX ModelProto carries the exact training alphabet in metadata_props.
func alphabet(b []byte) ([]string, error) {
	for len(b) > 0 {
		num, t, n := protowire.ConsumeTag(b)
		if n < 0 {
			break
		}
		b = b[n:]
		size := protowire.ConsumeFieldValue(num, t, b)
		if size < 0 {
			break
		}
		if num == 14 && t == protowire.BytesType {
			entry, _ := protowire.ConsumeBytes(b)
			key, value := "", ""
			for len(entry) > 0 {
				k, t, n := protowire.ConsumeTag(entry)
				if n < 0 || t != protowire.BytesType {
					break
				}
				s, m := protowire.ConsumeString(entry[n:])
				if m < 0 {
					break
				}
				if k == 1 {
					key = s
				} else if k == 2 {
					value = s
				}
				entry = entry[n+m:]
			}
			if key == "character" && value != "" {
				chars := strings.Split(value, "\n")
				return append(append([]string{""}, chars...), " "), nil
			}
		}
		b = b[size:]
	}
	return nil, errors.New("OCR model has no character dictionary")
}

var inputName = [...]byte{'x', 0}
var outputName = []byte("fetch_name_0\x00")

func (e *Engine) infer(session uintptr, data []float32, height, width int, consume func([]float32) error) error {
	a := &e.api
	var tensor, out uintptr
	shape := []int64{1, 3, int64(height), int64(width)}
	if err := e.check(a.createTensor(e.mem, data, uintptr(len(data))*4, shape, 4, 1, &tensor)); err != nil {
		return err
	}
	defer a.freeTensor(tensor)
	inName, outName := unsafe.Pointer(&inputName[0]), unsafe.Pointer(&outputName[0])
	err := e.check(a.run(session, 0, &inName, &tensor, 1, &outName, 1, &out))
	runtime.KeepAlive(data)
	if err != nil {
		return err
	}
	defer a.freeTensor(out)
	var info, count uintptr
	var ptr unsafe.Pointer
	if err = e.check(a.shape(out, &info)); err != nil {
		return err
	}
	defer a.freeShape(info)
	if err = e.check(a.elementCount(info, &count)); err != nil {
		return err
	}
	if count == 0 || count > 1<<29 {
		return fmt.Errorf("unexpected OCR tensor size %d", count)
	}
	if err = e.check(a.data(out, &ptr)); err != nil {
		return err
	}
	return consume(unsafe.Slice((*float32)(ptr), int(count)))
}
