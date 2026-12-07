package lab

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"time"
)

type visionCall func(context.Context, string, any, any) error

// Each scan owns one sequential worker. Ending the scan releases its OCR model.
type visionBatch struct {
	service *Service
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	encode  *json.Encoder
	decode  *json.Decoder
}

func (b *visionBatch) close() {
	if b.cmd != nil {
		b.stdin.Close()
		b.cmd.Wait()
	}
}

func (b *visionBatch) call(ctx context.Context, op string, in, out any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.cmd == nil {
		cmd := exec.CommandContext(ctx, b.service.python, "-X", "utf8", "-u", "-c", pythonBootstrap, "batch")
		inPipe, err := cmd.StdinPipe()
		if err != nil {
			return err
		}
		outPipe, err := cmd.StdoutPipe()
		if err != nil {
			inPipe.Close()
			return err
		}
		if err = cmd.Start(); err != nil {
			inPipe.Close()
			outPipe.Close()
			return fmt.Errorf("启动采集进程失败：%w", err)
		}
		b.cmd, b.stdin = cmd, inPipe
		b.encode, b.decode = json.NewEncoder(inPipe), json.NewDecoder(outPipe)
		if err := b.encode.Encode(visionWorker); err != nil {
			return fmt.Errorf("加载采集组件失败：%w", err)
		}
	}
	if op == "ocr" {
		select {
		case b.service.ocrSlot <- struct{}{}:
			defer func() { <-b.service.ocrSlot }()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	timeout := time.Minute
	if op == "inventory_filter" || op == "inventory_slot" {
		timeout = 3 * time.Minute
	}
	step, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	stop := context.AfterFunc(step, func() { b.cmd.Process.Kill() })
	defer stop()
	var raw json.RawMessage
	err := b.encode.Encode(map[string]any{"op": op, "args": in})
	if err == nil {
		err = b.decode.Decode(&raw)
	}
	if step.Err() != nil {
		return step.Err()
	}
	if err != nil {
		return fmt.Errorf("采集进程通信失败（%s）：%w", op, err)
	}
	return decodeHelperReply(op, raw, out)
}
