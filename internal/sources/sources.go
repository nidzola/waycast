package sources

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

type Source struct {
	ID     int
	Name   string
	Width  int
	Height int
}

// List enumerates the compositor's monitors. Picks the first available
// backend: sway (swaymsg), Hyprland (hyprctl), then any wlroots compositor
// with wlr-randr installed.
func List() ([]Source, error) {
	switch {
	case os.Getenv("SWAYSOCK") != "" ||
		strings.Contains(strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP")), "sway"):
		return listSway()
	case os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "":
		return listHyprland()
	}
	if _, err := exec.LookPath("wlr-randr"); err == nil {
		return listWlrRandr()
	}
	return nil, fmt.Errorf("no monitor enumerator found: install wlr-randr, or run inside sway/hyprland")
}

func listSway() ([]Source, error) {
	type entry struct {
		Name        string `json:"name"`
		CurrentMode struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"current_mode"`
	}
	raws, err := runJSON[entry]("swaymsg", "-t", "get_outputs", "--raw")
	if err != nil {
		return nil, err
	}
	srcs := make([]Source, len(raws))
	for i, o := range raws {
		srcs[i] = Source{ID: i, Name: o.Name, Width: o.CurrentMode.Width, Height: o.CurrentMode.Height}
	}
	return srcs, nil
}

func listHyprland() ([]Source, error) {
	type entry struct {
		Name   string `json:"name"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	raws, err := runJSON[entry]("hyprctl", "monitors", "-j")
	if err != nil {
		return nil, err
	}
	srcs := make([]Source, len(raws))
	for i, o := range raws {
		srcs[i] = Source{ID: i, Name: o.Name, Width: o.Width, Height: o.Height}
	}
	return srcs, nil
}

// listWlrRandr uses `wlr-randr --json` (wlr-randr 0.4.0+).
func listWlrRandr() ([]Source, error) {
	type mode struct {
		Width   int  `json:"width"`
		Height  int  `json:"height"`
		Current bool `json:"current"`
	}
	type entry struct {
		Name  string `json:"name"`
		Modes []mode `json:"modes"`
	}
	raws, err := runJSON[entry]("wlr-randr", "--json")
	if err != nil {
		return nil, err
	}
	srcs := make([]Source, len(raws))
	for i, o := range raws {
		s := Source{ID: i, Name: o.Name}
		for _, m := range o.Modes {
			if m.Current {
				s.Width, s.Height = m.Width, m.Height
				break
			}
		}
		srcs[i] = s
	}
	return srcs, nil
}

func runJSON[T any](name string, args ...string) ([]T, error) {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	var v []T
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, fmt.Errorf("parse %s output: %w", name, err)
	}
	return v, nil
}

// Pick resolves a monitor by id-or-name. With no key and exactly one monitor,
// returns it. With no key and multiple monitors, prompts on `out` and reads a
// numeric choice from `in`.
func Pick(srcs []Source, key string, in io.Reader, out io.Writer) (Source, error) {
	if len(srcs) == 0 {
		return Source{}, fmt.Errorf("no monitors found")
	}
	if key != "" {
		for _, s := range srcs {
			if s.Name == key || fmt.Sprintf("%d", s.ID) == key {
				return s, nil
			}
		}
		return Source{}, fmt.Errorf("monitor %q not found - run `waycast list`", key)
	}
	if len(srcs) == 1 {
		return srcs[0], nil
	}
	fmt.Fprintln(out, "Multiple monitors found. Select one:")
	for _, s := range srcs {
		fmt.Fprintf(out, "  [%d] %s (%dx%d)\n", s.ID, s.Name, s.Width, s.Height)
	}
	fmt.Fprint(out, "> ")
	var id int
	if _, err := fmt.Fscanln(in, &id); err != nil {
		return Source{}, fmt.Errorf("read selection: %w", err)
	}
	if id < 0 || id >= len(srcs) {
		return Source{}, fmt.Errorf("selection %d out of range [0, %d]", id, len(srcs)-1)
	}
	return srcs[id], nil
}
