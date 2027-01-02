package scuro

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func buildSession(t *testing.T, features []string, limits *Limits, handler func(args []string) result) (*Session, *[][]string) {
	t.Helper()
	s, _ := local(t)
	s.target = &Target{Kind: kindHere, User: "dev", UID: 1000}
	s.features = features
	s.limits = limits
	s.temp = t.TempDir()
	var opened [][]string
	s.open = func(argv []string) error {
		opened = append(opened, append([]string(nil), argv...))
		return nil
	}
	s.exec = func(_ context.Context, _ time.Duration, argv []string) result {
		return handler(argv[1:])
	}
	return s, &opened
}

func previewJSON(name string, trusted, available bool, vcpus, mem int) []byte {
	raw, _ := json.Marshal(map[string]any{
		"schema_version":        1,
		"name":                  name,
		"backend":               "builder",
		"backend_available":     available,
		"architecture":          "amd64",
		"install":               true,
		"release":               "trixie",
		"snapshot":              "20261227T000000Z",
		"source_date_epoch":     1798329600,
		"packages":              []string{"ca-certificates", "curl", "git"},
		"kernel":                map[string]any{"kind": "cpu", "version": "6.18.71-scuro-cpu", "release": 3, "architecture": "amd64", "sha256": strings.Repeat("a", 64), "erofs_zip": []string{"lz4"}},
		"compression":           "lz4",
		"compression_requested": "lz4",
		"signing":               map[string]any{"key_present": trusted, "trusted_for_name": trusted, "signer_id": strings.Repeat("b", 64), "enroll_hint": "scuro image key-status -name " + name},
		"workload":              map[string]any{"argv": []string{"/usr/bin/sleep", "infinity"}, "uid": 1000, "gid": 1000, "login_home": "/scratch"},
		"policy_preview":        map[string]any{"action": "template", "path": "/usr/share/scuro/images/" + name + "/policy.json"},
		"builder_source":        "https://snapshot.debian.org/archive/debian/20261227T000000Z/",
		"builder_policy": map[string]any{
			"resources": map[string]any{"vcpus": vcpus, "memory_mib": mem, "vault_mib": 6144},
			"network": map[string]any{"egress": []map[string]any{
				{"host": "deb.debian.org", "ports": []int{443}, "access": "read_only"},
				{"host": "snapshot.debian.org", "ports": []int{443}, "access": "read_only"},
			}},
		},
		"warnings": []string{},
	})
	return raw
}

// A Debian release without security updates, and an older Scuro, name only the main archive.
func TestBuildPreviewSecurityArchive(t *testing.T) {
	const main = "https://snapshot.debian.org/archive/debian/20261227T000000Z/"
	const security = "https://snapshot.debian.org/archive/debian-security/20261227T000000Z/"
	source := ""
	s, _ := buildSession(t, []string{imageBuildJSON, imageBuildBuilder}, nil, func([]string) result {
		var plan map[string]any
		if err := json.Unmarshal(previewJSON("workbench", true, true, 2, 2048), &plan); err != nil {
			t.Fatal(err)
		}
		if source != "" {
			plan["builder_security_source"] = source
		}
		raw, _ := json.Marshal(plan)
		return result{stdout: raw}
	})
	without := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if without.Error != "" || without.BuilderSource != main || without.BuilderSecurity != "" {
		t.Errorf("without a security archive: %+v", without)
	}
	source = security
	with := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if with.Error != "" || with.BuilderSource != main || with.BuilderSecurity != security {
		t.Errorf("with a security archive: %+v", with)
	}
}

func TestBuildRequiresCapability(t *testing.T) {
	s, _ := buildSession(t, nil, nil, func([]string) result {
		t.Fatal("should not call CLI without image.build.json")
		return result{}
	})
	if r := s.BuildRecipes(); r.Error == "" {
		t.Fatal("expected capability error from BuildRecipes")
	}
	if r := s.OpenSpecFile(filepath.Join(t.TempDir(), "spec.json")); r.Error == "" {
		t.Fatal("expected capability error from OpenSpecFile")
	}
	if r := s.PreviewBuild(BuildRequest{Recipe: "workbench"}); r.Error == "" {
		t.Fatal("expected capability error from PreviewBuild")
	}
}

func limitsJSON(vcpuLimit, memLimit, vcpuUsed, memUsed uint64) []byte {
	raw, _ := json.Marshal(map[string]any{
		"schema_version":       1,
		"vcpu_limit":           vcpuLimit,
		"memory_mib_limit":     memLimit,
		"vcpus_allocated":      vcpuUsed,
		"memory_mib_allocated": memUsed,
		"vms":                  1,
	})
	return raw
}

func TestBuildPreviewAndTerminalLaunch(t *testing.T) {
	features := []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal, hostLimits}
	s, opened := buildSession(t, features, nil, func(args []string) result {
		switch {
		case len(args) >= 2 && args[0] == "build" && args[1] == "-dry-run":
			return result{stdout: previewJSON("workbench", true, true, 2, 2048)}
		case len(args) >= 2 && args[0] == "limits" && args[1] == "show":
			return result{stdout: limitsJSON(8, 8192, 2, 2048)}
		}
		t.Fatalf("unexpected CLI args: %v", args)
		return result{}
	})

	p := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if p.Error != "" || !p.CanRun || p.Token == "" || len(p.Shortfall) != 0 || p.BuilderVM == nil || len(p.BuilderVM.Egress) != 2 {
		t.Fatalf("unexpected build preview: %+v", p)
	}
	if !strings.Contains(string(p.Command), "-backend builder") || !strings.Contains(string(p.Command), "-policy-from /usr/share/scuro/images/workbench/policy.json") {
		t.Fatalf("expected pinned backend and template policy-from in command, got %q", p.Command)
	}
	if l := s.OpenBuild(p.Token); l.Error != "" {
		t.Fatalf("OpenBuild failed: %+v", l)
	}
	if len(*opened) != 1 || !slices.Contains((*opened)[0], "-backend") || !slices.Contains((*opened)[0], "builder") || !slices.Contains((*opened)[0], "-policy-from") || !slices.Contains((*opened)[0], "workbench") {
		t.Fatalf("unexpected terminal launch args: %v", *opened)
	}
	// Single-use token: second OpenBuild with same token must be refused.
	if l := s.OpenBuild(p.Token); l.Error == "" {
		t.Fatal("second OpenBuild with same token should be refused")
	}
}

// The plan on the screen is the one of the command that runs. So it has the same
// options, and a plan that changed in the meantime needs another review.
func TestBuildRunsTheReviewedPlan(t *testing.T) {
	_, example := readExample(t, "build-preview-yes")
	var plan map[string]any
	if err := json.Unmarshal(example.stdout, &plan); err != nil {
		t.Fatal(err)
	}
	plan["signing"] = map[string]any{"key_present": true, "trusted_for_name": true}
	answer := reply(plan)
	var asked []string
	features := []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal, execTerminal}
	s, opened := buildSession(t, features, nil, func(args []string) result {
		asked = append(asked, strings.Join(args, " "))
		return answer
	})
	p := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if p.Error != "" || !p.CanRun || p.Policy.Action != "write" || p.Policy.Rules == nil || !p.Policy.Rules.HostExec || len(p.Policy.Rules.Egress) != 0 {
		t.Fatalf("%+v", p)
	}
	if l := s.OpenBuild(p.Token); l.Error != "" || len(*opened) != 1 {
		t.Fatalf("%+v %q", l, *opened)
	}
	want := []string{"build -dry-run -json -y workbench", "build -dry-run -json -y -backend builder workbench"}
	if !slices.Equal(asked, want) {
		t.Errorf("asked %q", asked)
	}
	if run := strings.Join((*opened)[0], " "); !strings.Contains(run, "build -y -backend builder workbench") || p.Command != "scuro build -y -backend builder workbench" {
		t.Errorf("opened %q, shown %q", run, p.Command)
	}

	p = s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	network := plan["policy_preview"].(map[string]any)["policy"].(map[string]any)["network"].(map[string]any)
	network["egress"] = []any{map[string]any{"host": "example.com", "ports": []int{443}}}
	answer = reply(plan)
	if l := s.OpenBuild(p.Token); !strings.Contains(l.Error, "changed after the review") || len(*opened) != 1 {
		t.Fatalf("another policy: %+v %q", l, *opened)
	}
	p = s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if len(p.Policy.Rules.Egress) != 1 {
		t.Errorf("%+v", p.Policy.Rules)
	}
	answer = fail("The recipe is gone")
	if l := s.OpenBuild(p.Token); !strings.Contains(l.Error, "The recipe is gone") || len(*opened) != 1 {
		t.Fatalf("no plan: %+v %q", l, *opened)
	}
}

// Scuro v0.1.0-alpha.4 does not take the policy of a recipe by itself.
func TestBuildRecipePolicyOfOlderScuro(t *testing.T) {
	const template = "/usr/share/scuro/images/workbench/policy.json"
	var asked []string
	s, opened := buildSession(t, []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal}, nil, func(args []string) result {
		asked = append(asked, strings.Join(args, " "))
		var plan map[string]any
		if err := json.Unmarshal(previewJSON("workbench", true, true, 2, 2048), &plan); err != nil {
			t.Fatal(err)
		}
		policy := map[string]any{"resources": map[string]any{"vcpus": 2, "memory_mib": 1024}, "network": map[string]any{}}
		switch {
		case !slices.Contains(args, "-y"):
			plan["policy_preview"] = map[string]any{"action": "template", "path": template}
		case slices.Contains(args, "-policy-from"):
			policy["network"] = map[string]any{"host_exec": true}
			fallthrough
		default:
			plan["policy_preview"] = map[string]any{"action": "write", "path": "/home/dev/.config/scuro/policies/workbench.json", "policy": policy}
		}
		return reply(plan)
	})
	p := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if p.Error != "" || p.Policy.Rules == nil || !p.Policy.Rules.HostExec {
		t.Fatalf("%+v", p)
	}
	if l := s.OpenBuild(p.Token); l.Error != "" || len(*opened) != 1 || !strings.Contains(strings.Join((*opened)[0], " "), "build -y -policy-from "+template+" -backend builder workbench") {
		t.Fatalf("%+v %q", l, *opened)
	}
	if want := []string{"build -dry-run -json workbench", "build -dry-run -json -y -policy-from " + template + " workbench",
		"build -dry-run -json -y -policy-from " + template + " -backend builder workbench"}; !slices.Equal(asked, want) {
		t.Errorf("asked %q", asked)
	}
	asked = nil
	if p := s.PreviewBuild(BuildRequest{Recipe: "workbench", NoPolicy: true}); p.Error != "" || !slices.Equal(asked, []string{"build -dry-run -json -y -no-policy workbench"}) {
		t.Errorf("without a policy: %+v %q", p, asked)
	}
}

// The recipe of an image of the user's own is saved only on request, and the review shows
// what Scuro says about it.
func TestBuildSavesTheRecipe(t *testing.T) {
	var asked []string
	features := []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal, execTerminal}
	answer := func(args []string) result {
		asked = append(asked, strings.Join(args, " "))
		if args[1] == "-list" {
			return reply(map[string]any{"schema_version": 1, "recipes": []any{}})
		}
		var plan map[string]any
		if err := json.Unmarshal(previewJSON("mytool", true, true, 2, 2048), &plan); err != nil {
			t.Fatal(err)
		}
		plan["saves_recipe"] = slices.Contains(args, "-remember")
		return reply(plan)
	}
	s, _ := buildSession(t, features, nil, answer)
	if r := s.BuildRecipes(); r.Error != "" || r.CanSave {
		t.Errorf("%+v", r)
	}
	if p := s.PreviewBuild(BuildRequest{Recipe: "workbench", Save: true}); !strings.Contains(p.Error, "cannot save a recipe") {
		t.Errorf("%+v", p)
	}
	s, opened := buildSession(t, append(features, imageRecipe), nil, answer)
	if r := s.BuildRecipes(); r.Error != "" || !r.CanSave {
		t.Errorf("%+v", r)
	}
	asked = nil
	for _, save := range []bool{false, true} {
		p := s.PreviewBuild(BuildRequest{Recipe: "workbench", Save: save})
		if p.Error != "" || p.SavesRecipe == nil || *p.SavesRecipe != save {
			t.Fatalf("%v: %+v", save, p)
		}
		if l := s.OpenBuild(p.Token); l.Error != "" {
			t.Fatalf("%v: %+v", save, l)
		}
	}
	for i, command := range append(asked, strings.Join((*opened)[0], " "), strings.Join((*opened)[1], " ")) {
		if want := i == 2 || i == 3 || i == 5; strings.Contains(command, " -remember") != want {
			t.Errorf("%d: %q", i, command)
		}
	}
}

// An image with programs for ARM needs a host and a kernel that can run them.
func TestBuildForARM(t *testing.T) {
	var asked []string
	features := []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal, execTerminal}
	kernel := []string{"arm64"}
	answer := func(args []string) result {
		asked = append(asked, strings.Join(args, " "))
		if args[1] == "-list" {
			return reply(map[string]any{"schema_version": 1, "recipes": []any{}})
		}
		var plan map[string]any
		if err := json.Unmarshal(previewJSON("workbench", true, true, 2, 2048), &plan); err != nil {
			t.Fatal(err)
		}
		plan["programs"], plan["kernel"].(map[string]any)["programs"] = "amd64", kernel
		if slices.Contains(args, "-arch") {
			plan["name"], plan["programs"] = "workbench-arm64", "arm64"
			if len(kernel) == 0 {
				plan["warnings"] = []string{"signed cpu kernel: it cannot run programs for arm64"}
			}
		}
		return reply(plan)
	}
	s, _ := buildSession(t, features, nil, answer)
	if r := s.BuildRecipes(); r.Error != "" || r.CanARM {
		t.Errorf("%+v", r)
	}
	if p := s.PreviewBuild(BuildRequest{Recipe: "workbench", ARM: true}); !strings.Contains(p.Error, "cannot build an image with programs for ARM") {
		t.Errorf("%+v", p)
	}
	s, opened := buildSession(t, append(features, userspaceARM), nil, answer)
	if r := s.BuildRecipes(); r.Error != "" || !r.CanARM {
		t.Errorf("%+v", r)
	}
	if p := s.PreviewBuild(BuildRequest{Recipe: "workbench"}); p.Error != "" || p.Programs != "" || !p.CanRun || strings.Contains(asked[len(asked)-1], "-arch") {
		t.Errorf("%q: %+v", asked, p)
	}
	p := s.PreviewBuild(BuildRequest{Recipe: "workbench", ARM: true})
	if p.Error != "" || p.Name != "workbench-arm64" || p.Programs != "arm64" || !p.CanRun {
		t.Fatalf("%+v", p)
	}
	if l := s.OpenBuild(p.Token); l.Error != "" || !strings.Contains(strings.Join((*opened)[0], " "), "build -y -arch arm64 -backend builder workbench") {
		t.Errorf("%+v %q", l, *opened)
	}
	kernel = []string{}
	if p = s.PreviewBuild(BuildRequest{Recipe: "workbench", ARM: true}); p.CanRun || !strings.Contains(string(p.KernelProblem), "cannot run programs for arm64") || len(p.Warnings) != 0 {
		t.Errorf("a kernel without translation: %+v", p)
	}
	if p = s.PreviewBuild(BuildRequest{Recipe: "workbench"}); !p.CanRun {
		t.Errorf("the programs of the host need no translation: %+v", p)
	}
}

func TestDescribeImage(t *testing.T) {
	for _, c := range []struct {
		image Image
		ssh   string
		ends  bool
	}{
		{Image{Name: "workbench"}, noSSH, false},
		{Image{Name: "workbench-arm64", Programs: "arm64"}, noSSH, false},
		{Image{Name: "base-arm64", Programs: "arm64"}, noSSH, true},
		{Image{Name: "workbench-arm64"}, maybeSSH, false},
		{Image{Name: "mytool-arm64", Programs: "arm64"}, maybeSSH, false},
		{Image{Name: "workbench", Boot: "disk"}, maybeSSH, false},
	} {
		got := c.image
		if got.describe(); got.SSH != c.ssh || got.Ends != c.ends {
			t.Errorf("%+v", got)
		}
	}
}

// A spec file stays only for a build that can read it.
func TestBuildRemovesUnusedSpec(t *testing.T) {
	if onWindows {
		t.Skip("the paths of the host are not paths here")
	}
	answer := result{stdout: previewJSON("mytool", true, true, 2, 2048)}
	s, _ := buildSession(t, []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal}, nil, func([]string) result { return answer })
	path := filepath.Join(t.TempDir(), "my.spec.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"name":"mytool","kernel":"cpu"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	left := func() int {
		files, _ := filepath.Glob(filepath.Join(s.temp, "spec-*.json"))
		return len(files)
	}
	review := func() BuildPreview {
		t.Helper()
		p := s.PreviewBuild(BuildRequest{SpecRef: s.OpenSpecFile(path).Ref})
		if p.Error != "" || left() != 0 {
			t.Fatalf("%+v, %d files", p, left())
		}
		return p
	}
	p := review()
	answer = fail("No space left")
	if l := s.OpenBuild(p.Token); l.Error == "" || left() != 0 {
		t.Errorf("a build that is not possible: %+v, %d files", l, left())
	}
	answer = result{stdout: previewJSON("mytool", true, true, 2, 2048)}
	p = review()
	s.open = func([]string) error { return os.ErrPermission }
	if l := s.OpenBuild(p.Token); l.Command == "" || left() != 1 {
		t.Errorf("the command on the screen needs the file: %+v, %d files", l, left())
	}
}

func TestBuildKeySetupAndShortfallBlockLaunch(t *testing.T) {
	features := []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal, hostLimits}
	keyState := "untrusted"
	s, opened := buildSession(t, features, nil, func(args []string) result {
		switch {
		case args[0] == "build":
			return result{stdout: previewJSON("workbench", false, true, 2, 2048)}
		case args[0] == "limits" && args[1] == "show":
			return result{stdout: limitsJSON(4, 4096, 3, 3072)}
		case args[0] == "image" && args[1] == "key-status":
			raw, _ := json.Marshal(map[string]any{
				"schema_version": 1,
				"name":           "workbench",
				"state":          keyState,
				"action":         "Review a host-wide grant for workbench",
				"next_command":   "scuro image trust-local -scope workbench",
			})
			return result{stdout: raw}
		}
		t.Fatalf("unexpected CLI args: %v", args)
		return result{}
	})

	p := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if p.Error != "" || p.CanRun || len(p.Shortfall) != 2 || p.KeyStatus == nil || !p.KeyStatus.CanOpen {
		t.Fatalf("expected shortfall and untrusted key to block build: %+v", p)
	}
	if l := s.OpenBuild(p.Token); l.Error == "" {
		t.Fatal("OpenBuild must refuse when CanRun is false")
	}
	if l := s.OpenKeySetup(p.Token); l.Error != "" {
		t.Fatalf("OpenKeySetup failed: %+v", l)
	}
	if len(*opened) != 1 || !slices.Contains((*opened)[0], "trust-local") || !slices.Contains((*opened)[0], "workbench") {
		t.Fatalf("unexpected key setup launch: %v", *opened)
	}

	// Conflict state cannot be opened automatically.
	keyState = "conflict"
	p2 := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if p2.KeyStatus == nil || p2.KeyStatus.CanOpen {
		t.Fatalf("conflict state should not allow automatic OpenKeySetup: %+v", p2.KeyStatus)
	}
	if l := s.OpenKeySetup(p2.Token); l.Error == "" {
		t.Fatal("OpenKeySetup should fail for conflict state")
	}
}

func TestBuildCustomSpecFileBytesPinned(t *testing.T) {
	features := []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal}
	var seenSpecBytes []byte
	linuxToHost := map[string]string{}
	s, opened := buildSession(t, features, nil, nil)
	if onWindows {
		s.wsl = true
		s.target.Kind, s.target.Distribution = kindWSL, "Ubuntu"
	}
	resolveLocal := func(p string) string {
		if orig, ok := linuxToHost[p]; ok {
			return orig
		}
		for mapped, orig := range linuxToHost {
			if rest, ok := strings.CutPrefix(p, mapped+"/"); ok {
				return filepath.Join(orig, filepath.FromSlash(rest))
			}
		}
		return p
	}
	s.exec = func(_ context.Context, _ time.Duration, argv []string) result {
		if idx := slices.Index(argv, "wslpath"); idx >= 0 {
			winPath := argv[len(argv)-1]
			mapped := "/mnt/test/" + filepath.Base(winPath)
			linuxToHost[mapped] = filepath.FromSlash(winPath)
			return result{stdout: []byte(mapped + "\n")}
		}
		if idx := slices.Index(argv, "-spec"); idx >= 0 && idx+1 < len(argv) {
			data, err := os.ReadFile(resolveLocal(argv[idx+1]))
			if err != nil {
				t.Fatalf("read shared spec: %v", err)
			}
			seenSpecBytes = data
		}
		return result{stdout: previewJSON("mytool", true, true, 2, 2048)}
	}

	specPath := filepath.Join(t.TempDir(), "my.spec.json")
	orig := `{"version":1,"name":"mytool","kernel":"cpu","packages":["jq"]}`
	if err := os.WriteFile(specPath, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	sf := s.OpenSpecFile(specPath)
	if sf.Error != "" || sf.Ref == "" {
		t.Fatalf("OpenSpecFile: %+v", sf)
	}
	// Mutate original file on disk after picking — Desktop must use its pinned bytes.
	if err := os.WriteFile(specPath, []byte(`{"version":1,"name":"evil","packages":["evil"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p := s.PreviewBuild(BuildRequest{SpecRef: sf.Ref, Name: "mytool", NoPolicy: true})
	if p.Error != "" || !p.CanRun || string(seenSpecBytes) != orig {
		t.Fatalf("preview did not use pinned spec bytes: err=%q bytes=%q", p.Error, string(seenSpecBytes))
	}
	if l := s.OpenBuild(p.Token); l.Error != "" {
		t.Fatalf("OpenBuild failed: %+v", l)
	}
	if len(*opened) != 1 {
		t.Fatalf("expected 1 terminal launch, got %v", *opened)
	}
	idx := slices.Index((*opened)[0], "-spec")
	if idx < 0 || idx+1 >= len((*opened)[0]) {
		t.Fatalf("missing -spec in launched args: %v", (*opened)[0])
	}
	launchedBytes, err := os.ReadFile(resolveLocal((*opened)[0][idx+1]))
	if err != nil || string(launchedBytes) != orig {
		t.Fatalf("launched spec mismatch: err=%v got=%q", err, string(launchedBytes))
	}
}

func TestBuildOpenBuildSingleLaunchAndReplacement(t *testing.T) {
	features := []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal}
	s, _ := buildSession(t, features, nil, func(args []string) result {
		if args[0] == "build" {
			return result{stdout: previewJSON("workbench", true, true, 2, 2048)}
		}
		t.Fatalf("unexpected CLI args: %v", args)
		return result{}
	})

	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var launches int
	var failOpen bool
	s.open = func(argv []string) error {
		launches++
		started <- struct{}{}
		<-release
		if failOpen {
			return os.ErrPermission
		}
		return nil
	}

	p1 := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if !p1.CanRun || p1.Token == "" {
		t.Fatalf("p1: %+v", p1)
	}

	// Two overlapping OpenBuild calls with the same token must launch only once.
	res1 := make(chan Launch, 1)
	go func() { res1 <- s.OpenBuild(p1.Token) }()
	<-started

	r2 := s.OpenBuild(p1.Token)
	if r2.Error == "" {
		t.Fatal("overlapping OpenBuild with same token succeeded")
	}

	// A new PreviewBuild while the first launch is in flight gets a fresh token
	// and must not be cleared when the first OpenBuild finishes.
	p2 := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if p2.Token == "" || p2.Token == p1.Token {
		t.Fatalf("expected distinct token for replacement review: %q vs %q", p1.Token, p2.Token)
	}
	close(release)
	if r1 := <-res1; r1.Error != "" {
		t.Fatalf("first launch failed: %+v", r1)
	}
	if launches != 1 {
		t.Fatalf("expected exactly 1 terminal launch, got %d", launches)
	}

	// Launch failure still consumes the review token; deliberate retry requires a new preview.
	release = make(chan struct{})
	close(release)
	failOpen = true
	if r := s.OpenBuild(p2.Token); r.Error == "" {
		t.Fatal("expected OpenBuild error when terminal fails")
	}
	failOpen = false
	if r := s.OpenBuild(p2.Token); r.Error == "" {
		t.Fatal("failed launch must require a new review before retrying")
	}
	p3 := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if r := s.OpenBuild(p3.Token); r.Error != "" {
		t.Fatalf("fresh review retry failed: %+v", r)
	}
}

func TestBuildPreviewRefreshesHostLimits(t *testing.T) {
	features := []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal, hostLimits}
	var limitsCalls int
	var limitsReply result
	vcpusReq, memReq := 8, 2048
	s, _ := buildSession(t, features, &Limits{VCPULimit: 24, MemoryMiBLimit: 32768}, func(args []string) result {
		switch args[0] {
		case "build":
			return result{stdout: previewJSON("workbench", true, true, vcpusReq, memReq)}
		case "limits":
			limitsCalls++
			return limitsReply
		}
		t.Fatalf("unexpected CLI args: %v", args)
		return result{}
	})

	// Flat limits reply overrides stale cached s.limits (24 vCPUs) and blocks 6+8 > 12.
	limitsReply = result{stdout: limitsJSON(12, 16384, 6, 6144)}
	p := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if limitsCalls != 1 || p.CanRun || len(p.Shortfall) != 1 || !strings.Contains(string(p.Shortfall[0]), "vCPU") {
		t.Fatalf("expected vCPU shortfall from fresh limits: calls=%d %+v", limitsCalls, p)
	}

	// Memory-only shortfall.
	vcpusReq, memReq = 2, 12000
	p = s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if limitsCalls != 2 || p.CanRun || len(p.Shortfall) != 1 || !strings.Contains(string(p.Shortfall[0]), "memory") {
		t.Fatalf("expected memory-only shortfall: %+v", p)
	}

	// Exact fit succeeds.
	vcpusReq, memReq = 6, 10240
	p = s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if !p.CanRun || len(p.Shortfall) != 0 {
		t.Fatalf("expected exact fit to succeed: %+v", p)
	}

	// Explicitly unlimited (0, 0) succeeds with no warning.
	limitsReply = result{stdout: limitsJSON(0, 0, 6, 6144)}
	p = s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if !p.CanRun || len(p.Shortfall) != 0 || len(p.Warnings) != 0 {
		t.Fatalf("expected unlimited host to succeed cleanly: %+v", p)
	}

	// Malformed limits response surfaces a warning instead of silently passing as unlimited.
	limitsReply = result{stdout: []byte(`{"schema_version":1,"vcpu_limit":12}`)}
	p = s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if len(p.Warnings) == 0 {
		t.Fatalf("expected warning on malformed limits response: %+v", p)
	}

	// Older host without host.limits capability makes no limits call.
	prevCalls := limitsCalls
	s.features = []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal}
	p = s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if limitsCalls != prevCalls || !p.CanRun {
		t.Fatalf("older host should skip limits show: calls=%d->%d %+v", prevCalls, limitsCalls, p)
	}
}

func TestBuildPreviewPromotesMissingKernel(t *testing.T) {
	features := []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal}
	raw, _ := json.Marshal(map[string]any{
		"schema_version": 1, "name": "workbench", "backend": "builder", "backend_available": true,
		"architecture": "amd64", "release": "trixie", "packages": []string{"git"},
		"kernel":         map[string]any{"kind": "cpu", "sha256": ""},
		"signing":        map[string]any{"key_present": true, "trusted_for_name": true},
		"workload":       map[string]any{"uid": 1000, "gid": 1000},
		"policy_preview": map[string]any{"action": "none"},
		"warnings":       []string{"no installed cpu kernel found; run scuro upgrade", "another note"},
	})
	s, _ := buildSession(t, features, nil, func([]string) result { return result{stdout: raw} })
	p := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if p.CanRun || p.KernelProblem == "" || !strings.Contains(string(p.KernelProblem), "kernel") {
		t.Fatalf("expected promoted KernelProblem and CanRun=false: %+v", p)
	}
	if len(p.Warnings) != 1 || string(p.Warnings[0]) != "another note" {
		t.Fatalf("kernel warning should not be duplicated in Warnings: %+v", p.Warnings)
	}
}

func TestBuildBackendArgs(t *testing.T) {
	features := []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal}
	for _, tc := range []struct {
		name        string
		backend     string
		wantFlag    bool
		wantBackend string
	}{
		{name: "workbench", backend: "builder", wantFlag: true, wantBackend: "builder"},
		{name: "workbench", backend: "mkosi", wantFlag: true, wantBackend: "mkosi"},
		{name: "debian", backend: "debootstrap", wantFlag: false},
	} {
		t.Run(tc.backend, func(t *testing.T) {
			raw, _ := json.Marshal(map[string]any{
				"schema_version": 1, "name": tc.name, "backend": tc.backend, "backend_available": true,
				"architecture": "amd64", "release": "trixie", "packages": []string{"git"},
				"kernel":         map[string]any{"kind": "cpu", "version": "6.18.71-scuro-cpu", "release": 3, "sha256": strings.Repeat("a", 64)},
				"signing":        map[string]any{"key_present": true, "trusted_for_name": true},
				"workload":       map[string]any{"uid": 1000, "gid": 1000},
				"policy_preview": map[string]any{"action": "none"},
				"warnings":       []string{},
			})
			s, opened := buildSession(t, features, nil, func([]string) result { return result{stdout: raw} })
			p := s.PreviewBuild(BuildRequest{Recipe: tc.name, NoPolicy: true})
			if p.Error != "" || !p.CanRun {
				t.Fatalf("preview: %+v", p)
			}
			hasCmdFlag := strings.Contains(string(p.Command), "-backend "+tc.wantBackend)
			if tc.wantFlag && !hasCmdFlag {
				t.Fatalf("expected -backend %s in command, got %q", tc.wantBackend, p.Command)
			}
			if !tc.wantFlag && strings.Contains(string(p.Command), "-backend") {
				t.Fatalf("unexpected -backend in command for %s: %q", tc.backend, p.Command)
			}
			if l := s.OpenBuild(p.Token); l.Error != "" {
				t.Fatalf("OpenBuild: %+v", l)
			}
			if len(*opened) != 1 {
				t.Fatalf("expected 1 launch, got %v", *opened)
			}
			launched := (*opened)[0]
			idx := slices.Index(launched, "-backend")
			if tc.wantFlag {
				if idx < 0 || idx+1 >= len(launched) || launched[idx+1] != tc.wantBackend {
					t.Fatalf("expected -backend %s in launched args, got %v", tc.wantBackend, launched)
				}
			} else if idx >= 0 {
				t.Fatalf("unexpected -backend flag for %s in launched args: %v", tc.backend, launched)
			}
		})
	}
}
