package scuro

import (
	"encoding/binary"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/frizzoot/Scuro-Desktop/internal/preferences"
)

// Target is the one installation and account that a session uses. A name and
// a UID route commands. They do not prove that an installation is unchanged.
type Target struct {
	Kind         string `json:"kind"`
	Distribution string `json:"distribution"` // with kindWSL
	User         string `json:"user"`
	UID          int    `json:"uid"`

	// The others are for kindSSH. Name is the one that the user gave to the host.
	Name        string `json:"name"`
	Address     string `json:"address"`
	Port        int    `json:"port"`
	Fingerprint string `json:"fingerprint"` // of its key
	hostKey     string
	identity    string // the private key file of this computer, or ""
}

// saved is the selection for the next launch.
func (t Target) saved() preferences.Host {
	h := preferences.Host{Distribution: t.Distribution, User: t.User, UID: t.UID}
	if t.Kind == kindSSH {
		h.Remote = t.Name
	}
	return h
}

// The kinds of host. A kind is never derived from another field.
const (
	kindHere = "linux" // this computer
	kindWSL  = "wsl"
	kindSSH  = "ssh"
)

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
