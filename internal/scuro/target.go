package scuro

import (
	"encoding/binary"
	"slices"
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
