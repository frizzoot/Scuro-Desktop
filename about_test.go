package main

import (
	"bytes"
	"os"
	"regexp"
	"runtime/debug"
	"strings"
	"testing"
	"unicode/utf16"
)

// A preview has a number, an urgent fix of it a second one. Between releases,
// main has the next version with -dev.
var versions = regexp.MustCompile(`^v\d+\.\d+\.\d+(-(alpha|beta|rc)\.\d+(\.\d+)?)?(-dev)?\n$`)

func TestVersion(t *testing.T) {
	if !versions.MatchString(version) {
		t.Errorf("VERSION is %q", version)
	}
	for v, want := range map[string]bool{
		"v0.1.0": true, "v0.1.0-alpha.1": true, "v0.1.0-alpha.1.1": true, "v0.1.0-alpha.2-dev": true,
		"0.1.0": false, "v0.1.0-dev.2": false, "v0.1.0-alpha": false, "v0.1.0-alpha.2-dev.1": false,
	} {
		if versions.MatchString(v+"\n") != want {
			t.Errorf("%s: want valid %v", v, want)
		}
	}
	changelog, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	heading := strings.TrimSpace(version)
	if next, ok := strings.CutSuffix(heading, "-dev"); ok {
		heading = next + " (in development)"
	}
	if !strings.HasPrefix(string(changelog), "# Changelog\n\n## "+heading+"\n") {
		t.Errorf("the first heading in CHANGELOG.md is not %q", heading)
	}
}

func TestAbout(t *testing.T) {
	revision := debug.BuildSetting{Key: "vcs.revision", Value: "0123456789abcdef0123456789abcdef01234567"}
	for _, c := range []struct {
		name string
		info *debug.BuildInfo
		want string
	}{
		{"no build information", nil, ""},
		{"outside Git", &debug.BuildInfo{}, ""},
		{"clean", &debug.BuildInfo{Settings: []debug.BuildSetting{revision, {Key: "vcs.modified", Value: "false"}}}, "0123456789ab"},
		{"modified", &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.modified", Value: "true"}, revision}}, "0123456789ab with changes"},
	} {
		if got := about(c.info); got.Revision != c.want || got.Version != strings.TrimSpace(version) {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

// Windows shows the version in the properties of the file. It is in the
// committed .syso file, which `make resources` writes.
func TestWindowsResources(t *testing.T) {
	file, err := os.ReadFile("rsrc_windows_amd64.syso")
	if err != nil {
		t.Fatal(err)
	}
	var wide []byte
	for _, u := range utf16.Encode([]rune("ProductVersion\x00" + strings.TrimSpace(version) + "\x00")) {
		wide = append(wide, byte(u), byte(u>>8))
	}
	if !bytes.Contains(file, wide) {
		t.Error("the version differs from VERSION. Run make resources")
	}
	if !bytes.Contains(file, []byte("permonitorv2")) {
		t.Error("the application manifest is missing")
	}
}

func TestEndingText(t *testing.T) {
	if got := endingText(1, "Ubuntu"); !strings.Contains(got, "A machine is running in Ubuntu. WSL stops it soon") {
		t.Error(got)
	}
	if got := endingText(2, "Ubuntu"); !strings.Contains(got, "2 machines are running in Ubuntu. WSL stops them soon") {
		t.Error(got)
	}
}
