package doctor

import (
	"fmt"
	"io"
	"os"
	"os/exec"
)

type Status int

const (
	OK Status = iota
	Warn
	Fail
)

type Check struct {
	Name   string
	Status Status
	Detail string
}

func Run() []Check {
	checks := []Check{
		envCheck("WAYLAND_DISPLAY"),
		binCheck("gst-launch-1.0", true),
		binCheck("wf-recorder", true),
	}
	for _, e := range []string{"fdsrc", "h264parse", "rtph264pay", "udpsink", "x264enc"} {
		checks = append(checks, gstElement(e, true))
	}
	checks = append(checks, monitorTool())
	return checks
}

func Print(checks []Check) (allRequiredPassed bool) {
	allRequiredPassed = true
	for _, c := range checks {
		var sym string
		switch c.Status {
		case OK:
			sym = "✔"
		case Warn:
			sym = "⚠"
		case Fail:
			sym = "✘"
			allRequiredPassed = false
		}
		line := fmt.Sprintf("%s %s", sym, c.Name)
		if c.Detail != "" {
			line += fmt.Sprintf(" - %s", c.Detail)
		}
		fmt.Println(line)
	}
	return
}

func envCheck(name string) Check {
	if v := os.Getenv(name); v != "" {
		return Check{Name: name + " set", Status: OK, Detail: v}
	}
	return Check{Name: name + " set", Status: Fail, Detail: "not set; are you on Wayland?"}
}

func binCheck(name string, required bool) Check {
	if _, err := exec.LookPath(name); err != nil {
		s := Warn
		if required {
			s = Fail
		}
		return Check{Name: name + " installed", Status: s, Detail: "not on PATH"}
	}
	return Check{Name: name + " installed", Status: OK}
}

func gstElement(name string, required bool) Check {
	cmd := exec.Command("gst-inspect-1.0", name)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		s := Warn
		if required {
			s = Fail
		}
		return Check{Name: "gst element " + name, Status: s, Detail: "missing - install the relevant gst-plugins-* package"}
	}
	return Check{Name: "gst element " + name, Status: OK}
}

func monitorTool() Check {
	for _, t := range []string{"swaymsg", "hyprctl", "wlr-randr"} {
		if _, err := exec.LookPath(t); err == nil {
			return Check{Name: "monitor enumerator", Status: OK, Detail: t}
		}
	}
	return Check{Name: "monitor enumerator", Status: Fail, Detail: "install wlr-randr, or run inside sway/hyprland"}
}
