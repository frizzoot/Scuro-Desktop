package scuro

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Desktop starts the OpenSSH client of this computer with a configuration of its
// own. Nothing from the files of the user or the system has an effect, so no
// forward, no shared connection and no other program can come with a login.
// Only the keys of the user and the SSH agent are the same.

// sshHost names the one host in such a configuration, and in the file with its key.
const sshHost = "scuro-host"

// sshLogin is how Desktop signs in to one remote host.
type sshLogin struct {
	address string
	port    int
	user    string
	key     string // the pinned host key: its type and its text
	// identity is the private key file, or "" for the default files and the agent.
	identity string
}

var (
	dnsName      = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]{0,251}[A-Za-z0-9])?$`)
	linuxAccount = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@-]{0,63}$`)
)

// problem says what is wrong with an address that the user typed.
func (l sshLogin) problem() string {
	ip, err := netip.ParseAddr(l.address)
	switch {
	case !dnsName.MatchString(l.address) && (err != nil || ip.Zone() != ""):
		return "Enter the name or the IP address of the host, without a port."
	case l.port < 1 || l.port > 65535:
		return "Enter a port from 1 to 65535."
	case !linuxAccount.MatchString(l.user):
		return "Enter the name of a Linux account on the host."
	}
	if l.identity != "" {
		if _, ok := sshValue(l.identity); !ok || !filepath.IsAbs(l.identity) {
			return "Desktop cannot pass this key file to SSH. Rename it without quotation marks, dollar signs or control characters."
		}
	}
	return ""
}

// The host keys that Desktop accepts, best first. ssh-rsa names a type of key. Its
// signatures use SHA-2.
var (
	keyTypes   = []string{"ssh-ed25519", "ecdsa-sha2-nistp256", "ecdsa-sha2-nistp384", "ecdsa-sha2-nistp521", "ssh-rsa"}
	rsaSigners = []string{"rsa-sha2-512", "rsa-sha2-256"}
)

// signers are the algorithms of OpenSSH for some types of key.
func signers(types ...string) string {
	var all []string
	for _, t := range types {
		if t == "ssh-rsa" {
			all = append(all, rsaSigners...)
		} else {
			all = append(all, t)
		}
	}
	return strings.Join(all, ",")
}

// hostKey reads the type and the text of a public key. It returns the
// fingerprint in the form of OpenSSH.
func hostKey(key string) (fingerprint string, ok bool) {
	kind, text, _ := strings.Cut(key, " ")
	blob, err := base64.StdEncoding.DecodeString(text)
	if err != nil || !slices.Contains(keyTypes, kind) || len(blob) < 4 {
		return "", false
	}
	// The key names its own type first.
	n := binary.BigEndian.Uint32(blob)
	if uint64(n) > uint64(len(blob)-4) || string(blob[4:4+n]) != kind {
		return "", false
	}
	sum := sha256.Sum256(blob)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:]), true
}

// sshValue is a path as OpenSSH reads it from a configuration.
func sshValue(path string) (string, bool) {
	if path == "" || strings.ContainsAny(path, "\"$\r\n\x00") || line(path) != path {
		return "", false
	}
	if onWindows {
		path = strings.ReplaceAll(path, `\`, "/")
	}
	path = strings.ReplaceAll(path, `\`, `\\`)
	return `"` + strings.ReplaceAll(path, "%", "%%") + `"`, true
}

// config is the configuration for a login. known is the file with the host key.
// learn accepts any key of the host, writes it there and does not sign in.
func (l sshLogin) config(known string, learn bool) (string, bool) {
	file, ok := sshValue(known)
	if !ok {
		return "", false
	}
	kind, _, _ := strings.Cut(l.key, " ")
	check, algorithms, methods := "yes", signers(kind), "publickey"
	if learn {
		check, algorithms, methods = "accept-new", signers(keyTypes...), "none"
	}
	rows := []string{
		"Host *",
		"HostName " + l.address,
		"Port " + strconv.Itoa(l.port),
		"User " + l.user,

		"HostKeyAlias " + sshHost,
		"UserKnownHostsFile " + file,
		"GlobalKnownHostsFile " + file,
		"StrictHostKeyChecking " + check,
		"HostKeyAlgorithms " + algorithms,
		"HashKnownHosts no",
		"UpdateHostKeys no",
		"VerifyHostKeyDNS no",
		"CheckHostIP no",
		"CanonicalizeHostname no",

		"BatchMode yes",
		"PreferredAuthentications " + methods,
		"PasswordAuthentication no",
		"KbdInteractiveAuthentication no",
		"AddKeysToAgent no",

		"ForwardAgent no",
		"ForwardX11 no",
		"ClearAllForwardings yes",
		"Tunnel no",
		"PermitLocalCommand no",
		"ProxyCommand none",
		"ControlMaster no",
		"ControlPath none",

		"ConnectTimeout 10",
		"ConnectionAttempts 1",
		"ServerAliveInterval 5",
		"ServerAliveCountMax 3",
		"EscapeChar none",
		"LogLevel ERROR",
	}
	if l.identity != "" {
		identity, ok := sshValue(l.identity)
		if !ok {
			return "", false
		}
		rows = append(rows, "IdentityFile "+identity, "IdentitiesOnly yes")
	}
	return strings.Join(rows, "\n") + "\n", true
}

// files writes the configuration and the key to folder, and returns the path of the
// configuration. Another login has other files, so a change of one never acts on a
// window that is open.
func (l sshLogin) files(folder string) (string, error) {
	base := l.base(folder)
	config, ok := l.config(base+".key", false)
	if !ok {
		return "", errors.New("the folder has a name that SSH cannot use")
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	for path, text := range map[string]string{base + ".key": sshHost + " " + l.key + "\n", base + ".conf": config} {
		if now, err := os.ReadFile(path); err == nil && bytes.Equal(now, []byte(text)) {
			continue
		}
		if err := replaceFile(path, []byte(text)); err != nil {
			return "", err
		}
	}
	return base + ".conf", nil
}

func (l sshLogin) base(folder string) string {
	return filepath.Join(folder, digest(l.address, l.port, l.user, l.key, l.identity))
}

// forget removes the files of a login that is no longer in the list.
func (l sshLogin) forget(folder string) {
	os.Remove(l.base(folder) + ".conf")
	os.Remove(l.base(folder) + ".key")
}

// replaceFile writes a private file in one step, because another ssh can read it now.
func replaceFile(path string, text []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".new-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(text)
	if closed := tmp.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// sshArgs runs a command on the host. The shell of the account reads the command,
// so quote each argument with shellCommand.
func sshArgs(config string, terminal bool, command string) []string {
	tty := "-T"
	if terminal {
		tty = "-t"
	}
	return []string{"ssh", "-F", config, tty, sshHost, command}
}

// shellCommand writes a command for the login shell of the account. The form means
// the same in sh, bash, zsh, fish and csh: text in single quotes stays as it is,
// except for a quote, a backslash and a "!", which are outside them.
func shellCommand(argv []string) string {
	words := make([]string, len(argv))
	for i, a := range argv {
		if plainWord.MatchString(a) {
			words[i] = a
			continue
		}
		var w strings.Builder
		w.WriteByte('\'')
		for _, r := range a {
			if r == '\'' || r == '\\' || r == '!' {
				w.WriteString(`'\` + string(r) + `'`)
			} else {
				w.WriteRune(r)
			}
		}
		w.WriteByte('\'')
		words[i] = w.String()
	}
	return strings.Join(words, " ")
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_./:@-]+$`)

// sshFailure explains why a login failed, from the messages of ssh. They are the
// same in each language.
func sshFailure(name string, l sshLogin, diag string) string {
	has := func(texts ...string) bool {
		return slices.ContainsFunc(texts, func(t string) bool { return strings.Contains(diag, t) })
	}
	switch {
	case has("Host key verification failed", "REMOTE HOST IDENTIFICATION HAS CHANGED", "no matching host key type"):
		return name + " answered with a different host key, so Desktop did not connect. If the operating system of the host was installed again, remove the host from the list and add it again. Otherwise, ask the person who manages the host."
	case has("UNPROTECTED PRIVATE KEY FILE", "bad permissions"):
		return "SSH does not use the private key, because other accounts on this computer can read it. Correct the permissions of the file."
	case has("Permission denied", "Too many authentication failures"):
		return name + " did not accept the SSH key of this computer for the account " + l.user + ". Add your public key to this account. If your private key has a passphrase, add the key to the SSH agent first."
	}
	last := ""
	for row := range strings.Lines(diag) {
		if row = line(strings.TrimSpace(row)); row != "" {
			last = row
		}
	}
	at := name + " at " + netAddress(l.address, l.port)
	if last == "" {
		return "Desktop could not connect to " + at + "."
	}
	return "Desktop could not connect to " + at + ". SSH reported: " + strings.TrimSuffix(last, ".") + "."
}

func netAddress(address string, port int) string {
	if strings.Contains(address, ":") {
		address = "[" + address + "]"
	}
	if port != 22 {
		address += ":" + strconv.Itoa(port)
	}
	return address
}
