package scuro

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Rules is the display model of a policy document. It covers every kind of
// access that the document can grant. Secret names stay behind.
type Rules struct {
	CPUs    int           `json:"vcpus"`
	Memory  int           `json:"memory_mib"`
	Scratch int           `json:"scratch_mib"`
	Vault   int           `json:"vault_mib"`
	GPU     displayText   `json:"gpu_mode"`
	Volumes []displayText `json:"volumes"`

	Egress []displayText `json:"egress"`
	// FullInternet: the machine can send data to any public site.
	FullInternet bool `json:"full_internet"`

	Routes      []displayText `json:"routes"`
	Listen      []displayText `json:"listen"`
	Local       []displayText `json:"local_ports"`
	HostExec    bool          `json:"host_exec"`
	Credentials []displayText `json:"credentials"` // where each one can go
	Limits      []displayText `json:"limits"`

	Image    []displayText `json:"image_rules"`
	Required []displayText `json:"required"`
	Off      []displayText `json:"turned_off"`
	// Unlisted are the fields that this version of Desktop does not know.
	Unlisted []displayText `json:"unlisted"`
}

// policyDocument follows policy version 1. A field that is missing here
// appears in Rules.Unlisted.
type policyDocument struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	Image   struct {
		Name     string   `json:"name"`
		Tier     string   `json:"min_tier"`
		Digests  []string `json:"digests"`
		Rollback string   `json:"rollback_protection"`
		Verify   string   `json:"disk_verify"`
	} `json:"image"`
	Resources *struct {
		CPUs       int    `json:"vcpus"`
		Memory     int    `json:"memory_mib"`
		Scratch    int    `json:"scratch_mib"`
		Encryption string `json:"scratch_encryption"`
		Vault      int    `json:"vault_mib"`
		Seal       string `json:"vault_seal"`
	} `json:"resources"`
	GPU struct {
		Mode    string   `json:"mode"`
		Devices []string `json:"devices"`
		Card    string   `json:"card"`
		Wipe    string   `json:"vram_wipe"`
		Driver  string   `json:"driver"`
	} `json:"gpu"`
	Network struct {
		Egress []struct {
			Host     string `json:"host"`
			CIDR     string `json:"cidr"`
			Ports    []int  `json:"ports"`
			Protocol string `json:"protocol"`
			Access   string `json:"access"`
			Internal bool   `json:"internal"`
		} `json:"egress"`
		Routes []struct {
			To   string `json:"to"`
			Port int    `json:"port"`
		} `json:"routes"`
		Remote []struct {
			Peer string `json:"peer"`
			VM   string `json:"vm"`
			Port int    `json:"port"`
		} `json:"remote"`
		Services []struct {
			Port    int    `json:"port"`
			Address string `json:"address"`
		} `json:"host_services"`
		Listen []struct {
			Port int      `json:"port"`
			From []string `json:"from"`
		} `json:"listen"`
		Local []struct {
			Local int    `json:"local"`
			To    string `json:"to"`
			Port  int    `json:"port"`
		} `json:"local_ports"`
		HostExec bool `json:"host_exec"`
		Rate     *struct {
			PerSecond int `json:"per_second"`
			Burst     int `json:"burst"`
		} `json:"connect_rate"`
		Channel   string `json:"secure_channel"`
		EndToEnd  string `json:"end_to_end"`
		Requests  int    `json:"inspect_requests_per_minute"`
		Bandwidth *struct {
			Up   int `json:"up_mbit"`
			Down int `json:"down_mbit"`
		} `json:"bandwidth"`
		Budget *struct {
			Up     int    `json:"upload_mib"`
			Down   int    `json:"download_mib"`
			Period string `json:"period"`
			Each   bool   `json:"per_destination"`
		} `json:"byte_budget"`
		Secrets []struct {
			Name   string   `json:"name"`
			Type   string   `json:"type"`
			Env    string   `json:"env"`
			Hosts  []string `json:"hosts"`
			Header string   `json:"header"`
			Format string   `json:"format"`
			Verify bool     `json:"verify"`
		} `json:"secrets"`
	} `json:"network"`
	Volumes []struct {
		Name  string `json:"name"`
		Mount string `json:"mount"`
	} `json:"volumes"`
	Boot struct {
		TPM    string `json:"tpm"`
		Disk   string `json:"disk"`
		Kernel string `json:"kernel"`
	} `json:"boot"`
}

// anySite is the host of a rule for any public site. fullInternet is the
// feature of a Scuro that accepts full access in such a rule.
const (
	anySite      = "*"
	fullInternet = "internet.full"
)

// readPolicy turns a policy that Scuro accepted into its display model, with
// the hostname in it.
func readPolicy(data []byte) (Rules, string, bool) {
	var doc policyDocument
	var raw any
	if json.Unmarshal(data, &doc) != nil || json.Unmarshal(data, &raw) != nil || doc.Resources == nil {
		return Rules{}, "", false
	}
	res, net := doc.Resources, doc.Network
	p := Rules{CPUs: res.CPUs, Memory: res.Memory, Scratch: res.Scratch, Vault: res.Vault, HostExec: net.HostExec}
	for _, list := range []*[]displayText{&p.Volumes, &p.Egress, &p.Routes, &p.Listen, &p.Local, &p.Credentials, &p.Limits, &p.Image, &p.Required, &p.Off, &p.Unlisted} {
		*list = []displayText{} // a list is never missing
	}
	add := func(list *[]displayText, format string, args ...any) {
		*list = append(*list, displayText(line(fmt.Sprintf(format, args...))))
	}

	p.GPU = displayText(line(doc.GPU.Mode))
	if doc.GPU.Mode == "vfio" {
		text := strings.Join(doc.GPU.Devices, ", ")
		if doc.GPU.Card != "" {
			text = "Card " + doc.GPU.Card
		}
		if doc.GPU.Driver != "" {
			text += ", driver " + doc.GPU.Driver
		}
		p.GPU = displayText(line(text))
	}
	for _, v := range doc.Volumes {
		add(&p.Volumes, "%s at %s (read-only)", v.Name, v.Mount)
	}

	anyRule := false
	for _, e := range net.Egress {
		ports := strings.Trim(strings.ReplaceAll(fmt.Sprint(e.Ports), " ", ", "), "[]")
		dest, note := e.Host+e.CIDR, ""
		if dest == anySite {
			dest = "Any public site"
			p.FullInternet = p.FullInternet || e.Access != "read_only"
			anyRule = true
		}
		if e.Internal {
			note = " (private network)"
		}
		if e.Access == "read_only" {
			note += " (read-only)"
		}
		add(&p.Egress, "%s port %s%s", dest, ports, note)
	}
	for _, r := range net.Routes {
		add(&p.Routes, "%s port %d", r.To, r.Port)
	}
	for _, r := range net.Remote {
		add(&p.Routes, "%s on %s port %d", r.VM, r.Peer, r.Port)
	}
	for _, h := range net.Services {
		at := ""
		if h.Address != "" {
			at = " at " + h.Address
		}
		add(&p.Routes, "This host port %d%s", h.Port, at)
	}
	for _, l := range net.Listen {
		from := slices.Clone(l.From)
		if i := slices.Index(from, "host"); i >= 0 {
			from[i] = "this host"
		}
		add(&p.Listen, "Port %d from %s", l.Port, strings.Join(from, ", "))
	}
	for _, l := range net.Local {
		to := l.To
		if to == "host" {
			to = "this host"
		}
		add(&p.Local, "Port %d leads to %s port %d", l.Local, to, l.Port)
	}
	for _, c := range net.Secrets {
		if c.Verify {
			add(&p.Credentials, "Real value in the machine")
		} else {
			add(&p.Credentials, "Sent only to %s", strings.Join(c.Hosts, ", "))
		}
	}

	limit := func(n int, unit string) string {
		if n == 0 {
			return "no limit"
		}
		return fmt.Sprint(n, " ", unit)
	}
	if b := net.Bandwidth; b != nil {
		add(&p.Limits, "Speed: %s up, %s down", limit(b.Up, "Mbit/s"), limit(b.Down, "Mbit/s"))
	}
	if b := net.Budget; b != nil {
		period := b.Period
		if period == "" {
			period = "run"
		}
		each := ""
		if b.Each {
			each = " for each destination"
			if anyRule {
				each += " (any public site counts as one)"
			}
		}
		add(&p.Limits, "Data: %s up, %s down per %s%s", limit(b.Up, "MiB"), limit(b.Down, "MiB"), period, each)
	}
	if r := net.Rate; r != nil {
		add(&p.Limits, "Connections: %d per second, bursts of %d", r.PerSecond, r.Burst)
	}
	if net.Requests > 0 {
		add(&p.Limits, "Inspected requests: %d per minute to each site", net.Requests)
	}

	if doc.Image.Name != "" {
		add(&p.Image, "New machines use %s", doc.Image.Name)
	}
	switch doc.Image.Tier {
	case "native":
		add(&p.Image, "Signed image required")
	case "oci":
		add(&p.Image, "Signed image, or container image pinned by digest")
	case "fullvm":
		add(&p.Image, "Image pinned by hash")
	default:
		add(&p.Image, "Tier %s", doc.Image.Tier)
	}
	for _, d := range doc.Image.Digests {
		add(&p.Image, "Pinned to %s", d)
	}
	if doc.Boot.Kernel != "" {
		add(&p.Image, "Guest kernel: %s", doc.Boot.Kernel)
	}
	if doc.Boot.Disk == "ephemeral" {
		add(&p.Image, "New disk copy for each run")
	} else if doc.Boot.Disk != "" {
		add(&p.Image, "Disk: %s", doc.Boot.Disk)
	}

	for _, s := range []struct{ name, value string }{
		{"Secure channel", net.Channel}, {"End to end encryption", net.EndToEnd},
		{"Scratch encryption", res.Encryption}, {"Vault seal", res.Seal}, {"Boot TPM", doc.Boot.TPM},
		{"Rollback protection", doc.Image.Rollback}, {"Disk image check", doc.Image.Verify}, {"GPU memory wipe", doc.GPU.Wipe},
	} {
		switch s.value {
		case "":
		case "required":
			add(&p.Required, "%s", s.name)
		case "off_insecure":
			add(&p.Off, "%s", s.name)
		default:
			add(&p.Unlisted, "%s: %s", s.name, s.value)
		}
	}
	for _, field := range unlisted(raw, reflect.TypeFor[policyDocument](), "") {
		add(&p.Unlisted, "%s", field)
	}
	return p, doc.Name, true
}

// unlisted names each JSON field that has no counterpart in t.
func unlisted(value any, t reflect.Type, path string) []string {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	var out []string
	switch v := value.(type) {
	case []any:
		if t.Kind() == reflect.Slice {
			for _, item := range v {
				out = append(out, unlisted(item, t.Elem(), path)...)
			}
		}
	case map[string]any:
		known := map[string]reflect.Type{}
		if t.Kind() == reflect.Struct {
			for i := range t.NumField() {
				known[t.Field(i).Tag.Get("json")] = t.Field(i).Type
			}
		}
		for name, item := range v {
			field := strings.TrimPrefix(path+"."+name, ".")
			if next, ok := known[name]; ok {
				out = append(out, unlisted(item, next, field)...)
			} else {
				out = append(out, field)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
