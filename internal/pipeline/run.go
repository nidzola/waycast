package pipeline

import (
	"context"
	"io"
	"os"
	"os/exec"
)

// RunWithStdin launches gst-launch-1.0 with the given args, feeding stdin
// from the provided reader (e.g. wf-recorder's stdout). gst-launch sees the
// stream as fd=0.
func RunWithStdin(ctx context.Context, args []string, stdin io.Reader) (*exec.Cmd, error) {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Stdin = stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}
