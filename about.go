package main

import (
	_ "embed"
	"runtime/debug"
	"strings"
)

//go:embed VERSION
var version string

// About is the build of Desktop. A report of a problem needs both values.
type About struct {
	Version  string `json:"version"`
	Revision string `json:"revision"`
}

func (d *Desktop) About() About {
	info, _ := debug.ReadBuildInfo()
	return about(info)
}

// about reads the revision that Go adds to a build in a Git checkout.
func about(info *debug.BuildInfo) About {
	a := About{Version: strings.TrimSpace(version)}
	if info == nil {
		return a
	}
	changed := ""
	for _, s := range info.Settings {
		switch {
		case s.Key == "vcs.revision":
			a.Revision = s.Value[:min(12, len(s.Value))]
		case s.Key == "vcs.modified" && s.Value == "true":
			changed = " with changes"
		}
	}
	if a.Revision != "" {
		a.Revision += changed
	}
	return a
}
