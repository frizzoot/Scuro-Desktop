package scuro

import (
	"strings"
	"sync"
	"testing"
)

func TestOverviewWithUnavailableDaemon(t *testing.T) {
	view, _ := read(func(args ...string) result {
		switch strings.Join(args, " ") {
		case "version -json":
			return result{stdout: []byte(`{"version":"unknown"}`)}
		case "report -json":
			return result{exit: 1, stderr: "Inventory unavailable"}
		case "ps -a -json":
			return result{exit: 1, stderr: "Daemon unavailable\nCheck service\x1b"}
		case "doctor -json":
			return result{exit: 1, stdout: []byte(`{"schema_version":1,"ok":false,"findings":[{"group":"required","level":"error","message":"KVM missing","hint":"Check firmware"}]}`)}
		case "project ls -json":
			return result{exit: 2, stderr: "Error: Projects unavailable"}
		case "peer ls -json":
			return result{stdout: []byte(`{"schema_version":1,"peers":[]}`)}
		case "upgrade -check -json -offline":
			return result{exit: 1, stderr: "Error: The daemon is not running"}
		default:
			t.Fatalf("unexpected command %q", args)
			return result{}
		}
	}, missing, nil)
	if view.Machines != nil || view.MachineError != "Daemon unavailable Check service" || view.Version != "unknown" {
		t.Fatalf("incorrect machine result: %+v", view)
	}
	if view.HostError != "" || view.Doctor == nil || *view.Doctor.OK || len(view.Doctor.Findings) != 1 || view.Doctor.Findings[0].Hint != "Check firmware" {
		t.Fatalf("missing diagnostic: %+v", view)
	}
	if view.Projects != nil || view.ProjectError != "Projects unavailable" {
		t.Fatalf("projects: %+v", view)
	}
	if view.Upgrades != nil || view.UpgradeError != "The daemon is not running" {
		t.Fatalf("upgrades: %+v", view)
	}
}

func TestDiagnostic(t *testing.T) {
	for in, want := range map[string]string{
		"Error: No key\n    Hint: Unlock the key\n":                        "No key. Unlock the key",
		"Error: Policy \"lab\" is invalid:\n  name: missing\n":             "Policy \"lab\" is invalid: name: missing",
		"Error: No memory is free\n    The VM stays saved and stopped\n":   "No memory is free. The VM stays saved and stopped",
		"Error: The daemon stopped.\n\n    Check the service: scuro log\n": "The daemon stopped. Check the service: scuro log",
	} {
		if got := diagnostic(in); got != want {
			t.Errorf("%q gives %q, not %q", in, got, want)
		}
	}
}

func TestVersionFailureStopsReads(t *testing.T) {
	calls := 0
	view, _ := read(func(...string) result { calls++; return result{problem: missing} }, missing, nil)
	if calls != 1 || view.HostError != missing || view.MachineError != missing || view.UpgradeError != missing {
		t.Fatalf("calls %d, view %+v", calls, view)
	}
}

// A refresh of a known host runs the version with the other reads, and the
// version still decides the outcome.
func TestKnownHostReadsInParallel(t *testing.T) {
	var mu sync.Mutex
	asked := map[string]int{}
	replies := func(version result, control bool) func(...string) result {
		return func(args ...string) result {
			key := strings.Join(args, " ")
			mu.Lock()
			asked[key]++
			mu.Unlock()
			switch key {
			case "version -json":
				return version
			case "control status -json":
				if !control {
					t.Errorf("control status asked of a Scuro without it")
				}
				return result{stdout: []byte(`{"schema_version":1,"scopes":[]}`)}
			case "doctor -json":
				return result{stdout: []byte(`{"schema_version":1,"ok":true,"findings":[]}`)}
			case "ps -a -json":
				return result{stdout: []byte(`{"schema_version":1,"vms":[{"name":"dev"}]}`)}
			}
			return result{exit: 1, stderr: "Error: unavailable"}
		}
	}

	// The version fails: nothing else that was read is shown.
	view, ids := read(replies(result{problem: missing}, true), missing, []string{controlJSON})
	if view.HostError != missing || view.Doctor != nil || view.Machines != nil || ids != nil || view.Controls != nil {
		t.Fatalf("a failed version kept other reads: %+v", view)
	}
	if asked["doctor -json"] != 1 || asked["version -json"] != 1 {
		t.Fatalf("reads did not run together: %v", asked)
	}

	// The feature went away: the optimistic control read is dropped.
	clear(asked)
	view, _ = read(replies(result{stdout: []byte(`{"version":"v1","capabilities":[]}`)}, true), missing, []string{controlJSON})
	if view.Version != "v1" || view.Controls != nil || view.ControlError != "" || len(view.Machines) != 1 {
		t.Fatalf("stale feature kept: %+v", view)
	}

	// A new feature: its read runs after the version reports it.
	clear(asked)
	view, _ = read(replies(result{stdout: []byte(`{"version":"v2","capabilities":["` + controlJSON + `"]}`)}, true), missing, []string{})
	if view.Version != "v2" || asked["control status -json"] != 1 {
		t.Fatalf("new feature not read: %+v %v", view, asked)
	}
}

func TestMachineList(t *testing.T) {
	rows, _, problem := machines(result{stdout: []byte(`{"schema_version":1,"vms":[
      {"name":"dev","label":"Dev\u202e\nbox","spec":{"vcpus":2,"memory_mib":2048},"future":true},
      {"name":"db","state":"paused"},{"name":"web","state":"stopped"},{"name":"batch","state":"new"}
    ]}`)})
	if problem != "" || len(rows) != 4 || rows[0].Label != "Dev  box" || rows[0].Spec == nil || rows[0].Spec.Memory != 2048 {
		t.Fatalf("%+v %q", rows, problem)
	}
	for i, want := range []string{"running", "paused", "stopped", "unknown"} {
		if rows[i].State != want {
			t.Errorf("row %d: got %s", i, rows[i].State)
		}
	}
}

func TestOnlyEmptyListMeansNoMachines(t *testing.T) {
	rows, _, problem := machines(result{stdout: []byte(`{"schema_version":1,"vms":[]}`)})
	if rows == nil || len(rows) != 0 || problem != "" {
		t.Fatal("empty inventory must remain empty")
	}
	for _, data := range []string{`{`, `{}`, `{"schema_version":1,"vms":null}`, `{"schema_version":2,"vms":[]}`, `{"schema_version":1,"vms":[{}]}`} {
		if rows, _, problem := machines(result{stdout: []byte(data)}); rows != nil || problem == "" {
			t.Errorf("accepted %s", data)
		}
	}
}

func TestHostCheckStatus(t *testing.T) {
	for _, r := range []result{
		{stdout: []byte(`{"schema_version":1,"ok":false,"findings":[]}`)},
		{exit: 1, stdout: []byte(`{"schema_version":1,"ok":true,"findings":[]}`)},
		{stdout: []byte(`{"schema_version":1,"findings":[]}`)},
		{stdout: []byte(`{"schema_version":2,"ok":true,"findings":[]}`)},
	} {
		if d, p := checks(r); d != nil || p == "" {
			t.Errorf("accepted %s", r.stdout)
		}
	}
	d, p := checks(result{stdout: []byte(`{"schema_version":1,"ok":true,"findings":[{"level":"warning","message":"Optional feature unavailable"}]}`)})
	if d == nil || !*d.OK || p != "" || d.Findings[0].Level != "warning" {
		t.Fatal("warning lost")
	}
}
