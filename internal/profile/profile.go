package profile

import (
	"fmt"
	"runtime"
)

// Profile is a quality tier. Only FPS and Bitrate are actually enforced -
// wf-recorder always captures the monitor's native resolution; we don't
// scale.
type Profile struct {
	Name        string
	FPS         int
	BitrateKbps int
}

var (
	Low      = Profile{Name: "low", FPS: 30, BitrateKbps: 1500}
	Balanced = Profile{Name: "balanced", FPS: 30, BitrateKbps: 4000}
	High     = Profile{Name: "high", FPS: 60, BitrateKbps: 8000}
)

func Auto() Profile {
	switch n := runtime.NumCPU(); {
	case n < 4:
		return Low
	case n < 8:
		return Balanced
	default:
		return High
	}
}

func ByName(s string) (Profile, error) {
	switch s {
	case "low":
		return Low, nil
	case "balanced":
		return Balanced, nil
	case "high":
		return High, nil
	case "", "auto":
		return Auto(), nil
	}
	return Profile{}, fmt.Errorf("unknown profile %q (want low|balanced|high|auto)", s)
}
