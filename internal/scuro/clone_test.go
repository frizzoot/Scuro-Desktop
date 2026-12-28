package scuro

import (
	"strings"
	"testing"
)

func cloneSession(t *testing.T, vms ...fakeVM) (*Session, *fakeHost) {
	t.Helper()
	s, h := local(t, vms...)
	h.set(func() { h.features = []string{cloneReview} })
	return s, h
}

func TestClone(t *testing.T) {
	s, h := cloneSession(t, stopped("web"), fakeVM{Name: "other", State: "stopped"})
	r := ref(t, s, "web")
	p := s.PreviewClone(r, " -Web Copy ")
	if p.Error != "" || p.Label != "-Web Copy" || p.Name != "web-copy" || p.SourceName != "web" || p.Image != "debian" || p.Keys != 1 || !p.RulesDiffer ||
		p.Memory != 2048 || len(p.Egress) != 1 || p.Token == "" || len(h.vms) != 2 {
		t.Fatalf("%+v", p)
	}
	if o := s.Clone("other"); o.Status != rejected || h.count("clone") != 0 {
		t.Fatalf("%+v", o)
	}
	o := s.Clone(p.Token)
	if o.Status != done || o.Name != "web-copy" || !strings.Contains(o.Message, "It is stopped.") || len(h.vms) != 3 {
		t.Fatalf("%+v", o)
	}
	want := "clone -json -definition def -base base-def -hostname web-copy -- @web -Web Copy"
	if last := strings.Join(h.calls[len(h.calls)-1], " "); last != want {
		t.Fatalf("%s\nwant %s", last, want)
	}
	// One review, one request.
	if o := s.Clone(p.Token); o.Status != rejected || h.count("clone") != 1 {
		t.Fatalf("%+v", o)
	}
	for _, label := range []string{"", "two\nlines"} {
		if p := s.PreviewClone(r, label); p.Error == "" || p.Token != "" {
			t.Errorf("%q: %+v", label, p)
		}
	}
	if p := s.PreviewClone(ref(t, s, "other"), "Copy"); p.Error == "" {
		t.Errorf("a machine of another user: %+v", p)
	}
}

// Without the preview, a clone cannot be bound to what the user saw.
func TestCloneNeedsItsFeature(t *testing.T) {
	s, h := local(t, stopped("web"))
	if p := s.PreviewClone(ref(t, s, "web"), "Copy"); p.Error == "" {
		t.Fatalf("%+v", p)
	}
	for _, c := range h.calls {
		if c[0] == "clone" {
			t.Fatal(c)
		}
	}
}

func TestCloneRefusesAnotherMachineOrPolicy(t *testing.T) {
	s, h := cloneSession(t, stopped("web"))
	p := s.PreviewClone(ref(t, s, "web"), "Copy")
	h.set(func() { h.vms[0].Definition = "new" })
	if o := s.Clone(p.Token); o.Status != rejected || !strings.Contains(o.Message, "Nothing was created.") || len(h.vms) != 1 {
		t.Fatalf("%+v", o)
	}
}

func TestCloneLostReply(t *testing.T) {
	s, h := cloneSession(t, stopped("web"))
	p := s.PreviewClone(ref(t, s, "web"), "Copy")
	lost := false
	h.before = func(args []string) *result {
		if args[0] != "clone" || lost {
			return nil
		}
		lost = true
		h.scuro(args) // it was saved
		return &result{problem: "Scuro is still working on this request."}
	}
	if o := s.Clone(p.Token); o.Status != partial || !strings.Contains(o.Message, "did not confirm") || len(h.vms) != 2 {
		t.Fatalf("%+v", o)
	}
}

func TestClonePreviewNeedsEveryField(t *testing.T) {
	s, h := cloneSession(t, stopped("web"))
	r := ref(t, s, "web")
	for _, field := range []string{"base", "login_keys", "rules_differ", "source_definition", "source", "policy", "plan", "dry_run", "name", "image"} {
		h.set(func() { h.hide = field })
		if p := s.PreviewClone(r, "Copy"); p.Error != incompatible {
			t.Errorf("without %s: %+v", field, p.Error)
		}
	}
}
