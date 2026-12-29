package scuro

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReadReport(t *testing.T) {
	view, _ := read(func(args ...string) result {
		switch strings.Join(args, " ") {
		case "version -json":
			return result{stdout: []byte(`{"version":"v0.1.0"}`)}
		case "report -json":
			return result{stdout: []byte(`{
            "schema_version":2, "host":"workstation", "user":"local",
            "summary":[{"resource":"Machines","complete":true},{"resource":"Routes","complete":false,"problem":"Not available"}],
            "machines":[{"name":"dev","kernel":"linux","health":"ok","stats":{"cpu_percent":-1,"mem_total_mib":1024}}],
            "vaults":[{"name":"dev","mib":1024,"id":"hidden-id","path":"hidden-vault"}],
            "policies":[{"name":"test\u202e\nfile","path":"/hidden-folder/test.json","valid":false,"problems":["Missing\rimage"]}],
            "secrets":[{"name":"hidden-key"}], "routes":[{"from":"dev","to":"web","port":80,"status":"Blocked","note":"web does not serve this port","fix":"Add {\"port\": 80, \"from\": [\"dev\"]} to network.listen","fix_vm":"web"},{"from":"dev","to":"db","port":5432,"status":"Unavailable","note":"Destination unavailable","unavailable":"to"}], "images":[], "disks":[], "kernels":[{"kind":"cpu","version":"6.18"},{"kind":"gpu","error":"not found"}], "forwards":[],"host_access":[], "gpus":[]
        }`)}
		case "doctor -json":
			return result{stdout: []byte(`{"schema_version":1,"ok":true,"findings":[]}`)}
		case "project ls -json":
			return result{stdout: []byte(`{"schema_version":1,"issues":[],"projects":[{"name":"work","path":"/hidden-project/scuro.json","status":"Pass","members":[{"name":"dev","kind":"vm"}],"routes":0,"checks":[]}]}`)}
		case "peer ls -json":
			return result{exit: 1, stderr: "Error: peers file is too large"}
		case "upgrade -check -json -offline":
			return result{exit: 3, stdout: []byte(oldComponents)}
		default:
			t.Fatalf("unexpected command %q", args)
			return result{}
		}
	}, missing, nil)
	if view.Projects == nil || len(view.Projects.List) != 1 || view.Projects.List[0].Ref == "" || view.ProjectError != "" {
		t.Fatalf("%+v %q", view.Projects, view.ProjectError)
	}
	if view.Upgrades == nil || view.Upgrades.Outdated != 2 || view.UpgradeError != "" {
		t.Fatalf("%+v %q", view.Upgrades, view.UpgradeError)
	}
	r := view.Inventory
	if r == nil || len(view.Machines) != 1 || view.Machines[0].Stats.CPU != -1 || r.Vaults[0].Size != 1024 {
		t.Fatalf("%+v", view)
	}
	if len(r.Routes) != 2 || r.Routes[0].Fix != `Add {"port": 80, "from": ["dev"]} to network.listen` || r.Routes[0].FixVM != "web" || r.Routes[1].Unavailable != "to" || r.Routes[1].Fix != "" {
		t.Fatalf("%+v", r.Routes)
	}
	if s := r.Summary[2]; r.Peers != nil || s.Resource != "Peers" || s.Complete || s.Problem != "peers file is too large" {
		t.Fatalf("%+v %+v", r.Peers, s)
	}
	if len(r.Kernels) != 1 || r.Kernels[0].Kind != "cpu" {
		t.Fatal("a GPU kernel that is not installed is no problem", r.Kernels)
	}
	if r.Summary[1].Complete || r.Summary[1].Problem != "Not available" {
		t.Fatal("lost incomplete scope")
	}
	if r.Policies[0].Name != "test  file" || r.Policies[0].File != "test.json" || r.Policies[0].Problems[0] != "Missing image" {
		t.Fatal("untrusted fields were not cleaned")
	}
	b, err := json.Marshal(view)
	if err != nil || strings.Contains(string(b), "hidden-") {
		t.Fatal("unnecessary fields crossed the binding")
	}
}

func TestInvalidReportUsesMachineList(t *testing.T) {
	for _, report := range []string{
		`{`, `{"schema_version":1,"summary":[{"resource":"Machines","complete":true}],"machines":[]}`,
		`{"schema_version":2,"summary":[{"resource":"Machines","complete":false}],"machines":[]}`,
		`{"schema_version":2,"summary":[{"resource":"Machines","complete":true}]}`,
	} {
		view, _ := read(func(args ...string) result {
			replies := map[string]string{
				"version": `{"version":"unknown"}`,
				"report":  report,
				"ps":      `{"schema_version":1,"vms":[{"name":"fallback"}]}`,
				"doctor":  `{"schema_version":1,"ok":true,"findings":[]}`,
			}
			return result{stdout: []byte(replies[args[0]])}
		}, missing, nil)
		if view.Inventory != nil || view.InventoryError == "" || len(view.Machines) != 1 || view.Machines[0].Name != "fallback" || view.Doctor == nil {
			t.Fatal("missing fallback", view)
		}
	}
}

func TestIncompleteMachinesSayWhy(t *testing.T) {
	r := reply(object{"schema_version": 2, "summary": []object{{"resource": "Machines", "complete": false, "problem": "The daemon is not running"}}})
	if inv, _, _, problem := inventory(r); inv != nil || problem != "The daemon is not running" {
		t.Fatal(problem)
	}
}
