package scuro

import (
	"context"
	"strings"
	"testing"
)

const oldComponents = `{"schema_version":1,"up_to_date":false,"outdated":2,"ready":1,"offline":true,"future":true,"items":[
  {"component":"kernel","name":"cpu","state":"outdated","installed":"6.18.60-scuro-cpu","available":"6.18.71-scuro-cpu","reason":"The Scuro package has a newer release","action":"install","ready":true},
  {"component":"images","name":"debian","state":"current","installed":"Release 7","action":"none","ready":false},
  {"component":"gpu","name":"driver","state":"new state","installed":"595","action":"none","note":"Not\u202e\nread","ready":false},
  {"component":"machines","name":"web","label":"Web","state":"outdated","reason":"Uses an outdated CPU kernel","action":"restart","needs_restart":true,"ready":false}]}`

func TestUpgrades(t *testing.T) {
	u, problem := upgrades(result{exit: 3, stdout: []byte(oldComponents)})
	if u == nil || problem != "" || u.Outdated != 2 || len(u.Items) != 4 {
		t.Fatalf("%+v %q", u, problem)
	}
	if k := u.Items[0]; k.State != "outdated" || k.Available != "6.18.71-scuro-cpu" || k.Action != "install" || k.NeedsRestart {
		t.Fatalf("%+v", k)
	}
	if g := u.Items[2]; g.State != "unknown" || g.Note != "Not  read" {
		t.Fatalf("%+v", g)
	}
	if !u.Items[3].NeedsRestart {
		t.Fatalf("%+v", u.Items[3])
	}
	u, problem = upgrades(result{stdout: []byte(`{"schema_version":1,"up_to_date":true,"outdated":0,"items":[]}`)})
	if u == nil || u.Items == nil || problem != "" {
		t.Fatalf("%+v %q", u, problem)
	}
}

func TestUpgradesRefusesOtherReplies(t *testing.T) {
	for name, r := range map[string]result{
		"exit 0 with old components": {stdout: []byte(oldComponents)},
		"exit 3 without them":        {exit: 3, stdout: []byte(`{"schema_version":1,"up_to_date":true,"outdated":0,"items":[]}`)},
		"another schema":             {stdout: []byte(`{"schema_version":2,"up_to_date":true,"outdated":0,"items":[]}`)},
		"no verdict":                 {stdout: []byte(`{"schema_version":1,"outdated":0,"items":[]}`)},
		"no list":                    {stdout: []byte(`{"schema_version":1,"up_to_date":true,"outdated":0,"items":null}`)},
		"a wrong count":              {exit: 3, stdout: []byte(strings.Replace(oldComponents, `"outdated":2`, `"outdated":1`, 1))},
		"a part without a name":      {exit: 3, stdout: []byte(strings.Replace(oldComponents, `"name":"cpu",`, "", 1))},
		"text":                       {exit: 3, stdout: []byte("PART  INSTALLED")},
		"an exit without a text":     {exit: 3, stderr: "Warning: something"},
	} {
		if u, problem := upgrades(r); u != nil || problem != incompatible {
			t.Errorf("%s: %+v %q", name, u, problem)
		}
	}
	for want, r := range map[string]result{
		"The daemon is not running": {exit: 1, stderr: "Error: The daemon is not running\n"},
		"Update Scuro":              {exit: 2, stderr: "Error: unknown command upgrade\n"},
		missing:                     {problem: missing, unstarted: true},
	} {
		if u, problem := upgrades(r); u != nil || !strings.Contains(problem, want) {
			t.Errorf("%+v gives %+v %q", r, u, problem)
		}
	}
}

func TestOpenUpgrade(t *testing.T) {
	s, _ := windowsSession(t)
	var opened []string
	s.open = func(argv []string) error { opened = argv; return nil }
	if v := s.Overview(); v.Upgrades == nil || v.UpgradeError != "" {
		t.Fatalf("%+v %q", v.Upgrades, v.UpgradeError)
	}
	l := s.OpenUpgrade()
	if got := strings.Join(opened, " "); l.Error != "" || !strings.HasPrefix(got, "--distribution Ubuntu --user dev --exec sh -c ") || !strings.HasSuffix(got, " sh scuro upgrade") {
		t.Fatalf("%+v %q", l, opened)
	}
	s.open = func([]string) error { return context.Canceled }
	if l := s.OpenUpgrade(); l.Error == "" || l.Command != "scuro upgrade" {
		t.Fatalf("%+v", l)
	}
}
