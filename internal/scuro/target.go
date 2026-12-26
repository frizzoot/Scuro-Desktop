package scuro

import (
	"encoding/binary"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Target is the one installation and account that a session uses. A name and
// a UID route commands. They do not prove that an installation is unchanged.
type Target struct {
	Distribution string `json:"distribution"` // empty on Linux
	User         string `json:"user"`
	UID          int    `json:"uid"`
}

// scuro builds the arguments for a Scuro command on this target. Every
// command names the distribution and the account, so a change to the WSL
// default cannot redirect it.
func (t Target) scuro(args ...string) []string {
	if t.Distribution == "" {
		return append([]string{"scuro"}, args...)
	}
	return append(t.wsl("scuro"), args...)
}

// stay keeps the window of a command open that prints and ends. It has no
// quotation mark and no backslash, which wsl.exe can change. The command
// arrives in $@, and none of its arguments has a space.
const stay = `$@; echo; echo Press Enter to close this window.; read -r _`

// staying is scuro in a shell that waits before it ends.
func (t Target) staying(args ...string) []string {
	argv := append([]string{"sh", "-c", stay, "sh", "scuro"}, args...)
	if t.Distribution == "" {
		return argv
	}
	return t.wsl(argv...)
}

func (t Target) wsl(args ...string) []string {
	return append([]string{"--distribution", t.Distribution, "--user", t.User, "--exec"}, args...)
}

// decodeText reads the output of wsl.exe, which writes UTF-16LE for its own
// messages, with or without a byte order mark, and passes on UTF-8 from Linux.
func decodeText(b []byte) string {
	switch {
	case len(b) >= 2 && b[0] == 0xff && b[1] == 0xfe:
		b = b[2:]
	case len(b) >= 2 && slices.Contains(b, 0):
	default:
		return strings.TrimPrefix(string(b), "\ufeff")
	}
	units := make([]uint16, 0, len(b)/2)
	for ; len(b) >= 2; b = b[2:] {
		units = append(units, binary.LittleEndian.Uint16(b))
	}
	return string(utf16.Decode(units))
}

// validOperand accepts text that can stand alone as an argument of wsl.exe.
func validOperand(s string) bool {
	return s != "" && s == strings.TrimSpace(s) && !strings.HasPrefix(s, "-") && utf8.ValidString(s) &&
		!strings.ContainsFunc(s, func(r rune) bool {
			return r == utf8.RuneError || r == '"' || unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
		})
}

// distributions reads "wsl.exe --list --quiet": one name in each line. It
// drops a row that cannot be passed back to wsl.exe.
func distributions(out []byte) []string {
	names := []string{}
	for row := range strings.Lines(decodeText(out)) {
		row = strings.TrimSpace(row)
		if validOperand(row) && !slices.Contains(names, row) {
			names = append(names, row)
		}
	}
	return names
}

func parseUser(r result) (string, error) {
	name := strings.TrimSpace(decodeText(r.stdout))
	if r.problem != "" || r.exit != 0 || !validOperand(name) || strings.ContainsFunc(name, unicode.IsSpace) {
		return "", errors.New("no account")
	}
	return name, nil
}

func parseUID(r result) (int, error) {
	if r.problem != "" || r.exit != 0 {
		return 0, errors.New("no UID")
	}
	uid, err := strconv.ParseUint(strings.TrimSpace(decodeText(r.stdout)), 10, 32)
	return int(uid), err
}
