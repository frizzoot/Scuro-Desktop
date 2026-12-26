package scuro

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// service is a machine that opens a port to the host.
func service() fakeVM {
	return fakeVM{Name: "web", Label: "Web Server", State: "running", Instance: "boot-w", Definition: "def-w", Ports: []int{22, 8080}, TPM: "measured", Console: true}
}

func TestCheckPort(t *testing.T) {
	s, h := local(t, service())
	web := ref(t, s, "web")
	if c := s.CheckPort(web, 8080); !c.OK || c.Message == "" {
		t.Fatalf("%+v", c)
	}
	if !slices.ContainsFunc(h.calls, func(c []string) bool {
		return slices.Equal(c, []string{"forward", "check", "-json", "@web", "8080"})
	}) {
		t.Fatalf("%q", h.calls)
	}
	before := len(h.calls)
	if c := s.CheckPort(web, 5432); c.OK || c.Message == "" || len(h.calls) != before {
		t.Fatalf("a port that the policy does not open reached Scuro: %+v", c)
	}
	answer := func(r result) {
		h.set(func() {
			h.before = func(args []string) *result {
				if args[0] == "forward" {
					return &r
				}
				return nil
			}
		})
	}
	for code, text := range portAnswers {
		r := reply(object{"schema_version": 1, "name": "web", "port": 8080, "code": code})
		if code != "ok" {
			r.exit = 1
		}
		answer(r)
		if c := s.CheckPort(web, 8080); c.OK != (code == "ok") || c.Message != text {
			t.Errorf("%s: %+v", code, c)
		}
	}
	for _, r := range []result{
		reply(object{"schema_version": 1, "name": "web", "port": 8080, "code": "denied"}), // with exit 0
		reply(object{"schema_version": 1, "name": "web", "port": 8080, "code": "new"}),
		reply(object{"schema_version": 1, "name": "dev", "port": 8080, "code": "ok"}),
		reply(object{"schema_version": 2, "name": "web", "port": 8080, "code": "ok"}),
	} {
		answer(r)
		if c := s.CheckPort(web, 8080); c.OK || c.Message != incompatible {
			t.Errorf("accepted %s", r.stdout)
		}
	}
	answer(fail("The daemon is not running"))
	if c := s.CheckPort(web, 8080); c.OK || c.Message != "The daemon is not running" {
		t.Fatalf("%+v", c)
	}
	// An answer for another boot is no answer.
	h.set(func() { h.before = nil; h.vms[0].Instance = "boot-x" })
	if c := s.CheckPort(web, 8080); c.OK || !strings.Contains(c.Message, "restarted or was replaced") {
		t.Fatalf("%+v", c)
	}
}

func TestCheckBoot(t *testing.T) {
	plain := dev("boot-1")
	s, h := local(t, service(), plain)
	web := ref(t, s, "web")
	if c := s.CheckBoot(web); !c.OK || h.count("attest") != 1 {
		t.Fatalf("%+v", c)
	}
	if c := s.CheckBoot(ref(t, s, "dev")); c.OK || h.count("attest") != 1 {
		t.Fatalf("a machine without a measured boot was checked: %+v", c)
	}
	h.set(func() {
		h.before = func(args []string) *result {
			if args[0] == "attest" {
				return &result{exit: 1, stdout: []byte("OK: Verified the TPM quote of web\n"), stderr: "Error: The kernel differs from the installed image\n"}
			}
			return nil
		}
	})
	if c := s.CheckBoot(web); c.OK || c.Message != "The kernel differs from the installed image" {
		t.Fatalf("%+v", c)
	}
	h.set(func() { h.before = nil; h.vms[0].Instance = "boot-x" })
	if c := s.CheckBoot(web); c.OK || !strings.Contains(c.Message, "restarted or was replaced") {
		t.Fatalf("%+v", c)
	}
}

var instanceField = regexp.MustCompile(`"instance": "[^"]*"`)

// A valid signature proves only that the record is real. The image has to match
// too.
func TestCheckBootParts(t *testing.T) {
	s, h := onExamples(t)
	web := machineRef(t, s.Overview(), "web")
	state := func(c Check) (states []string) {
		for _, p := range c.Parts {
			states = append(states, p.State)
		}
		return states
	}
	for file, want := range map[string]struct {
		states  []string
		message string
	}{
		"attest-image-failed": {[]string{"passed", "failed", "", "", "", ""}, "The measured root filesystem is not the signed image's (dm-verity root hash differs)."},
		"attest-quote-failed": {[]string{"failed", "", "", "", "", ""}, "The quote is not signed by the key of this VM."},
	} {
		h.instead["attest"] = file
		c := s.CheckBoot(web)
		if c.OK || c.Message != want.message || !slices.Equal(state(c), want.states) {
			t.Errorf("%s: %+v", file, c)
		}
	}

	delete(h.instead, "attest")
	_, good := readExample(t, "attest")
	real := s.exec
	const late = "1 measurement(s) were added after the workload started"
	changed := func(status int, pairs ...string) func(string) result {
		return func(text string) result {
			for i := 0; i < len(pairs); i += 2 {
				if !strings.Contains(text, pairs[i]) {
					t.Errorf("the example has no %s", pairs[i])
				}
				text = strings.Replace(text, pairs[i], pairs[i+1], 1)
			}
			return result{stdout: []byte(text), exit: status}
		}
	}
	for name, change := range map[string]func(string) result{
		"another boot": func(text string) result {
			return result{stdout: []byte(strings.Replace(text, `"instance": "`, `"instance": "X`, 1))}
		},
		"another machine": func(text string) result {
			return result{stdout: []byte(strings.Replace(text, `"name": "web"`, `"name": "dev"`, 1))}
		},
		"no comparison": func(text string) result {
			return result{stdout: []byte(strings.Replace(text, `"matched"`, `"skipped"`, 1))}
		},
		"a new result": func(text string) result {
			return result{stdout: []byte(strings.Replace(text, `"matched"`, `"partly"`, 1))}
		},
		"an exit status that differs": func(text string) result { return result{stdout: []byte(text), exit: 1} },
		"no reply":                    func(string) result { return result{} },
		"an error":                    func(string) result { return result{exit: 1, stderr: "Error: Web does not answer\n"} },
	} {
		s.exec = func(ctx context.Context, limit time.Duration, argv []string) result {
			if argv[1] == "attest" {
				return change(string(good.stdout))
			}
			return real(ctx, limit, argv)
		}
		if c := s.CheckBoot(web); c.OK || c.Message == "" || len(c.Parts) > 0 != (name == "no comparison") {
			t.Errorf("%s: %+v", name, c)
		}
	}

	// A late entry breaks the order of the record. The image can still match it,
	// but that proves nothing.
	s.exec = func(ctx context.Context, limit time.Duration, argv []string) result {
		if argv[1] == "attest" {
			return changed(1, `"verified": true`, `"verified": false`, `"problems": []`, `"problems": ["`+late+`"]`)(string(good.stdout))
		}
		return real(ctx, limit, argv)
	}
	if c := s.CheckBoot(web); c.OK || c.Message != late+"." || !slices.Equal(state(c), []string{"failed", "", "", "", "", ""}) || c.Parts[1].Value == "Matches" {
		t.Errorf("a late entry: %+v", c)
	}

	// The scuro command of a new package can still talk to the services of
	// v0.1.0-alpha.1. They do not name the boot, so the check never passes.
	const old = "the running Scuro services are older than this command"
	for status, want := range []string{incompatible, "The" + old[3:] + "."} {
		s.exec = func(ctx context.Context, limit time.Duration, argv []string) result {
			if argv[1] != "attest" {
				return real(ctx, limit, argv)
			}
			text := instanceField.ReplaceAllString(string(good.stdout), `"instance": ""`)
			text = strings.ReplaceAll(text, `"problems": []`, `"problems": ["`+old+`"]`)
			return result{stdout: []byte(strings.Replace(text, `"matched"`, `"failed"`, 1)), exit: status}
		}
		if c := s.CheckBoot(web); c.OK || c.Message != want || len(c.Parts) != 0 {
			t.Errorf("older services, status %d: %+v", status, c)
		}
	}

	// The machine restarts during the check, so the answer is for the last boot.
	asked := false
	s.exec = func(ctx context.Context, limit time.Duration, argv []string) result {
		r := real(ctx, limit, argv)
		if asked = asked || argv[1] == "attest"; asked && argv[1] == "ps" {
			r.stdout = []byte(strings.Replace(string(r.stdout), `"instance": "`, `"instance": "X`, 1))
		}
		return r
	}
	if c := s.CheckBoot(web); c.OK || len(c.Parts) != 0 || !strings.Contains(c.Message, "restarted or was replaced") {
		t.Errorf("a restart during the check: %+v", c)
	}
}

// The names in scuro version -json decide how Desktop asks. A Scuro without the
// list is v0.1.0-alpha.1.
func TestFeatures(t *testing.T) {
	s, _ := onExamples(t)
	real := s.exec
	_, version := readExample(t, "version")
	var parts struct{ Capabilities []string }
	if err := json.Unmarshal(version.stdout, &parts); err != nil || !slices.Contains(parts.Capabilities, "attest.json") {
		t.Fatalf("%v %+v", err, parts)
	}
	for list, asJSON := range map[string]bool{
		``:                                  false,
		`, "capabilities": null`:            false,
		`, "capabilities": []`:              false,
		`, "capabilities": ["later"]`:       false,
		`, "capabilities": ["logs.follow"]`: false,
		`, "capabilities": ["later", "attest.json"]`: true,
	} {
		var asked []string
		s.exec = func(ctx context.Context, limit time.Duration, argv []string) result {
			switch argv[1] {
			case "version":
				return result{stdout: []byte(`{"version": "v0.1.0-alpha.1"` + list + `}`)}
			case "attest":
				if asked = argv[1:]; !slices.Contains(argv, "-json") {
					return result{stdout: []byte("OK: Verified the TPM quote of web\n")}
				}
			}
			return real(ctx, limit, argv)
		}
		web := machineRef(t, s.Overview(), "web")
		if c := s.CheckBoot(web); !c.OK || slices.Contains(asked, "-json") != asJSON || len(c.Parts) > 0 != asJSON {
			t.Errorf("%q: %q %+v", list, asked, c)
		}
	}
}

func TestLogsAndConsole(t *testing.T) {
	s, h := local(t, service(), dev("boot-1"))
	var opened []string
	s.open = func(argv []string) error { opened = argv; return nil }
	web, other := ref(t, s, "web"), ref(t, s, "dev")
	if l := s.OpenLogs(web); l.Error != "" || !slices.Equal(opened, []string{"sh", "-c", stay, "sh", "scuro", "logs", "-n", "200", "@web"}) {
		t.Fatalf("%+v %q", l, opened)
	}
	if l := s.OpenConsole(web); l.Error != "" || !slices.Equal(opened, []string{"scuro", "console", "@web"}) {
		t.Fatalf("%+v %q", l, opened)
	}
	opened = nil
	if l := s.OpenConsole(other); l.Error == "" || opened != nil {
		t.Fatalf("a console opened for a machine without one: %q", opened)
	}
	s.open = func([]string) error { return errors.New("no terminal") }
	if l := s.OpenLogs(web); l.Error == "" || l.Command != "scuro logs -n 200 @web" {
		t.Fatalf("%+v", l)
	}
	h.set(func() { h.features = []string{"attest.json", "logs.follow"} })
	s.Overview()
	if l := s.OpenLogs(web); l.Command != "scuro logs -n 200 -f @web" {
		t.Fatalf("%+v", l)
	}
	h.set(func() { h.vms[0].Instance = "boot-x" })
	s.open = func([]string) error { t.Error("a terminal opened for another boot"); return nil }
	if l := s.OpenLogs(web); !strings.Contains(l.Error, "restarted or was replaced") || l.Command != "" {
		t.Fatalf("%+v", l)
	}

	// The script reaches the distribution without a character that wsl.exe
	// changes.
	if strings.ContainsAny(stay, `"\'`) {
		t.Fatal(stay)
	}
	w, _ := windowsSession(t)
	w.open = func(argv []string) error { opened = argv; return nil }
	if l := w.OpenLogs(ref(t, w, "dev")); l.Error != "" ||
		!slices.Equal(opened, []string{"--distribution", "Ubuntu", "--user", "dev", "--exec", "sh", "-c", stay, "sh", "scuro", "logs", "-n", "200", "@dev"}) {
		t.Fatalf("%+v %q", l, opened)
	}
}

func TestForwards(t *testing.T) {
	s, h := local(t, service())
	web := ref(t, s, "web")
	for _, bad := range [][2]int{{5432, 5432}, {8080, 80}, {8080, 70000}, {8080, 0}} {
		if o := s.AddForward(web, bad[0], bad[1]); o.Status != rejected || h.count("forward") != 0 {
			t.Fatalf("%v: %+v", bad, o)
		}
	}
	o := s.AddForward(web, 8080, 9000)
	if o.Status != done || !strings.Contains(o.Message, "127.0.0.1:9000") || !strings.Contains(o.Message, "forward-web-8080.key") {
		t.Fatalf("%+v", o)
	}
	if !slices.ContainsFunc(h.calls, func(c []string) bool {
		return slices.Equal(c, []string{"forward", "-d", "-listen", "127.0.0.1:9000", "@web", "8080"})
	}) {
		t.Fatalf("%q", h.calls)
	}
	// Desktop refuses a second forward to the same port without a start.
	started := func() (n int) {
		for _, c := range h.calls {
			if slices.Contains(c, "-d") {
				n++
			}
		}
		return n
	}
	for _, again := range [][2]int{{8080, 9001}, {22, 9000}} {
		if o = s.AddForward(web, again[0], again[1]); o.Status != rejected || started() != 1 {
			t.Fatalf("%+v", o)
		}
	}

	list := s.Overview().Inventory.Forwards
	if len(list) != 1 || list[0].Ref == "" || list[0].NeedsKey == nil || !*list[0].NeedsKey {
		t.Fatalf("%+v", list)
	}
	first := list[0].Ref
	stopped := func() bool {
		return slices.ContainsFunc(h.calls, func(c []string) bool { return len(c) > 1 && c[0] == "forward" && c[1] == "stop" })
	}
	if o = s.StopForward("web"); o.Status != rejected || stopped() {
		t.Fatalf("a name from the page reached Scuro: %+v", o)
	}
	h.set(func() { h.routes[0]["listen"] = "127.0.0.1:9002" })
	if o = s.StopForward(first); o.Status != rejected || stopped() {
		t.Fatalf("another forward was stopped: %+v", o)
	}
	h.set(func() { h.routes[0]["listen"] = "127.0.0.1:9000" })
	refuse := func(command string, r result) {
		h.set(func() {
			h.before = func(args []string) *result {
				if args[0] == "forward" && args[1] == command {
					return &r
				}
				return nil
			}
		})
	}
	refuse("stop", fail("Failed to connect to the user bus"))
	if o = s.StopForward(first); o.Status != rejected || !strings.Contains(o.Message, "still runs") || !strings.Contains(o.Message, "user bus") {
		t.Fatalf("%+v", o)
	}
	h.set(func() { h.before = nil })
	if o = s.StopForward(first); o.Status != done || len(h.routes) != 0 || s.Pending() != "" {
		t.Fatalf("%+v", o)
	}

	refuse("-d", fail("scuro-forward-web-8080.service did not start"))
	if o = s.AddForward(web, 8080, 8080); o.Status != rejected || !strings.Contains(o.Message, "did not start") {
		t.Fatalf("%+v", o)
	}
	refuse("-d", result{}) // it says yes, but nothing runs
	if o = s.AddForward(web, 8080, 8080); o.Status != unknown || s.Pending() != "" {
		t.Fatalf("%+v", o)
	}
}

func TestForwardReferences(t *testing.T) {
	list := []Forward{{VM: "web", Port: "8080", Listen: "-"}, {VM: "-web", Port: "80"}, {VM: "web", Port: "080"}, {VM: "web", Port: "x"}}
	known := identifyForwards(list)
	if len(known) != 1 || list[0].Ref == "" || list[1].Ref+list[2].Ref+list[3].Ref != "" {
		t.Fatalf("%+v", list)
	}
}
