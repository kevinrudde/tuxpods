package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/kevin/tuxpods/internal/daemon"
)

func printState(out io.Writer, s *daemon.State) error {
	if !s.Connected {
		_, err := fmt.Fprintln(out, "not connected")

		return err
	}

	var b strings.Builder

	fmt.Fprintf(&b, "%s (%s)\n", s.Name, s.Address)

	var cells []string

	for _, part := range []string{"left", "right", "case", "headset"} {
		lvl, ok := s.Battery[part]
		if !ok {
			continue
		}

		charging := ""
		if s.Charging[part] {
			charging = "+"
		}

		cells = append(cells, fmt.Sprintf("%s %d%%%s", part, lvl, charging))
	}

	if len(cells) > 0 {
		fmt.Fprintf(&b, "battery: %s\n", strings.Join(cells, ", "))
	}

	if s.Ears != nil {
		fmt.Fprintf(&b, "ears: %s / %s\n", s.Ears["primary"], s.Ears["secondary"])
	}

	if s.Noise != "" {
		fmt.Fprintf(&b, "noise control: %s\n", s.Noise)
	}

	names := make([]string, 0, len(s.Settings))
	for name := range s.Settings {
		names = append(names, name)
	}

	slices.Sort(names)

	for _, name := range names {
		fmt.Fprintf(&b, "%s: %v\n", name, s.Settings[name])
	}

	_, err := io.WriteString(out, b.String())

	return err
}
