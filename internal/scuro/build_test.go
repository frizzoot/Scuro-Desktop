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
	s.target = &Target{User: "dev", UID: 1000}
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

func TestBuildPreviewAndTerminalLaunch(t *testing.T) {
	features := []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal}
	s, opened := buildSession(t, features, &Limits{VCPULimit: 8, MemoryMiBLimit: 8192, VCPUsAllocated: 2, MemoryMiBAllocated: 2048}, func(args []string) result {
		if len(args) >= 2 && args[0] == "build" && args[1] == "-dry-run" {
			return result{stdout: previewJSON("workbench", true, true, 2, 2048)}
		}
		t.Fatalf("unexpected CLI args: %v", args)
		return result{}
	})

	p := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if p.Error != "" || !p.CanRun || p.Token == "" || len(p.Shortfall) != 0 || p.BuilderVM == nil || len(p.BuilderVM.Egress) != 2 {
		t.Fatalf("unexpected build preview: %+v", p)
	}
	if !strings.Contains(string(p.Command), "-policy-from /usr/share/scuro/images/workbench/policy.json") {
		t.Fatalf("expected template policy-from in command, got %q", p.Command)
	}
	if l := s.OpenBuild(p.Token); l.Error != "" {
		t.Fatalf("OpenBuild failed: %+v", l)
	}
	if len(*opened) != 1 || !slices.Contains((*opened)[0], "-policy-from") || !slices.Contains((*opened)[0], "workbench") {
		t.Fatalf("unexpected terminal launch args: %v", *opened)
	}
	// Single-use token: second OpenBuild with same token must be refused.
	if l := s.OpenBuild(p.Token); l.Error == "" {
		t.Fatal("second OpenBuild with same token should be refused")
	}
}

func TestBuildKeySetupAndShortfallBlockLaunch(t *testing.T) {
	features := []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal}
	keyState := "untrusted"
	s, opened := buildSession(t, features, &Limits{VCPULimit: 4, MemoryMiBLimit: 4096, VCPUsAllocated: 3, MemoryMiBAllocated: 3072}, func(args []string) result {
		switch {
		case args[0] == "build":
			return result{stdout: previewJSON("workbench", false, true, 2, 2048)}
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
		s.target.Distribution = "Ubuntu"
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
