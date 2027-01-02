//go:build unix

package scuro

// hold keeps the window open after a failure, so the user can read it. The
// command arrives in "$@". No text becomes part of the script.
const hold = `"$@"; s=$?; [ "$s" -eq 0 ] || { printf '\nThe command ended with exit status %s. Press Enter to close this window. ' "$s"; read -r _; }; exit "$s"`
