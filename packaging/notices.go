//go:build ignore

// This program writes the license texts of all code, fonts and pictures that
// are in the programs. Run it from the repository root after `make frontend`.
//
//	go run packaging/notices.go > THIRD-PARTY-NOTICES.txt
package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// target has the build tags of the Makefile.
type target struct{ system, cgo, tags string }

var targets = []target{
	{"linux", "1", "desktop,production,webkit2_41"},
	{"windows", "0", "desktop,production"},
	{"darwin", "1", "desktop,production"},
}

var notice = regexp.MustCompile(`(?i)^(licen[sc]e|copying|notice|patents)`)

func main() {
	log.SetFlags(0)
	fmt.Println("Scuro Desktop has the license in LICENSE.txt. It contains the work of others,\nwhich has the licenses below.")
	section("Interface", read("frontend/dist/licenses.md"))
	root := strings.TrimSpace(run(target{}, "env", "GOROOT"))
	section("Go", read(filepath.Join(root, "LICENSE")), read(filepath.Join(root, "PATENTS")))

	texts := map[string][]string{} // module and its notice files
	for _, t := range targets {
		list := run(t, "list", "-deps", "-tags", t.tags, "-f", "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}\t{{.Dir}}\t{{$.Dir}}{{end}}{{end}}", ".")
		for _, line := range strings.Split(strings.TrimSpace(list), "\n") {
			module, dirs, ok := strings.Cut(line, "\t")
			if !ok {
				continue // a package of Go or of Desktop
			}
			top, dir, _ := strings.Cut(dirs, "\t")
			// Some modules contain code of others, with a license in its folder.
			for ; ; dir = filepath.Dir(dir) {
				for _, file := range notices(dir) {
					if !slices.Contains(texts[module], file) {
						texts[module] = append(texts[module], file)
					}
				}
				if dir == top || dir == filepath.Dir(dir) {
					break
				}
			}
			if len(texts[module]) == 0 {
				log.Fatalf("%s has no license file", module)
			}
		}
	}
	names := make([]string, 0, len(texts))
	for name := range texts {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		slices.Sort(texts[name])
		var parts [][]byte
		for _, file := range texts[name] {
			parts = append(parts, read(file))
		}
		section(name, parts...)
	}
}

func notices(dir string) (files []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Fatal(err)
	}
	for _, e := range entries {
		if e.Type().IsRegular() && notice.MatchString(e.Name()) && filepath.Ext(e.Name()) != ".go" {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	return files
}

func section(name string, texts ...[]byte) {
	fmt.Printf("\n%s\n%s\n", strings.Repeat("=", 78), name)
	for _, text := range texts {
		fmt.Printf("\n%s\n", bytes.TrimSpace(bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))))
	}
}

func read(path string) []byte {
	text, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	return text
}

func run(t target, args ...string) string {
	cmd := exec.Command("go", args...)
	cmd.Stderr = os.Stderr
	if t.system != "" {
		cmd.Env = append(os.Environ(), "GOOS="+t.system, "GOARCH=amd64", "CGO_ENABLED="+t.cgo)
	}
	out, err := cmd.Output()
	if err != nil {
		log.Fatal(err)
	}
	return string(out)
}
