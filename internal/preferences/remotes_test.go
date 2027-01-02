package preferences

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRemotesFile(t *testing.T) {
	f := RemotesFile(filepath.Join(t.TempDir(), "new", "hosts.json"))
	if hosts, err := f.Load(); len(hosts) != 0 || err != nil {
		t.Fatal(hosts, err)
	}
	want := []Remote{
		{Name: "Workstation é", Address: "192.0.2.7", Port: 22, User: "dev", UID: 1000, HostKey: "ssh-ed25519 AAAA"},
		{Name: "Pi", Address: "2001:db8::7", Port: 2222, User: "dev", UID: 1001, HostKey: "ssh-ed25519 AAAA", Identity: `C:\\Users\\dev\\key`},
	}
	if err := f.Save(want); err != nil {
		t.Fatal(err)
	}
	if hosts, err := f.Load(); err != nil || !reflect.DeepEqual(hosts, want) {
		t.Fatal(hosts, err)
	}
	for _, bad := range []string{"", "{", `{"version":2,"hosts":[]}`, `{"version":1,"hosts":{}}`} {
		if err := os.WriteFile(string(f), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if hosts, err := f.Load(); hosts != nil || err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// The selection of a remote host has its own version, so that an earlier Desktop
// does not use it.
func TestRemoteSelection(t *testing.T) {
	f := File(filepath.Join(t.TempDir(), "host.json"))
	want := Host{Remote: "Pi", User: "dev", UID: 1000}
	if err := f.Save(want); err != nil {
		t.Fatal(err)
	}
	if h, err := f.Load(); err != nil || *h != want {
		t.Fatal(h, err)
	}
	for _, bad := range []string{
		`{"version":1,"remote":"Pi","user":"dev","uid":1}`,
		`{"version":2,"distribution":"Ubuntu","user":"dev","uid":1}`,
		`{"version":2,"remote":"Pi","distribution":"Ubuntu","user":"dev","uid":1}`,
		`{"version":1,"remote":"Pi","distribution":"Ubuntu","user":"dev","uid":1}`,
	} {
		if err := os.WriteFile(string(f), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if h, err := f.Load(); h != nil || err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
