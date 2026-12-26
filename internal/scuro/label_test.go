package scuro

import (
	"strings"
	"testing"
)

func TestSetLabel(t *testing.T) {
	s, h := local(t, dev("first"), stopped("web"), fakeVM{Name: "other", State: "stopped"})
	r := ref(t, s, "dev")
	for _, label := range []string{"Customer Portal", `-y "quoted" \ text`, "dev", "Büro 7"} {
		out := s.SetLabel(r, " "+label+" ")
		if out.Status != done || out.Name != "dev" || h.vms[0].Label != label || !strings.Contains(out.Message, "hostname is still dev") {
			t.Fatalf("%q: %+v", label, out)
		}
		if last := strings.Join(h.calls[len(h.calls)-1], " "); last != "rename -json -definition def -- @dev "+label {
			t.Fatal(last)
		}
		if ref(t, s, "dev") != r {
			t.Fatal("a label changed the reference")
		}
	}
	if out := s.SetLabel(ref(t, s, "web"), "Shop"); out.Status != done || h.vms[1].Label != "Shop" || h.vms[1].State != "stopped" {
		t.Fatalf("%+v", out)
	}
	// Nothing is sent for these.
	sent := h.count("rename")
	for _, label := range []string{"", "  ", "two\nlines", "a\u202eb"} {
		if out := s.SetLabel(ref(t, s, "web"), label); out.Status != rejected {
			t.Errorf("%q: %+v", label, out)
		}
	}
	for _, name := range []string{"other", ""} { // Scuro reports no definition of a foreign machine
		r := ""
		if name != "" {
			r = ref(t, s, name)
		}
		if out := s.SetLabel(r, "Mine"); out.Status != rejected {
			t.Errorf("%q: %+v", name, out)
		}
	}
	if h.count("rename") != sent {
		t.Fatal("a refused label was sent")
	}
}

func TestSetLabelThroughWSL(t *testing.T) {
	s, w := windowsSession(t)
	h := w.hosts["Ubuntu"]
	r := ref(t, s, "dev")
	for _, label := range []string{`a "b"`, `a\`} {
		if out := s.SetLabel(r, label); out.Status != rejected || h.count("rename") != 0 {
			t.Fatalf("%q: %+v", label, out)
		}
	}
	if out := s.SetLabel(r, "Tom's $HOME; 100% & more"); out.Status != done || len(w.bad) != 0 {
		t.Fatalf("%+v %q", out, w.bad)
	}
}

func TestSetLabelNeverReachesAReplacement(t *testing.T) {
	s, h := local(t, stopped("dev"))
	r := ref(t, s, "dev")
	other := stopped("dev")
	other.Definition = "other"
	h.set(func() { h.vms[0] = other })
	if out := s.SetLabel(r, "New"); out.Status != rejected || h.count("rename") != 0 {
		t.Fatalf("%+v", out)
	}
	// Somebody else changed the label after the last read.
	h.set(func() { h.vms[0] = stopped("dev"); h.vms[0].Label = "Theirs" })
	if out := s.SetLabel(r, "New"); out.Status != rejected || h.count("rename") != 0 || !strings.Contains(out.Message, "It is Theirs now") {
		t.Fatalf("%+v", out)
	}
	// It is replaced after the check. The ID in the command stops it.
	h.set(func() { h.vms[0] = stopped("dev") })
	h.before = func(args []string) *result {
		if args[0] == "rename" {
			h.set(func() { h.vms[0] = other })
		}
		return nil
	}
	if out := s.SetLabel(r, "New"); out.Status != rejected || h.vms[0].Label != other.Label || h.count("rename") != 1 {
		t.Fatalf("%+v", out)
	}
}

func TestSetLabelRecovery(t *testing.T) {
	renamed := func(label string) result {
		return reply(object{"schema_version": 1, "action": "rename", "name": "dev", "old_label": "Development", "label": label})
	}
	for _, c := range []struct {
		name   string
		answer result
		after  string // the label that the next read shows
		want   string
		text   string
	}{
		{"older Scuro", result{exit: 2, stderr: "Usage: scuro rename [-json] VM LABEL\n"}, "Development", rejected, "Update Scuro"},
		{"refused", fail("Not allowed"), "Development", rejected, "Not allowed"},
		{"did not run", result{problem: missing, unstarted: true}, "Development", rejected, missing},
		{"other text", renamed("New?"), "New?", partial, "The label is now New?"},
		{"lost reply", result{problem: "Lost"}, "New", unknown, "is New now"},
		{"lost request", result{problem: "Lost"}, "Development", unknown, "is Development now"},
		{"failed after the change", fail("Broken pipe"), "New", unknown, "is New now"},
		{"unknown reply", reply(object{"schema_version": 9}), "New", unknown, "not confirmed"},
		{"other machine", reply(object{"schema_version": 1, "action": "rename", "name": "web", "label": "New"}), "Development", unknown, "not confirmed"},
		{"not listed", result{problem: "Lost"}, "", unknown, "Refresh"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, h := local(t, dev("first"))
			r := ref(t, s, "dev")
			h.before = func(args []string) *result {
				if args[0] != "rename" {
					return nil
				}
				h.set(func() {
					h.vms[0].Label = c.after
					if c.after == "" {
						h.vms = nil
					}
				})
				return &c.answer
			}
			out := s.SetLabel(r, "New")
			if out.Status != c.want || !strings.Contains(out.Message, c.text) || h.count("rename") != 1 || s.Pending() != "" {
				t.Fatalf("%+v", out)
			}
		})
	}
}
