package scuro

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"math"
	"path"
	"slices"
	"strings"
)

// vaultBackupJSON was added with the vault backup and verify commands.
const vaultBackupJSON = "vault.backup.json"

type VaultJob struct {
	Token        string `json:"token"`
	Name         string `json:"name"`
	Distribution string `json:"distribution"`
	Error        string `json:"error"`
}

type VaultFile struct {
	Name  string `json:"name"`
	Error string `json:"error"`
}

type VaultJobResult struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

type vaultDraft struct {
	token   string
	vault   storage // zero for verification
	key     string  // filenames selected by the native dialogs
	archive string
}

func (s *Session) PrepareVaultJob(ref string) VaultJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, p := s.selected()
	if p != nil {
		return VaultJob{Error: p.Message}
	}
	if !c.has(vaultBackupJSON) {
		return VaultJob{Error: "This Scuro does not support vault backup and verification."}
	}
	var x storage
	if ref != "" {
		x = s.storage[ref]
		if x.kind != vaultKind || !x.sealed || !storageID.MatchString(x.id) || !hostname.MatchString(x.name) {
			return VaultJob{Error: "Select a sealed vault from the current Vaults list."}
		}
		if x.keep != "" {
			return VaultJob{Error: x.keep}
		}
	}
	token := rand.Text()
	s.vaultDraft = &vaultDraft{token: token, vault: x}
	return VaultJob{Token: token, Name: x.name, Distribution: c.target.Distribution}
}

// VaultFileDialog checks the token before opening a native dialog and
// supplies the saving filename for a backup destination.
func (s *Session) VaultFileDialog(token string) (filename string, backup bool, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.vaultDraft
	if d == nil || d.token != token {
		return "", false, false
	}
	if d.vault.name != "" {
		return d.vault.name + ".scuro-vault", true, true
	}
	return "", false, true
}

func (s *Session) SetVaultFile(token string, key bool, file string) VaultFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.vaultDraft
	if d == nil || d.token != token {
		return VaultFile{Error: "The vault operation has expired. Close it and try again."}
	}
	if file == "" {
		return VaultFile{}
	}
	if !validOperand(file) {
		return VaultFile{Error: "Choose a file path without quotation marks or control characters."}
	}
	if key {
		if s.wsl && d.vault.name == "" {
			if _, ok := distributionPath(file, s.target.Distribution); !ok {
				return VaultFile{Error: "Choose the private key through the selected WSL distribution’s Linux filesystem."}
			}
		}
		d.key = file
		return VaultFile{Name: path.Base(strings.ReplaceAll(file, `\`, "/"))}
	}
	d.archive = file
	return VaultFile{Name: file}
}

func (s *Session) CancelVaultJob(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vaultDraft != nil && s.vaultDraft.token == token {
		s.vaultDraft = nil
	}
	if s.vaultRun == token && s.stopVault != nil {
		s.stopVault()
	}
}

func (s *Session) RunVaultJob(token string, withImage bool) VaultJobResult {
	c, d, stop, err := s.beginVaultJob(token)
	if err != "" {
		return VaultJobResult{"rejected", err}
	}
	defer s.endVaultJob()
	refuse := func(message string) VaultJobResult {
		if stop.Err() != nil {
			return VaultJobResult{"cancelled", "Cancelled before Scuro started."}
		}
		return VaultJobResult{"rejected", message}
	}

	archive, ok := c.vaultPath(d.archive)
	if !ok {
		return refuse("Scuro cannot access the selected archive path on this host.")
	}
	key, ok := c.vaultPath(d.key)
	if !ok {
		return refuse("Scuro cannot access the selected key path on this host.")
	}
	mode := "verify"
	args := []string{key, archive}
	if x := d.vault; x.name != "" {
		current, unread := c.storedAs(vaultKind, x.name)
		if unread != "" {
			return refuse(unread)
		}
		if current == nil || current.ref != x.ref || current.id != x.id || !current.sealed {
			return VaultJobResult{"rejected", "The selected vault changed. Refresh the Vaults list and try again."}
		}
		if current.keep != "" {
			return VaultJobResult{"rejected", current.keep}
		}
		mode = "backup"
		args = []string{"-json", "-id", x.id, "-recipient-file", key, "-o", archive}
		if withImage {
			args = append(args, "-with-image")
		}
		args = append(args, x.name)
	}
	if stop.Err() != nil {
		return VaultJobResult{"cancelled", "Cancelled before Scuro started."}
	}

	platform := "linux"
	if c.target.Distribution != "" {
		platform = "wsl"
	}
	argv := append([]string{"sh", "-c", vaultCommand, "sh", mode, platform}, args...)
	if platform == "wsl" {
		argv = c.target.wsl(argv...)
	}
	r := s.held(stop, math.MaxInt64, argv)
	if mode == "backup" {
		return backupResult(r, d.vault, archive, withImage, stop.Err() != nil)
	}
	switch {
	case r.problem == "" && r.exit == 0:
		return VaultJobResult{"done", "Scuro verified the vault archive and recovery key."}
	case stop.Err() != nil:
		return VaultJobResult{"cancelled", "Verification was cancelled."}
	default:
		return VaultJobResult{"rejected", r.failure()}
	}
}

func (s *Session) beginVaultJob(token string) (scope, vaultDraft, context.Context, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, p := s.selected()
	if p != nil {
		return scope{}, vaultDraft{}, nil, p.Message
	}
	d := s.vaultDraft
	if d == nil || d.token != token || d.key == "" || d.archive == "" {
		return scope{}, vaultDraft{}, nil, "Choose an archive and key in a new vault operation."
	}
	if s.writing != "" {
		return scope{}, vaultDraft{}, nil, s.busy().Message
	}
	stop, cancel := context.WithTimeout(c.ctx, copyLimit)
	c.ctx = stop
	s.vaultDraft = nil
	s.vaultRun, s.stopVault = token, cancel
	s.writing = "vault verification"
	if d.vault.name != "" {
		s.writing = "vault backup"
	}
	return c, *d, stop, ""
}

func (s *Session) endVaultJob() {
	s.mu.Lock()
	s.stopVault()
	s.vaultRun, s.stopVault = "", nil
	s.mu.Unlock()
	s.end()
}

func distributionPath(file, distribution string) (string, bool) {
	parts := strings.SplitN(strings.ReplaceAll(file, `\`, "/"), "/", 5)
	if len(parts) != 5 || parts[0] != "" || parts[1] != "" ||
		(!strings.EqualFold(parts[2], "wsl.localhost") && !strings.EqualFold(parts[2], "wsl$")) ||
		!strings.EqualFold(parts[3], distribution) || parts[4] == "" {
		return "", false
	}
	linux := "/" + parts[4]
	return linux, usablePath(linux) && !slices.Contains(strings.Split(linux, "/"), "..")
}

func (c scope) vaultPath(file string) (string, bool) {
	if c.target.Distribution != "" && strings.HasPrefix(strings.ReplaceAll(file, `\`, "/"), "//") {
		return distributionPath(file, c.target.Distribution)
	}
	return c.hostPath(file)
}

func backupResult(r result, x storage, archive string, withImage, stopped bool) VaultJobResult {
	var reply struct {
		Schema    int      `json:"schema_version"`
		Action    string   `json:"action"`
		Name      string   `json:"name"`
		VaultID   string   `json:"vault_id"`
		File      string   `json:"file"`
		Image     string   `json:"image_file"`
		Outcome   string   `json:"outcome"`
		Completed []string `json:"completed"`
		Failed    string   `json:"failed_step"`
	}
	if r.problem == "" && json.Unmarshal(r.stdout, &reply) == nil && reply.Schema == 1 &&
		reply.Action == "backup" && reply.Name == x.name && reply.VaultID == x.id && reply.File == archive {
		switch {
		case r.exit == 0 && reply.Outcome == "" &&
			((withImage && reply.Image == archive+".image") || (!withImage && reply.Image == "")):
			return VaultJobResult{"done", "Vault backup saved."}
		case r.exit == 1 && withImage && reply.Outcome == "partial" &&
			slices.Equal(reply.Completed, []string{"vault"}) && reply.Failed == "image":
			return VaultJobResult{"partial", "Vault backup saved. The matching image was not saved. " + r.failure()}
		}
	}
	switch {
	case r.unstarted:
		return VaultJobResult{"rejected", r.failure()}
	case r.problem == "" && r.exit == 130:
		return VaultJobResult{"cancelled", "Scuro cancelled the backup."}
	case stopped || r.problem != "" || r.exit == 0 || len(r.stdout) != 0:
		return VaultJobResult{"unknown", "Scuro did not confirm the backup. Check the destination before retrying."}
	default:
		return VaultJobResult{"rejected", r.failure()}
	}
}

// The fixed script never evaluates a filename. It signals the Scuro process
// inside the selected host when Desktop closes the input pipe. Closing
// wsl.exe alone would not reliably cancel an in-flight backup in the guest.
const vaultCommand = `mode=$1
platform=$2
shift 2
refuse_key() {
	printf '%s\n' "$1" >&2
	exit 2
}
if [ "$mode" = verify ]; then
	identity=$1
	[ -f "$identity" ] && [ ! -L "$identity" ] ||
		refuse_key "Choose a regular private recovery key file."
	permissions=$(stat -c %a -- "$identity") || exit 2
	case "$permissions" in
		[0-7]00) ;;
		*) refuse_key "Remove group and other permissions from the private key (chmod 600)." ;;
	esac
	if [ "$platform" = wsl ]; then
		fs=$(stat -f -c %T -- "$identity") || exit 2
		case "$fs" in
			ext2/ext3|btrfs|xfs) ;;
			*) refuse_key "The private recovery key must be on the distribution’s Linux filesystem." ;;
		esac
	fi
	set -- scuro vault verify -identity "$identity" "$2"
else
	set -- scuro vault backup "$@"
fi
exec 3<&0
"$@" </dev/null 3<&- &
job=$!
(
	IFS= read -r _ <&3 || :
	kill -TERM "$job" 2>/dev/null || :
) &
watch=$!
wait "$job"
status=$?
kill "$watch" 2>/dev/null || :
wait "$watch" 2>/dev/null || :
exit "$status"`
