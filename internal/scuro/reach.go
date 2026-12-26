package scuro

import (
	"encoding/json"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
)

// Check is the answer to one question that changes nothing.
type Check struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// portAnswers are the codes of scuro forward check.
var portAnswers = map[string]string{
	"ok":                  "A program in the machine accepted the connection.",
	"denied":              "Scuro refused the connection. The rules in force do not open this port to the host.",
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
// The reply is text, so only the exit status decides.
func (s *Session) CheckBoot(ref string) Check {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return Check{Message: problem.Message}
	}
	if !slices.Contains(id.actions, CheckBoot) {
		return Check{Message: id.label + " has no measured boot to check."}
	}
	r := c.plan("attest", "@"+id.name)
	if reason := c.unchanged(id); reason != "" {
		return Check{Message: reason}
	}
	if r.problem != "" || r.exit != 0 {
		return Check{Message: r.failure()}
	}
	return Check{OK: true, Message: "Scuro verified the TPM record of this boot and compared it with the installed image."}
}

// logLines is how much of the console OpenLogs shows.
const logLines = "200"

// OpenLogs shows the end of the console of this machine in a terminal. The
// text comes from the guest, so it stays out of the webview.
func (s *Session) OpenLogs(ref string) Launch {
	return s.view(ref, Logs, true, "logs", "-n", logLines)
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
	reason := c.unchanged(id)
	if reason == "" {
		var now []keyed
		now, reason = c.forwards()
		// Scuro allows one background forward to a port of a machine.
		if slices.ContainsFunc(now, to) {
			reason = "A forward to " + target + " exists."
		} else if slices.ContainsFunc(now, func(f keyed) bool { return strings.HasSuffix(string(f.Listen), ":"+strconv.Itoa(local)) }) {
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
