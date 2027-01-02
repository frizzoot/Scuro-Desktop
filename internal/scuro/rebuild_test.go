package scuro

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

const reviewed = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// portableImage is the reply about one image that the isolated builder can build
// again. change edits the image and its rebuild.
func portableImage(change func(image, rebuild object)) result {
	rebuild := object{"state": "rebuildable", "recipe": "workbench of Scuro", "review": reviewed, "snapshot": "20261227T000000Z",
		"changes": object{"kernel": object{"installed": "6.18.60", "new": "6.18.71", "changes": true}, "debian": "trixie", "packages": []string{"git"}, "packages_known": true,
			"builder": object{"vcpus": 2, "memory_mib": 2048, "vault_mib": 6144, "reads": []string{"deb.debian.org"}}}}
	image := object{"component": "images", "name": "workbench", "state": "outdated", "installed": "Release 2", "action": "rebuild", "ready": true, "rebuild": rebuild}
	if change != nil {
		change(image, rebuild)
	}
	old := 0
	if image["state"] == "outdated" {
		old = 1
	}
	raw, _ := json.Marshal(object{"schema_version": 1, "up_to_date": old == 0, "outdated": old, "items": []object{image}})
	return result{stdout: raw, exit: old * outdated}
}

func TestRebuildRunsOnlyWhatWasReviewed(t *testing.T) {
	var asked [][]string
	s, opened := buildSession(t, []string{portableUpgrade, hostLimits}, nil, func(args []string) result {
		asked = append(asked, args)
		if args[0] == "limits" {
			return result{stdout: limitsJSON(8, 8192, 2, 2048)}
		}
		return portableImage(nil)
	})
	r := s.PreviewRebuild("workbench", true)
	if r.Error != "" || !r.CanRun || r.Token == "" || r.KeyStatus != nil || len(r.Shortfall) != 0 || r.Image.Rebuild.Changes.Kernel.New != "6.18.71" {
		t.Fatalf("%+v", r)
	}
	if got := strings.Join(asked[0], " "); got != "upgrade -check -json -offline -image workbench -update-packages" {
		t.Errorf("asked %q", got)
	}
	want := "upgrade -image workbench -update-packages -review " + reviewed + " -y"
	if string(r.Command) != "scuro "+want {
		t.Errorf("command %q", r.Command)
	}
	if l := s.OpenRebuild("other"); l.Error == "" {
		t.Error("another token started a rebuild")
	}
	if l := s.OpenRebuild(r.Token); l.Error != "" {
		t.Fatalf("%+v", l)
	}
	if len(*opened) != 1 || !strings.HasSuffix(strings.Join((*opened)[0], " "), "scuro "+want) {
		t.Fatalf("opened %q", *opened)
	}
	// One review starts one terminal, also when it failed to open.
	if l := s.OpenRebuild(r.Token); l.Error == "" || len(*opened) != 1 {
		t.Errorf("%+v %q", l, *opened)
	}
	s.open = func([]string) error { return os.ErrPermission }
	r = s.PreviewRebuild("workbench", false)
	if l := s.OpenRebuild(r.Token); l.Error == "" || l.Command != "scuro upgrade -image workbench -review "+reviewed+" -y" {
		t.Errorf("%+v", l)
	}
	if l := s.OpenRebuild(r.Token); !strings.Contains(l.Error, "no longer current") {
		t.Errorf("%+v", l)
	}
	r = s.PreviewRebuild("workbench", false)
	s.mu.Lock()
	s.reset()
	s.target = &Target{Kind: kindHere, User: "dev", UID: 1000}
	s.mu.Unlock()
	if l := s.OpenRebuild(r.Token); !strings.Contains(l.Error, "no longer current") {
		t.Errorf("a review of another host: %+v", l)
	}
}

func TestRebuildThatCannotStart(t *testing.T) {
	blocked := func(_, rebuild object) { rebuild["state"], rebuild["problems"] = "blocked", []string{"Your key"} }
	for name, c := range map[string]struct {
		change func(image, rebuild object)
		used   uint64 // vCPUs of this host
		key    string
	}{
		"a vault is in use":    {change: func(image, _ object) { image["ready"], image["waits_for"] = false, []string{"web"} }},
		"nothing is outdated":  {change: func(image, _ object) { image["state"], image["action"], image["ready"] = "current", "none", false }},
		"Scuro stops":          {change: blocked, key: "ready"},
		"the key is not ready": {change: blocked, key: "untrusted"},
		"the host is full":     {used: 7},
	} {
		t.Run(name, func(t *testing.T) {
			s, opened := buildSession(t, []string{portableUpgrade, hostLimits, imageTrustLocal}, nil, func(args []string) result {
				switch args[0] {
				case "limits":
					return result{stdout: limitsJSON(8, 8192, c.used, 2048)}
				case "image":
					raw, _ := json.Marshal(object{"schema_version": 1, "name": "workbench", "state": c.key})
					return result{stdout: raw}
				}
				return portableImage(c.change)
			})
			r := s.PreviewRebuild("workbench", false)
			if r.Error != "" || r.CanRun || (len(r.Shortfall) > 0) != (c.used > 0) || (r.KeyStatus != nil) != (c.key == "untrusted") {
				t.Fatalf("%+v", r)
			}
			if l := s.OpenRebuild(r.Token); l.Error == "" {
				t.Error("the rebuild started")
			}
			l := s.OpenKeySetup(r.Token)
			if (l.Error == "") != (c.key == "untrusted") || l.Error == "" && !slices.Contains((*opened)[0], "trust-local") {
				t.Errorf("%+v %q", l, *opened)
			}
		})
	}
}

func TestRebuildWaitsForTheServices(t *testing.T) {
	s, _ := buildSession(t, []string{portableUpgrade}, nil, func([]string) result {
		r := portableImage(nil)
		r.stdout = []byte(strings.Replace(strings.Replace(string(r.stdout), `"items":[`, `"items":[{"component":"programs","name":"router","state":"outdated"},`, 1), `"outdated":1`, `"outdated":2`, 1))
		return r
	})
	if r := s.PreviewRebuild("workbench", false); r.Error != "" || !r.OldServices || r.CanRun {
		t.Errorf("%+v", r)
	}
}

func TestRebuildRefusesOtherReplies(t *testing.T) {
	for name, c := range map[string]struct {
		change func(image, rebuild object)
		says   string
	}{
		"no rebuild":        {func(image, _ object) { delete(image, "rebuild") }, "cannot build the image workbench again"},
		"a new state":       {func(_, rebuild object) { rebuild["state"] = "later" }, "cannot build the image workbench again"},
		"no changes":        {func(_, rebuild object) { delete(rebuild, "changes") }, "cannot build the image workbench again"},
		"another digest":    {func(_, rebuild object) { rebuild["review"] = "-y" }, "cannot build the image workbench again"},
		"another image":     {func(image, _ object) { image["name"] = "debian" }, incompatible},
		"another component": {func(image, _ object) { image["component"] = "machines" }, incompatible},
	} {
		s, _ := buildSession(t, []string{portableUpgrade}, nil, func([]string) result { return portableImage(c.change) })
		if r := s.PreviewRebuild("workbench", false); !strings.Contains(r.Error, c.says) || r.Token != "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	s, _ := buildSession(t, []string{portableUpgrade}, nil, func(args []string) result {
		if args[len(args)-1] != "workbench" {
			t.Errorf("asked %q", args)
		}
		return result{exit: 1, stderr: "Error: there is no image workbench on this host\n"}
	})
	if r := s.PreviewRebuild("workbench", false); !strings.Contains(r.Error, "there is no image workbench") {
		t.Errorf("%+v", r)
	}
	for _, name := range []string{"", "-y", "a b"} {
		if r := s.PreviewRebuild(name, false); r.Error == "" {
			t.Errorf("%q: %+v", name, r)
		}
	}
	s.features = nil
	if r := s.PreviewRebuild("workbench", false); !strings.Contains(r.Error, "Update Scuro") {
		t.Errorf("%+v", r)
	}
}
