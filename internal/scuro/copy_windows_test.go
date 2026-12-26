package scuro

import (
	"io/fs"
	"testing"
)

func TestCloudTag(t *testing.T) {
	for tag, want := range map[uint32]bool{
		0x9000001A: true, 0x9000601A: true, 0x9000F01A: true, // OneDrive
		0xA000000C: false, // a link
		0xA0000003: false, // a junction
		0xA000001D: false, // a link of WSL
		0x80000024: false, // a pipe of WSL
		0x8000001B: false, // an app from the store
	} {
		if cloudTag(tag) != want {
			t.Errorf("%x: %v", tag, !want)
		}
	}
	if plain(t.TempDir(), fs.ModeIrregular) {
		t.Error("a file without a tag of the cloud is accepted")
	}
}
