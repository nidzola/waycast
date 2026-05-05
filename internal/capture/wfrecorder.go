package capture

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// WfRecorder spawns `wf-recorder` for the named output, encoding via libx264
// (CPU, ultrafast/zerolatency, constrained-baseline) and producing a raw H.264
// Annex B byte stream on stdout. The caller pipes stdout into gst
// (fdsrc fd=0 ! h264parse ! ...).
func WfRecorder(ctx context.Context, monitor string, fps, bitrateKbps int) (*exec.Cmd, io.ReadCloser, error) {
	if _, err := exec.LookPath("wf-recorder"); err != nil {
		return nil, nil, fmt.Errorf("wf-recorder not found on PATH (install: pacman -S wf-recorder / apt install wf-recorder)")
	}
	args := []string{
		"-o", monitor,
		"-r", fmt.Sprintf("%d", fps),
		"-c", "libx264",
		"-p", "preset=ultrafast",
		"-p", "tune=zerolatency",
		"-p", "profile=baseline",
		// tune=zerolatency turns on intra-refresh, which produces gradual
		// macroblock refresh instead of IDR keyframes; browser decoders
		// won't paint anything until they see a real IDR. Force normal
		// IDR-at-GOP behaviour and disable scenecut detection so the
		// keyframe cadence is predictable.
		"-p", "x264-params=intra-refresh=0:scenecut=0",
		"-p", fmt.Sprintf("b=%dk", bitrateKbps),
		"-p", fmt.Sprintf("g=%d", fps), // IDR every ~1s
		"-m", "h264",
		"-f", "pipe:1",
	}
	cmd := exec.CommandContext(ctx, "wf-recorder", args...)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, nil, fmt.Errorf("wf-recorder start: %w", err)
	}

	return cmd, stdout, nil
}
