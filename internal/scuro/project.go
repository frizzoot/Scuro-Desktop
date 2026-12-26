package scuro

import (
	"encoding/json"
	"slices"
)

// Projects are the personal projects with their checks. Issues are the
// projects that Scuro did not read, so the list can be short of them.
type Projects struct {
	List   []Project     `json:"list"`
	Issues []displayText `json:"issues"`
}

// Project is one group of machines and the check of its policies. The path
// of its file stays in Go.
type Project struct {
	Ref  string      `json:"ref"` // a stable key, not for a command
	Name displayText `json:"name"`
	// Status is Pass, Fail, Incomplete or Invalid, or Unknown when the
	// reply is not clear. Only Pass means that every rule was checked.
	Status  displayText `json:"status"`
	Reason  string      `json:"reason"` // why it is Incomplete
	Problem displayText `json:"problem"`
	Members []Member    `json:"members"`
	Routes  int         `json:"routes"`
	Checks  []Rule      `json:"checks"`

	path string // empty if it cannot be passed to Scuro
}

type Member struct {
	Name    displayText `json:"name"`
	Kind    string      `json:"kind"` // vm or file
	File    displayText `json:"file"`
	Problem displayText `json:"problem"`
}

// Rule compares one route, or the host commands of one member, with what
// the policies allow.
type Rule struct {
	Check  string      `json:"check"` // route or host_exec
	From   displayText `json:"from"`
	To     displayText `json:"to"`
	Port   int         `json:"port"`
	Listed bool        `json:"listed"`
	Found  displayText `json:"found"`
	Result displayText `json:"result"`
	Note   displayText `json:"note"`
}

// projects reads the list with its checks. Scuro exits 1 with a complete
// reply when it lists issues.
func projects(r result) (*Projects, string) {
	var reply struct {
		Schema   int `json:"schema_version"`
		Projects []struct {
			Project
			Path string `json:"path"`
		} `json:"projects"`
		Issues []displayText `json:"issues"`
	}
	if r.problem != "" || (r.exit != 0 && r.exit != 1) || len(r.stdout) == 0 {
		return nil, r.failure()
	}
	if json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.Projects == nil || reply.Issues == nil ||
		(r.exit == 0) != (len(reply.Issues) == 0) {
		return nil, incompatible
	}
	out := &Projects{List: []Project{}, Issues: reply.Issues}
	for _, row := range reply.Projects {
		p := row.Project
		if p.Name == "" || p.Members == nil || p.Checks == nil {
			return nil, incompatible
		}
		p.Ref = digest("project", row.Path, p.Name)
		p.Status = p.status()
		if usablePath(row.Path) {
			p.path = row.Path
		}
		out.List = append(out.List, p)
	}
	return out, ""
}

// status never lets a partly read project look like one that passed.
func (p Project) status() displayText {
	switch p.Status {
	case "Fail", "Incomplete", "Invalid":
		return p.Status
	case "Pass":
		if len(p.Members) != 0 && p.Problem == "" &&
			!slices.ContainsFunc(p.Members, func(m Member) bool { return m.Problem != "" }) &&
			!slices.ContainsFunc(p.Checks, func(c Rule) bool { return c.Result != "Pass" }) {
			return "Pass"
		}
	}
	return "Unknown"
}
