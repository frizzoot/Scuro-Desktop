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

func TestAbout(t *testing.T) {
	if !regexp.MustCompile(`^v\d+\.\d+\.\d+(-(alpha|beta|rc)\.\d+)?\n$`).MatchString(version) {
		t.Errorf("VERSION is %q", version)
	}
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
