package scuro

import (
	"slices"
	"strings"
	"testing"
)

func controlState(change object) object {
	out := object{"all": false, "network": false, "vms": false, "host_network": false, "host_vms": false, "traffic_blocked": false, "durable": true,
		"vm": []object{{"name": "dev", "state": "running", "managed": true, "gpu": true}, {"name": "web", "state": "paused", "managed": true, "resumes": true, "problem": "QMP \u202e unavailable"}}}
	for k, v := range change {
		out[k] = v
	}
	return out
}

func TestReadControls(t *testing.T) {
	s, h := local(t, dev("boot"))
	var answer result
	h.before = func(args []string) *result {
		if args[0] == "control" {
			return &answer
		}
		return nil
	}
	status := func(change object) result {
		out := controlState(change)
		if out["schema_version"] == nil {
			out["schema_version"] = 1
		}
		return reply(out)
	}
	if view := s.Overview(); view.Controls != nil || view.ControlError != "" || h.count("control") != 0 {
		t.Fatalf("an older Scuro: %+v %s", view.Controls, view.ControlError)
	}
	h.set(func() { h.features = []string{controlJSON} })
	answer = status(object{"network": true, "host_vms": true, "traffic_blocked": true})
	c := s.Overview().Controls
	if c == nil || !c.Network || c.Machines || c.HostNetwork || !c.HostMachines || !c.Blocked || c.Fixed ||
		!slices.Equal(c.List, []Controlled{{"dev", "running", false, true, ""}, {"web", "paused", true, false, "QMP   unavailable"}}) {
		t.Fatalf("%+v", c)
	}
	answer = status(object{"durable": false})
	if c := s.Overview().Controls; c == nil || !c.Fixed {
		t.Fatalf("%+v", c)
	}
	for name, r := range map[string]result{
		"another version": status(object{"schema_version": 2}), "the whole host": status(object{"all": true}), "no scope": status(object{"all": nil}),
		"no result": status(object{"traffic_blocked": nil}), "failed": fail("The daemon is not running"), "no reply": {problem: "Scuro did not respond in time."},
	} {
		answer = r
		if view := s.Overview(); view.Controls != nil || view.ControlError == "" || view.MachineError != "" {
			t.Errorf("%s: %+v", name, view.Controls)
		}
	}
}

func TestControl(t *testing.T) {
	s, h := local(t, dev("boot"))
	var answer result
	h.before = func(args []string) *result {
		if args[0] == "control" && args[1] != "status" {
			return &answer
		}
		return nil
	}
	s.Overview()
	if o := s.Control("pause"); o.Status != rejected || h.count("control") != 0 {
		t.Fatalf("an older Scuro: %+v", o)
	}
	h.set(func() { h.features = []string{controlJSON} })
	s.Overview()
	before := h.count("control")
	if o := s.Control("delete"); o.Status != rejected || h.count("control") != before {
		t.Fatalf("%+v", o)
	}
	change := func(exit int, action string, complete any, state object) result {
		r := reply(object{"schema_version": 1, "action": action, "complete": complete, "error": "", "control": controlState(state)})
		if r.exit = exit; exit != 0 {
			r.stderr = "Error: Control change incomplete: web: QMP unavailable\n"
		}
		return r
	}
	for name, c := range map[string]struct {
		action  string
		answer  result
		status  string
		message string
	}{
		"block":                {"block", change(0, "network-block", true, object{"network": true, "traffic_blocked": true}), done, "is blocked"},
		"restore":              {"restore", change(0, "network-restore", true, nil), done, "ended."},
		"restore, held by all": {"restore", change(0, "network-restore", true, object{"host_network": true, "traffic_blocked": true}), done, "because root blocked"},
		"restore, paused":      {"restore", change(0, "network-restore", true, object{"vms": true, "traffic_blocked": true}), done, "the machines are paused"},
		"pause":                {"pause", change(0, "vms-pause", true, object{"vms": true, "traffic_blocked": true}), done, "are paused"},
		"resume":               {"resume", change(0, "vms-resume", true, nil), done, "already paused stay paused"},
		"resume, held":         {"resume", change(0, "vms-resume", true, object{"host_vms": true}), done, "root paused all machines"},
		"some did not resume":  {"resume", change(1, "vms-resume", false, object{"vms": true, "releasing": true, "traffic_blocked": true}), partial, "The network stays blocked. Control change incomplete"},
		"another action":       {"resume", change(0, "vms-pause", true, nil), unknown, "not confirmed"},
		"status and reply":     {"pause", change(0, "vms-pause", false, nil), unknown, "not confirmed"},
		"no result":            {"pause", change(0, "vms-pause", nil, nil), unknown, "not confirmed"},
		"lost reply":           {"pause", result{problem: "Scuro is still working on this request."}, unknown, "still working"},
		"only an error":        {"pause", fail("The daemon is not running"), unknown, "not running"},
		"not started":          {"pause", result{problem: missing, unstarted: true}, rejected, missing},
	} {
		answer = c.answer
		before := h.count("control")
		o := s.Control(c.action)
		if o.Status != c.status || !strings.Contains(o.Message, c.message) || h.count("control") != before+1 || s.Pending() != "" {
			t.Errorf("%s: %+v", name, o)
		}
		if last := h.calls[len(h.calls)-1]; !slices.Equal(last[3:], []string{"-y", "-json"}) {
			t.Errorf("%s: %q", name, last)
		}
	}
}
