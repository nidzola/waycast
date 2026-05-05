package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"waycast/internal/capture"
	"waycast/internal/doctor"
	"waycast/internal/netutil"
	"waycast/internal/pipeline"
	"waycast/internal/profile"
	"waycast/internal/server"
	"waycast/internal/sources"
)

// h264Fmtp is the SDP fmtp line we advertise to the browser. profile-level-id
// 42e033 = constrained-baseline level 5.1, which covers up to ~4K@30 or
// 1440p@60, so it accommodates whatever native resolution the captured monitor
// happens to be (we don't scale on the workstation side).
const h264Fmtp = "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e033"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "connect":
		runConnect(os.Args[2:])
	case "list":
		runList()
	case "doctor":
		if !doctor.Print(doctor.Run()) {
			os.Exit(1)
		}
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintln(os.Stderr, "unknown command:", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Println(`waycast - stream a Wayland desktop to a browser/TV over LAN

Commands:
  waycast connect [--monitor <id|name>] [--profile low|balanced|high] [--port N]
  waycast list
  waycast doctor`)
}

// die prints err to stderr and exits 1 if err is non-nil.
func die(err error) {
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func runList() {
	srcs, err := sources.List()
	die(err)
	if len(srcs) == 0 {
		fmt.Println("(no monitors found)")
		return
	}
	for _, s := range srcs {
		fmt.Printf("[%d] %s (%dx%d)\n", s.ID, s.Name, s.Width, s.Height)
	}
}

func runConnect(argv []string) {
	fs := flag.NewFlagSet("connect", flag.ExitOnError)
	monitor := fs.String("monitor", "", "monitor id or name (default: prompt if >1 monitor)")
	profileName := fs.String("profile", "auto", "low|balanced|high|auto")
	port := fs.Int("port", 8080, "HTTP port for the browser")
	verbose := fs.Bool("verbose", false, "show gst-launch -v output, ICE candidates, packet counters, and other diagnostics")
	die(fs.Parse(argv))

	prof, err := profile.ByName(*profileName)
	die(err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv, err := server.New(h264Fmtp, *verbose)
	die(err)
	die(srv.Start(*port))

	captureCmd, gstCmd, err := startStream(ctx, *monitor, prof, *verbose)
	die(err)

	fmt.Printf("Open http://%s:%d/tv on your TV or browser\n", netutil.PrimaryLAN(), *port)
	waitForExit(captureCmd, gstCmd, cancel)
}

// startStream picks a monitor, spawns wf-recorder for it, and pipes its H.264
// output into a gst-launch process. Caller must Wait/Kill both processes.
func startStream(ctx context.Context, monitor string, prof profile.Profile, verbose bool) (*exec.Cmd, *exec.Cmd, error) {
	srcs, err := sources.List()
	if err != nil {
		return nil, nil, fmt.Errorf("monitor enumeration failed: %w", err)
	}
	src, err := sources.Pick(srcs, monitor, os.Stdin, os.Stdout)
	if err != nil {
		return nil, nil, err
	}
	fmt.Printf("Capturing %s (%dx%d), profile=%s (%dfps, %dkbps)\n",
		src.Name, src.Width, src.Height, prof.Name, prof.FPS, prof.BitrateKbps)

	captureCmd, stdout, err := capture.WfRecorder(ctx, src.Name, prof.FPS, prof.BitrateKbps)
	if err != nil {
		return nil, nil, err
	}
	args := pipeline.Build(pipeline.Options{
		Port:    server.RTPPort,
		Verbose: verbose,
	})
	gstCmd, err := pipeline.RunWithStdin(ctx, args, stdout)
	return captureCmd, gstCmd, err
}

// waitForExit blocks until gst exits or SIGINT/SIGTERM arrives. Either way
// both child processes are killed before return.
func waitForExit(captureCmd, gstCmd *exec.Cmd, cancel context.CancelFunc) {
	done := make(chan error, 1)
	go func() { done <- gstCmd.Wait() }()

	kill := func() {
		if captureCmd != nil && captureCmd.Process != nil {
			captureCmd.Process.Kill()
		}
		if gstCmd != nil && gstCmd.Process != nil {
			gstCmd.Process.Kill()
		}
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	select {
	case <-sig:
		fmt.Println("\nStopping...")
		kill()
		cancel()
		<-done
	case err := <-done:
		kill()
		if err != nil {
			die(fmt.Errorf("pipeline stopped: %w", err))
		}
		fmt.Println("Pipeline finished")
	}
}
