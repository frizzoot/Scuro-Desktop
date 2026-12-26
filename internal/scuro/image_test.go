package scuro

import (
	"slices"
	"strings"
	"testing"
)

func build(digit string) string { return "sha256:" + strings.Repeat(digit, 64) }

func imageRow(name, manifest string) object {
	return object{"name": name, "manifest": manifest, "tier": "native", "release": 3, "stored_bytes": 300 << 20, "owner": "dev"}
}

func imageRef(t *testing.T, s *Session) string {
	t.Helper()
	inv := s.Overview().Inventory
	if inv == nil || len(inv.Images) == 0 || inv.Images[0].Ref == "" {
		t.Fatalf("%+v", inv)
	}
	return inv.Images[0].Ref
}

func TestDeleteImage(t *testing.T) {
	s, h := local(t, stopped("dev"))
	h.images = []object{imageRow("lab_1.0", build("1")), imageRow("debian", build("2")), with(imageRow("own-disk", build("3")), "boot", "disk")}
	h.vaults = []object{with(vaultRow("old", "V1"), "boot", object{"image": "lab_1.0"}), vaultRow("web", "V2")}
	h.disks = []object{with(diskRow("box", "D1"), "image", "own-disk")}
	inv := s.Overview().Inventory
	if x := inv.Images[0]; x.Bytes != 300<<20 || x.Keep != "" || strings.Contains(x.Ref, "1111") {
		t.Fatalf("%+v", x)
	}
	d := s.PreviewDelete(inv.Images[0].Ref)
	if d.Error != "" || d.Kind != "image" || d.Name != "lab_1.0" || d.Bytes != 300<<20 || d.Imported || !slices.Equal(d.Vaults, []string{"old"}) || len(d.Disks) != 0 {
		t.Fatalf("%+v", d)
	}
	if own := s.PreviewDelete(inv.Images[2].Ref); !own.Imported || !slices.Equal(own.Disks, []string{"box"}) || len(own.Vaults) != 0 {
		t.Fatalf("%+v", own)
	}

	// What needs the image is part of the review.
	d = s.PreviewDelete(inv.Images[0].Ref)
	h.set(func() { h.vaults = h.vaults[1:] })
	out := s.Delete(d.Token)
	if out.Status != changed || out.Deletion == nil || len(out.Deletion.Vaults) != 0 || len(h.images) != 3 {
		t.Fatalf("%+v", out)
	}
	out = s.Delete(out.Deletion.Token)
	if out.Status != done || out.Message != "The image lab_1.0 was deleted." || len(h.images) != 2 || s.Pending() != "" {
		t.Fatalf("%+v", out)
	}
	if last := strings.Join(h.calls[len(h.calls)-1], " "); last != "image rm -y -manifest "+build("1")+" lab_1.0" {
		t.Fatal(last)
	}
}

// An unreadable record can hide that something needs the image.
func TestImageWithUnreadableStorage(t *testing.T) {
	s, h := local(t)
	h.images = []object{imageRow("lab", build("1"))}
	h.vaults = []object{with(vaultRow("old", "V1"), "error", "Damaged")}
	h.disks = []object{with(diskRow("box", "D1"), "unreadable", true)}
	delete(h.disks[0], "image")
	if d := s.PreviewDelete(imageRef(t, s)); d.Error != "" || !slices.Equal(d.Unknown, []string{"the vault of old", "the disk of box"}) {
		t.Fatalf("%+v", d)
	}
}

func TestImageThatStays(t *testing.T) {
	x := imageRow("debian", build("1"))
	for name, row := range map[string]object{
		"older Scuro":         with(x, "manifest", ""),
		"no digest":           with(x, "manifest", "V1"),
		"short digest":        with(x, "manifest", build("1")[:70]),
		"name like an option": with(x, "name", "-y"),
		"path":                with(x, "name", "a/b"),
		"other user":          with(x, "owner", "ana"),
	} {
		s, h := local(t)
		h.images = []object{row}
		im := s.Overview().Inventory.Images[0]
		if im.Keep == "" {
			t.Errorf("%s: no reason", name)
		}
		if d := s.PreviewDelete(im.Ref); d.Error == "" || d.Token != "" {
			t.Errorf("%s: reviewed %+v", name, d)
		}
	}
	// A machine of this account needs it.
	s, h := local(t)
	h.images = []object{x}
	for _, want := range []string{"The machine First uses this image. Remove it first.", "These machines use this image: First, b. Remove them first."} {
		h.vms = append(h.vms, fakeVM{Name: []string{"a", "b"}[len(h.vms)], Label: []string{"First", ""}[len(h.vms)], Image: "debian", State: "stopped", Definition: "d"})
		if im := s.Overview().Inventory.Images[0]; im.Keep != want {
			t.Errorf("%+v", im)
		}
	}
	// An image that cannot start is one that a user wants to delete.
	s, h = local(t)
	h.images = []object{with(x, "error", "Not signed")}
	if out := s.Delete(s.PreviewDelete(imageRef(t, s)).Token); out.Status != done || len(h.images) != 0 {
		t.Fatalf("%+v", out)
	}
}

func TestImageReviewReadsAgain(t *testing.T) {
	broken := fail("Daemon unavailable")
	for _, c := range []struct {
		name   string
		change func(h *fakeHost)
		want   string
	}{
		{"absent", func(h *fakeHost) { h.images = nil }, "no longer lists"},
		{"rebuilt", func(h *fakeHost) { h.images[0] = imageRow("lab", build("2")) }, "replaced"},
		{"new machine", func(h *fakeHost) {
			h.vms = []fakeVM{{Name: "a", Label: "First", Image: "lab", State: "stopped", Definition: "d"}}
		}, "The machine First uses this image."},
		{"unread machines", func(h *fakeHost) { h.before = answer("ps", broken) }, "which machines use"},
		{"unread vaults", func(h *fakeHost) { h.before = answer("vault", broken) }, "which vaults need"},
		{"unread disks", func(h *fakeHost) { h.before = answer("disk", broken) }, "which disks need"},
		{"unread images", func(h *fakeHost) { h.before = answer("image", broken) }, "Daemon unavailable"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, h := local(t)
			h.images = []object{imageRow("lab", build("1"))}
			r := imageRef(t, s)
			token := s.PreviewDelete(r).Token
			if token == "" {
				t.Fatal("no review")
			}
			h.set(func() { c.change(h) })
			if d := s.PreviewDelete(r); !strings.Contains(d.Error, c.want) {
				t.Errorf("%+v", d)
			}
			if out := s.Delete(token); out.Status != rejected || !strings.Contains(out.Message, c.want) {
				t.Errorf("%+v", out)
			}
			for _, args := range h.calls {
				if slices.Contains(args, "rm") {
					t.Errorf("sent %q", args)
				}
			}
		})
	}
}

func TestImageDeletionRecovery(t *testing.T) {
	good, bad := imageRow("lab", build("1")), with(imageRow("lab", build("1")), "error", "Not signed")
	for _, c := range []struct {
		name   string
		before object
		answer result
		after  []object
		want   string
	}{
		{"refused", good, fail("The image lab is used by the saved VM a"), []object{good}, rejected},
		{"refused, cannot start", bad, fail("Not allowed"), []object{bad}, rejected},
		{"failed halfway", good, fail("Input/output error"), []object{bad}, unknown},
		{"rebuilt", good, fail("Not the build"), []object{imageRow("lab", build("2"))}, unknown},
		{"lost reply", good, result{problem: "Lost"}, nil, unknown},
	} {
		s, h := local(t)
		h.images = []object{c.before}
		d := s.PreviewDelete(imageRef(t, s))
		h.before = func(args []string) *result {
			if args[0] == "image" && args[1] == "rm" {
				h.set(func() { h.images = c.after })
				return &c.answer
			}
			return nil
		}
		if out := s.Delete(d.Token); out.Status != c.want || s.Pending() != "" {
			t.Errorf("%s: %+v", c.name, out)
		}
	}
}
