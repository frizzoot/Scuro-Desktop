package scuro

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// Check is the answer to one question that changes nothing.
type Check struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	Parts   []Part `json:"parts"` // of a check that proves several things
}

// Part is one thing that a check looked at.
type Part struct {
	Name   string   `json:"name"`
	State  string   `json:"state"` // passed, failed, or "" for a fact that was not checked
	Value  string   `json:"value"`
	Detail []string `json:"detail"`
}

// portAnswers are the codes of scuro forward check.
var portAnswers = map[string]string{
	"ok":                  "A program in the machine accepted the connection.",
	"denied":              "Scuro refused the connection. The active rules do not allow the host to connect to this port.",
	"connect_failed":      "The machine did not answer. It can still be starting.",
	"service_unavailable": "No program in the machine accepted the connection. Start the service, then check again.",
	"unconfirmed":         "The machine did not confirm the result. Check the service in the machine.",
	"rate_limited":        "Too many connections to this machine are open. Check again when one of them closes.",
}

// opens reports whether the host can reach this port of a running machine.
func (id identity) opens(port int) bool {
	return id.ref != "" && id.state == "running" && slices.Contains(id.ports, port)
}

func closedPort(id identity) string {
	return id.label + " does not run, or its policy does not open this port to the host."
}

// CheckPort asks Scuro to open one connection to a port that the policy opens
// to this host. Nothing listens on the host for it.
func (s *Session) CheckPort(ref string, port int) Check {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return Check{Message: problem.Message}
	}
	if !id.opens(port) {
		return Check{Message: closedPort(id)}
	}
	r := c.plan("forward", "check", "-json", "@"+id.name, strconv.Itoa(port))
	// The command names a hostname and not a boot.
	if reason := c.unchanged(id); reason != "" {
		return Check{Message: reason}
	}
	var reply struct {
		Schema int    `json:"schema_version"`
		Name   string `json:"name"`
		Port   int    `json:"port"`
		Code   string `json:"code"`
	}
	if r.problem != "" || len(r.stdout) == 0 {
		return Check{Message: r.failure()}
	}
	if json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.Name != id.name || reply.Port != port ||
		portAnswers[reply.Code] == "" || (reply.Code == "ok") != (r.exit == 0) {
		return Check{Message: incompatible}
	}
	return Check{OK: r.exit == 0, Message: portAnswers[reply.Code]}
}

// CheckBoot asks Scuro to verify what the virtual TPM recorded at this boot.
func (s *Session) CheckBoot(ref string) Check {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return Check{Message: problem.Message}
	}
	if !slices.Contains(id.actions, CheckBoot) {
		return Check{Message: id.label + " has no measured boot to check."}
	}
	parts := c.has("attest.json")
	args := []string{"attest", "@" + id.name}
	if parts {
		args = []string{"attest", "-json", "@" + id.name}
	}
	r := c.plan(args...)
	if reason := c.unchanged(id); reason != "" {
		return Check{Message: reason}
	}
	switch {
	case parts && r.problem == "" && len(r.stdout) > 0:
		return bootParts(r, id)
	case r.problem != "" || r.exit != 0:
		return Check{Message: r.failure()}
	case parts:
		return Check{Message: incompatible}
	}
	// The reply is text, so only the exit status decides.
	return Check{OK: true, Message: "Scuro verified the TPM record of this boot and compared it with the installed image."}
}

// bootParts reads scuro attest -json. The parts prove different things, so a
// record with a valid signature alone is not a pass.
func bootParts(r result, id identity) Check {
	var reply struct {
		Schema int    `json:"schema_version"`
		Name   string `json:"name"`
		Quote  *struct {
			Instance string        `json:"instance"`
			Verified bool          `json:"verified"`
			Problems []displayText `json:"problems"`
		} `json:"quote"`
		Image *struct {
			Result   string        `json:"result"`
			Problems []displayText `json:"problems"`
			Name     displayText   `json:"name"`
			Manifest displayText   `json:"manifest"`
			Kernel   string        `json:"kernel"`
		} `json:"image"`
		Host struct {
			Policy      displayText `json:"policy"`
			KeyExchange displayText `json:"key_exchange"`
		} `json:"host"`
	}
	if json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.Name != id.name || reply.Quote == nil || reply.Image == nil {
		return Check{Message: incompatible}
	}
	quote, image := reply.Quote, reply.Image
	switch quote.Instance {
	case id.boot:
	case "": // the scuro command is newer than the services of this host
		if reasons := sentences(image.Problems); len(reasons) > 0 && r.exit != 0 {
			return Check{Message: strings.Join(reasons, " ")}
		}
		return Check{Message: incompatible}
	default:
		return Check{Message: "Scuro checked another boot of " + id.label + ". Refresh, then try again."}
	}
	record := Part{Name: "TPM Record", State: "passed", Value: "Verified", Detail: sentences(quote.Problems)}
	if !quote.Verified {
		record.State, record.Value = "failed", "Not verified"
	}
	compared := Part{Name: "Image", Detail: sentences(image.Problems)}
	switch image.Result {
	case "matched":
		compared.State, compared.Value = "passed", "Matches"
		if !quote.Verified { // nothing proves what a bad record says
			compared.State, compared.Value = "", "Matches the unverified record"
		}
	case "failed":
		compared.State, compared.Value = "failed", "Does not match"
	case "skipped":
		compared.Value = "Not compared"
	default:
		return Check{Message: incompatible}
	}
	if (quote.Verified && image.Result != "failed") != (r.exit == 0) {
		return Check{Message: incompatible}
	}
	ok := quote.Verified && image.Result == "matched"
	kernel := map[string]string{"": "From the image", "cpu": "CPU kernel of this host", "gpu": "GPU kernel of this host"}[image.Kernel]
	out := Check{OK: ok, Message: "Scuro verified the TPM record of this boot. The root filesystem and the kernel are the signed ones.", Parts: []Part{record, compared,
		{Name: "Kernel", Value: cmp.Or(kernel, "Unknown")},
		{Name: "Image Build", Value: cmp.Or(strings.TrimSpace(string(image.Name)+" "+short(string(image.Manifest))), "Unknown")},
		{Name: "Policy Now", Value: cmp.Or(short(string(reply.Host.Policy)), "Unknown")},
		{Name: "Key Exchange Now", Value: cmp.Or(string(reply.Host.KeyExchange), "Unknown")},
	}}
	if !ok {
		reasons := append(slices.Clone(record.Detail), compared.Detail...)
		if len(reasons) == 0 {
			reasons = []string{record.Name + ": " + record.Value + ". " + compared.Name + ": " + compared.Value + "."}
		}
		out.Message = strings.Join(reasons, " ")
	}
	return out
}

// short is the start of a hash, enough to compare two on screen.
func short(hash string) string {
	hash = strings.TrimPrefix(hash, "sha256:")
	return hash[:min(len(hash), 12)]
}

// sentences makes a sentence of each problem that Scuro lists.
func sentences(problems []displayText) []string {
	out := []string{}
	for _, p := range problems {
		text := []rune(string(p))
		if len(text) == 0 {
			continue
		}
		text[0] = unicode.ToUpper(text[0])
		out = append(out, strings.TrimSuffix(string(text), ".")+".")
	}
	return out
}

// logLines is how much of the console OpenLogs shows.
const logLines = "200"

// OpenLogs shows the end of the console of this machine in a terminal, and what
// follows until the machine stops. The text comes from the guest, so it stays
// out of the webview.
func (s *Session) OpenLogs(ref string) Launch {
	args := []string{"logs", "-n", logLines}
	if c, problem := s.scope(); problem == nil && c.has("logs.follow") {
		args = append(args, "-f")
	}
	return s.view(ref, Logs, true, args...)
}

// OpenConsole attaches a terminal to the serial console of a machine from an
// imported disk.
func (s *Session) OpenConsole(ref string) Launch {
	return s.view(ref, Console, false, "console")
}

// view opens a terminal for a command that names a hostname and not a boot, so
// it reads the list again first.
func (s *Session) view(ref string, action Action, stay bool, args ...string) Launch {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return Launch{Error: problem.Message}
	}
	if !slices.Contains(id.actions, action) {
		return Launch{Error: "This action is not available for " + id.label + "."}
	}
	if reason := c.unchanged(id); reason != "" {
		return Launch{Error: reason}
	}
	args = append(args, "@"+id.name)
	if stay {
		return c.opened(c.target.staying(args...), args)
	}
	return c.launch(args...)
}

// Forward is one background forward of this account: a listener on the host
// that leads to a port in a machine.
type Forward struct {
	Ref    string      `json:"ref"` // empty if Desktop cannot name it
	VM     displayText `json:"vm"`
	Port   displayText `json:"port"`
	State  displayText `json:"state"`
	Listen displayText `json:"listen"`
	// NeedsKey says if each request must have the key, and is nil if Scuro did
	// not say. Scuro keeps the path of the key out of its report.
	NeedsKey *bool `json:"needs_key"`
}

type forward struct{ name, port, listen string }

// identifyForwards completes the references of the list and keeps the values
// that a request needs. The key is not in a reference, because only one of the
// two lists has its path.
func identifyForwards(list []Forward) map[string]forward {
	known := map[string]forward{}
	for i := range list {
		if x := list[i].identify(); list[i].Ref != "" {
			known[list[i].Ref] = x
		}
	}
	return known
}

func (f *Forward) identify() forward {
	f.Ref = ""
	x := forward{string(f.VM), string(f.Port), string(f.Listen)}
	// A cleaned value that has this form is the original one.
	if _, ok := portNumber(x.port); ok && hostname.MatchString(x.name) {
		f.Ref = digest("forward", x.name, x.port, x.listen)
	}
	return x
}

func portNumber(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n > 0 && n < 65536 && strconv.Itoa(n) == s
}

// keyed is a forward with the path of its key, which is "-" without a key.
type keyed struct {
	Forward
	Key displayText `json:"key_file"`
}

// forwards reads the list again.
func (c scope) forwards() ([]keyed, string) {
	r := c.read("forward", "ls", "-json")
	var reply struct {
		Schema int     `json:"schema_version"`
		List   []keyed `json:"forwards"`
	}
	if r.problem != "" || r.exit != 0 || json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.List == nil {
		return nil, r.failure()
	}
	for i := range reply.List {
		reply.List[i].identify()
	}
	return reply.List, ""
}

// StopForward ends one forward of the latest read. Scuro names a forward by the
// machine and the port, so Desktop first checks that it is still the same one.
func (s *Session) StopForward(ref string) Outcome {
	s.mu.Lock()
	c, problem := s.selected()
	x, ok := s.forwards[ref]
	s.mu.Unlock()
	if problem != nil {
		return refuse(problem)
	}
	if !ok {
		return refuse(&Problem{kindGone, "This forward changed since the last read. Refresh, then try again."})
	}
	what := "the forward to " + x.name + ":" + x.port
	if busy := c.begin(what); busy != nil {
		return refuse(busy)
	}
	listed := func(f keyed) bool { return f.Ref == ref }
	now, unread := c.forwards()
	if unread == "" && !slices.ContainsFunc(now, listed) {
		unread = "Scuro no longer lists " + what + ", or another one replaced it."
	}
	if unread != "" {
		s.end()
		return Outcome{Status: rejected, Message: "Nothing changed. " + unread}
	}
	r := c.write("forward", "stop", x.name, x.port)
	if r.unstarted {
		return Outcome{Status: rejected, Message: r.problem}
	}
	if r.problem == "" && r.exit == 0 {
		return Outcome{Status: done, Message: "T" + what[1:] + " stopped."}
	}
	if now, unread = c.forwards(); unread == "" && r.problem == "" && slices.ContainsFunc(now, listed) {
		return Outcome{Status: rejected, Message: "T" + what[1:] + " still runs. " + r.failure()}
	}
	return Outcome{Status: unknown, Message: "The result is not confirmed. Refresh and look for " + what + " before you try again. " + r.failure()}
}

// lowestPort is the first port that an ordinary account can listen on.
const lowestPort = 1024

// AddForward starts a background forward from a port on the loopback address
// of the host to a port in this machine. Scuro makes a key for it, and each
// request needs that key.
func (s *Session) AddForward(ref string, port, local int) Outcome {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return refuse(problem)
	}
	switch {
	case !id.opens(port):
		return refuse(&Problem{kindRetry, closedPort(id)})
	case local < lowestPort || local > 65535:
		return refuse(&Problem{kindRetry, fmt.Sprintf("Enter a port on this host from %d to 65535.", lowestPort)})
	}
	if busy := c.begin(id.label); busy != nil {
		return refuse(busy)
	}
	target, listen := id.name+":"+strconv.Itoa(port), net.JoinHostPort("127.0.0.1", strconv.Itoa(local))
	to := func(f keyed) bool { return string(f.VM)+":"+string(f.Port) == target }
	var (
		wg        sync.WaitGroup
		reason    string
		now       []keyed
		fwdReason string
	)
	wg.Go(func() { reason = c.unchanged(id) })
	wg.Go(func() { now, fwdReason = c.forwards() })
	wg.Wait()
	if reason == "" {
		reason = fwdReason
		// Scuro allows one background forward to a port of a machine.
		if reason == "" && slices.ContainsFunc(now, to) {
			reason = "A forward to " + target + " exists."
		} else if reason == "" && slices.ContainsFunc(now, func(f keyed) bool { return strings.HasSuffix(string(f.Listen), ":"+strconv.Itoa(local)) }) {
			reason = "Another forward uses port " + strconv.Itoa(local) + " on this host."
		}
	}
	if reason != "" {
		s.end()
		return Outcome{Status: rejected, Message: "Nothing was added. " + reason}
	}
	r := c.write("forward", "-d", "-listen", listen, "@"+id.name, strconv.Itoa(port))
	if r.unstarted {
		return Outcome{Status: rejected, Message: r.problem}
	}
	// The reply is only text. The list says what runs now.
	now, unread := c.forwards()
	i := slices.IndexFunc(now, to)
	switch {
	case unread != "":
		reason = unread
	case i >= 0 && r.problem == "" && r.exit == 0 && string(now[i].Listen) == listen && now[i].Key != "" && now[i].Key != "-":
		return Outcome{Status: done, Message: "The forward from " + listen + " to " + target + " runs. Its key is in " + string(now[i].Key) + "."}
	case i < 0 && r.problem == "" && r.exit != 0:
		return Outcome{Status: rejected, Message: "The forward did not start. " + r.failure()}
	case r.problem != "" || r.exit != 0:
		reason = r.failure()
	}
	return Outcome{Status: unknown, Message: strings.TrimSpace("The result is not confirmed. Refresh and look for a forward to " + target + " before you try again. " + reason)}
}
