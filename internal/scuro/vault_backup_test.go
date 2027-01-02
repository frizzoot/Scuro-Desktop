package scuro

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

func pickVaultFiles(t *testing.T, s *Session, ref, key, archive string) VaultJob {
	t.Helper()
	job := s.PrepareVaultJob(ref)
	if job.Token == "" {
		t.Fatal(job.Error)
	}
	for isKey, file := range map[bool]string{true: key, false: archive} {
		if picked := s.SetVaultFile(job.Token, isKey, file); picked.Error != "" || picked.Name == "" {
			t.Fatalf("%+v", picked)
		}
	}
	return job
}

func TestBackUpVault(t *testing.T) {
	s, h := local(t)
	h.features = []string{vaultBackupJSON}
	h.vaults = []object{vaultRow("dev", "V1")}
	ref := vaultRef(t, s)
	const archive = "/home/local/My Backups/dev.scuro-vault"
	job := pickVaultFiles(t, s, ref, "/home/local/recipient.pub", archive)
	s.held = func(_ context.Context, _ time.Duration, argv []string) result {
		want := []string{"sh", "-c", vaultCommand, "sh", "backup", "linux", "-json", "-id", "V1", "-recipient-file",
			"/home/local/recipient.pub", "-o", archive, "-with-image", "dev"}
		if !slices.Equal(argv, want) {
			t.Fatalf("got %q, want %q", argv, want)
		}
		if s.Pending() != "vault backup" {
			t.Fatal("another change can start while vault backup runs")
		}
		if state := s.Closing(); state.Empty() || state.VaultJob != "vault backup" || state.Change != "" {
			t.Fatalf("closing did not account for cancellation: %+v", state)
		}
		reply := reply(object{"schema_version": 1, "action": "backup", "vault_id": "V1", "name": "dev", "file": archive,
			"outcome": "partial", "completed": []string{"vault"}, "failed_step": "image"})
		reply.exit, reply.stderr = 1, "The image could not be saved."
		s.CancelVaultJob(job.Token)
		return reply
	}
	if got := s.RunVaultJob(job.Token, true); got.Status != "partial" || got.Message != "The image could not be saved." {
		t.Fatalf("%+v", got)
	}
	if s.Pending() != "" || s.RunVaultJob(job.Token, true).Status != "rejected" {
		t.Fatal("the backup left the host busy or allowed the same operation twice")
	}
}

func TestBackupRefusesReplacedVault(t *testing.T) {
	s, h := local(t)
	h.vaults = []object{vaultRow("dev", "V1")}
	ref := vaultRef(t, s)
	if job := s.PrepareVaultJob(ref); job.Error == "" {
		t.Fatal("backup allowed without CLI capability")
	}
	h.features = []string{vaultBackupJSON}
	job := pickVaultFiles(t, s, vaultRef(t, s), "/keys/recipient.pub", "/backup/dev.scuro-vault")
	h.vaults = []object{vaultRow("dev", "V2")}
	s.held = func(context.Context, time.Duration, []string) result {
		t.Fatal("started backup for a replaced vault")
		return result{}
	}
	if got := s.RunVaultJob(job.Token, false); got.Status != "rejected" || !strings.Contains(got.Message, "selected vault changed") {
		t.Fatalf("%+v", got)
	}
}

func TestVerifyVaultOnWSL(t *testing.T) {
	s, _ := local(t)
	s.wsl, s.target.Kind, s.target.Distribution, s.features = true, kindWSL, "Debian Test", []string{vaultBackupJSON}
	job := s.PrepareVaultJob("")
	for _, file := range []string{`C:\keys\identity.key`, `\\wsl.localhost\Other\home\identity.key`, `\\wsl$\Debian Test\..\identity.key`} {
		if got := s.SetVaultFile(job.Token, true, file); got.Error == "" {
			t.Fatalf("accepted private key at %s", file)
		}
	}
	key := s.SetVaultFile(job.Token, true, `\\wsl$\debian test\home\dev\Recovery Keys\identity.key`)
	if key.Name != "identity.key" || key.Error != "" {
		t.Fatalf("%+v", key)
	}
	if got := s.SetVaultFile(job.Token, false, `C:\My Backups\dev.scuro-vault`); got.Error != "" {
		t.Fatalf("%+v", got)
	}
	s.exec = func(_ context.Context, _ time.Duration, argv []string) result {
		want := s.target.wsl("wslpath", "-a", "-u", "C:/My Backups/dev.scuro-vault")
		if !slices.Equal(argv, want) {
			t.Fatalf("got %q, want %q", argv, want)
		}
		return result{stdout: []byte("/mnt/c/My Backups/dev.scuro-vault\n")}
	}
	s.held = func(stop context.Context, _ time.Duration, argv []string) result {
		want := s.target.wsl("sh", "-c", vaultCommand, "sh", "verify", "wsl",
			"/home/dev/Recovery Keys/identity.key", "/mnt/c/My Backups/dev.scuro-vault")
		if !slices.Equal(argv, want) {
			t.Fatalf("got %q, want %q", argv, want)
		}
		s.CancelVaultJob("another token")
		if stop.Err() != nil {
			t.Fatal("cancelled by a stale token")
		}
		s.CancelVaultJob(job.Token)
		if stop.Err() == nil {
			t.Fatal("cancellation did not reach the runner")
		}
		return result{exit: 143}
	}
	if got := s.RunVaultJob(job.Token, false); got.Status != "cancelled" {
		t.Fatalf("%+v", got)
	}
}
