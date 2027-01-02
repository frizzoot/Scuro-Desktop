//go:build unix

package scuro

import "io/fs"

// plain reports a file or a folder.
func plain(_ string, mode fs.FileMode) bool { return mode.IsRegular() || mode.IsDir() }
