package scuro

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func vaultRow(name, id string) object {
	return object{"name": name, "id": id, "mib": 6144, "mode": "sealed", "owner_uid": 1000, "path": "/hidden-path"}
}

func diskRow(name, id string) object {
	return object{"name": name, "id": id, "image": "imported", "bytes": 5 << 20, "owner_uid": 1000, "created": 1700000000}
}

// with returns a copy of a row with one field changed.
func with(row object, field string, value any) object {
	out := object{field: value}
	for k, v := range row {
		if k != field {
			out[k] = v
		}
	}
	return out
}

func vaultRef(t *testing.T, s *Session) string {
	t.Helper()
	inv := s.Overview().Inventory
	if inv == nil || len(inv.Vaults) == 0 || inv.Vaults[0].Ref == "" {
		t.Fatalf("%+v", inv)
	}
	return inv.Vaults[0].Ref
}

func TestDeleteStorage(t *testing.T) {
	s, h := local(t, stopped("dev"))
	h.vaults = []object{vaultRow("dev", "V1"), vaultRow("web", "V2")}
	h.disks = []object{diskRow("dev", "D1")}
	inv := s.Overview().Inventory
	b, _ := json.Marshal(inv)
	if strings.Contains(string(b), "V1") || strings.Contains(string(b), "D1") || strings.Contains(string(b), "hidden") {
		t.Fatalf("an ID or a path crossed the binding: %s", b)
	}
	if inv.Vaults[0].Ref == inv.Disks[0].Ref {
		t.Fatal("a vault and a disk share a reference")
	}
	if out := s.Delete(""); out.Status != rejected {
		t.Fatalf("%+v", out)
	}
	d := s.PreviewDelete(inv.Vaults[0].Ref)
	if d.Error != "" || d.Name != "dev" || d.Size != 6144 || !d.Sealed || d.Machine != "Development" || d.Use != "unknown" {
		t.Fatalf("%+v", d)
	}
	// Only the last review counts.
	disk := s.PreviewDelete(inv.Disks[0].Ref)
	if out := s.Delete(d.Token); out.Status != rejected || len(h.vaults) != 2 {
		t.Fatalf("%+v", out)
	}
	out := s.Delete(disk.Token)
	if out.Status != done || len(h.disks) != 0 || len(h.vaults) != 2 || s.Pending() != "" {
		t.Fatalf("%+v", out)
	}
	if last := strings.Join(h.calls[len(h.calls)-1], " "); last != "disk rm -y -id D1 dev" {
		t.Fatal(last)
	}

	// The machine is removed after the review. That needs a new one.
	d = s.PreviewDelete(inv.Vaults[0].Ref)
	if out := s.Remove(s.PreviewRemove(ref(t, s, "dev")).Token); out.Status != done || len(h.vaults) != 2 {
		t.Fatalf("a removal must keep the vault: %+v", out)
	}
	out = s.Delete(d.Token)
	if out.Status != changed || out.Deletion == nil || out.Deletion.Machine != "" || len(h.vaults) != 2 {
		t.Fatalf("%+v", out)
	}
	out = s.Delete(out.Deletion.Token)
	if out.Status != done || out.Message != "The vault of dev was deleted." || len(h.vaults) != 1 || h.vaults[0]["name"] != "web" {
		t.Fatalf("%+v", out)
	}
	if last := strings.Join(h.calls[len(h.calls)-1], " "); last != "vault rm -y -id V1 dev" {
		t.Fatal(last)
	}
}

func TestStorageThatStays(t *testing.T) {
	v, d := vaultRow("dev", "V1"), diskRow("dev", "D1")
	for _, c := range []struct {
		name  string
		vault object
		disk  object
	}{
		{"no ID", with(v, "id", ""), with(d, "id", "")},
		{"ID like an option", with(v, "id", "-y"), with(d, "id", "-y")},
		{"ID with a space", with(v, "id", "a b"), with(d, "id", "a b")},
		{"attached", with(v, "in_use", true), with(d, "in_use", true)},
		{"damaged", with(v, "error", "The vault disk is missing"), object{"name": "dev", "unreadable": true}},
		{"busy", with(v, "busy", true), nil},
		{"bad name", with(v, "name", "-rf"), with(d, "name", "a/b")},
		{"changed name", with(v, "name", "dev\u202e"), with(d, "name", "Dev")},
		{"no name", object{"name": "", "owner_uid": -1, "error": "Some records cannot be read"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, h := local(t, stopped("dev"))
			h.vaults = []object{c.vault}
			if c.disk != nil {
				h.disks = []object{c.disk}
			}
			inv := s.Overview().Inventory
			refs := []string{inv.Vaults[0].Ref}
			if inv.Vaults[0].Keep == "" {
				t.Error("no reason for the vault")
			}
			for _, d := range inv.Disks {
				refs = append(refs, d.Ref)
				if d.Keep == "" {
					t.Error("no reason for the disk")
				}
			}
			for _, ref := range refs {
				if d := s.PreviewDelete(ref); d.Error == "" || d.Token != "" {
					t.Errorf("reviewed: %+v", d)
				}
			}
		})
	}
	s, h := local(t)
	h.vaults = []object{v, vaultRow("dev", "V2")}
	if inv := s.Overview().Inventory; inv.Vaults[0].Ref != "" || inv.Vaults[1].Ref != "" {
		t.Fatalf("a repeated name got a reference: %+v", inv.Vaults)
	}
}

func TestDeletionReviewReadsAgain(t *testing.T) {
	broken := fail("Daemon unavailable")
	for _, c := range []struct {
		name   string
		change func(h *fakeHost)
		want   string
	}{
		{"absent", func(h *fakeHost) { h.vaults = nil }, "no longer lists"},
		{"replaced", func(h *fakeHost) { h.vaults[0] = vaultRow("dev", "V2") }, "replaced"},
		{"attached", func(h *fakeHost) { h.vaults[0] = with(h.vaults[0], "in_use", true) }, "attached"},
		{"running machine", func(h *fakeHost) { h.vms = []fakeVM{dev("boot")} }, "is running now"},
		{"unreadable list", func(h *fakeHost) { h.before = answer("vault", broken) }, "Daemon unavailable"},
		{"no list", func(h *fakeHost) { h.before = answer("vault", reply(object{"schema_version": 1})) }, incompatible},
		{"new schema", func(h *fakeHost) {
			h.before = answer("vault", reply(object{"schema_version": 2, "vaults": []object{}}))
		}, incompatible},
		{"unread machines", func(h *fakeHost) { h.before = answer("ps", broken) }, "which machine uses"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, h := local(t, stopped("dev"))
			h.vaults = []object{vaultRow("dev", "V1")}
			r := vaultRef(t, s)
			token := s.PreviewDelete(r).Token
			h.set(func() { c.change(h) })
			if d := s.PreviewDelete(r); !strings.Contains(d.Error, c.want) {
				t.Errorf("%+v", d)
			}
			// The same change after the review stops the request too.
			if out := s.Delete(token); out.Status != rejected || !strings.Contains(out.Message, c.want) || s.Pending() != "" {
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

func answer(command string, r result) func([]string) *result {
	return func(args []string) *result {
		if args[0] == command {
			return &r
		}
		return nil
	}
}

func TestDeletionRecovery(t *testing.T) {
	good := vaultRow("dev", "V1")
	for _, c := range []struct {
		name   string
		answer result
		after  []object
		list   bool
		want   string
	}{
		{"refused", fail("dev is running"), []object{good}, true, rejected},
		{"old CLI", result{exit: 2, stderr: "flag provided but not defined: -id"}, []object{good}, true, rejected},
		{"failed halfway", fail("Input/output error"), []object{with(good, "error", "The vault disk is missing")}, true, unknown},
		{"replaced", fail("Different vault"), []object{vaultRow("dev", "V2")}, true, unknown},
		{"lost reply, deleted", result{problem: "Lost"}, nil, true, unknown},
		{"lost reply, listed", result{problem: "Lost"}, []object{good}, true, unknown},
		{"error, not listed", fail("Cannot reach the daemon"), nil, true, unknown},
		{"daemon lost", fail("Cannot reach the daemon"), nil, false, unknown},
		{"not launched", result{problem: missing, unstarted: true}, []object{good}, true, rejected},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, h := local(t)
			h.vaults = []object{good}
			d := s.PreviewDelete(vaultRef(t, s))
			sent := 0
			h.before = func(args []string) *result {
				switch {
				case args[0] == "vault" && args[1] == "rm":
					sent++
					h.set(func() { h.vaults = c.after })
					return &c.answer
				case args[0] == "vault" && sent > 0 && !c.list:
					r := fail("Daemon unavailable")
					return &r
				}
				return nil
			}
			out := s.Delete(d.Token)
			if out.Status != c.want || sent != 1 || s.Pending() != "" {
				t.Fatalf("%+v", out)
			}
			if again := s.Delete(d.Token); again.Status != rejected || sent != 1 {
				t.Fatalf("one review was used twice: %+v", again)
			}
		})
	}
}

// The ID in the command protects a vault that appears after the last check.
func TestDeleteNeverReachesAReplacement(t *testing.T) {
	s, h := local(t)
	h.vaults = []object{vaultRow("dev", "V1")}
	d := s.PreviewDelete(vaultRef(t, s))
	h.before = func(args []string) *result {
		if args[0] == "vault" && args[1] == "rm" {
			h.set(func() { h.vaults[0] = vaultRow("dev", "V2") })
		}
		return nil
	}
	if out := s.Delete(d.Token); out.Status != unknown || len(h.vaults) != 1 {
		t.Fatalf("%+v", out)
	}
}

func TestStorageBelongsToItsHost(t *testing.T) {
	s, w := windowsSession(t)
	for _, h := range w.hosts {
		h.vaults = []object{vaultRow("dev", "V1")}
		h.vms = []fakeVM{stopped("dev")}
	}
	r := vaultRef(t, s)
	d := s.PreviewDelete(r)
	if d.Error != "" {
		t.Fatal(d.Error)
	}
	if sel := s.Select(kindWSL, "Test Space é"); sel.Error != nil {
		t.Fatalf("%+v", sel)
	}
	if again := s.PreviewDelete(r); again.Error == "" {
		t.Fatal("a reference of the previous host was accepted")
	}
	if out := s.Delete(d.Token); out.Status != rejected {
		t.Fatalf("%+v", out)
	}
	for name, h := range w.hosts {
		if len(h.vaults) != 1 {
			t.Fatal("deleted on " + name)
		}
	}
}
