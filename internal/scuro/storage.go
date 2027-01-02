package scuro

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// storage is one vault or disk of a machine, or one installed image. A vault
// and a disk have the hostname of the machine. Only the ID tells one from a
// later one with the same name. The ID of an image is the digest of its
// manifest.
type storage struct {
	ref    string // empty when the row cannot be named safely
	kind   string
	name   string
	id     string
	keep   string // why Desktop does not delete it, or ""
	mib    int
	bytes  uint64
	sealed bool
	image  displayText // of a disk, or the one that a vault was last started with
	disk   bool        // an image that holds an imported disk
	owner  displayText // the user who signed an image, or ""
	// damaged: Scuro reported a problem with the record or its files. A
	// deletion that failed halfway can cause one.
	damaged bool
}

const (
	vaultKind = "vault"
	diskKind  = "disk"
	imageKind = "image"
)

func (x storage) label() string {
	if x.kind == imageKind {
		return "the image " + x.name
	}
	return "the " + x.kind + " of " + x.name
}

// remove is the command that deletes this one and no other.
func (x storage) remove() []string {
	guard := "-id"
	if x.kind == imageKind {
		guard = "-manifest"
	}
	return []string{x.kind, "rm", "-y", guard, x.id, x.name}
}

// storageID is Scuro's form of an ID. One that looks like an option never
// reaches the CLI. Never send an empty one: scuro vault rm accepts it and
// then checks nothing.
var (
	storageID = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$`)
	imageID   = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	imageName = regexp.MustCompile(`^[a-z0-9_][a-z0-9._-]{0,63}$`)
)

type vaultRecord struct {
	Vault
	ID   string `json:"id"`
	Boot struct {
		Image displayText `json:"image"`
	} `json:"boot"`
}

type diskRecord struct {
	Disk
	ID string `json:"id"`
}

type imageRecord struct {
	Image
	ID string `json:"manifest"`
}

func (r imageRecord) storage() storage {
	return storage{kind: imageKind, name: string(r.Name), id: r.ID, bytes: r.Bytes, disk: r.Boot == "disk", owner: r.Owner, damaged: r.Error != ""}
}

func (r vaultRecord) storage() storage {
	x := storage{kind: vaultKind, name: string(r.Name), id: r.ID, mib: r.Size, sealed: r.Mode == "sealed", image: r.Boot.Image, damaged: r.Error != ""}
	switch {
	case x.damaged:
		x.keep = "Scuro reported a problem with this vault. It can still contain data, and deleting it does not solve the problem."
	case r.InUse:
		x.keep = "This vault is attached to a running machine. Stop the machine first."
	case r.Busy:
		x.keep = "Another operation uses this vault. Wait for it to finish, then refresh."
	}
	return x
}

func (r diskRecord) storage() storage {
	x := storage{kind: diskKind, name: string(r.Name), id: r.ID, bytes: r.Bytes, image: r.Image, damaged: r.Unreadable}
	switch {
	case x.damaged:
		x.keep = "Scuro cannot read the record of this disk. It can still contain data, and deleting it does not solve the problem."
	case r.InUse:
		x.keep = "This disk is attached to a running machine. Stop the machine first."
	}
	return x
}

// identifyStorage completes the references and the reasons of one list. A
// cleaned name that has the form of a hostname is the original name.
func identifyStorage(list []storage) []storage {
	seen := map[string]int{}
	for _, x := range list {
		seen[x.name]++
	}
	for i := range list {
		x := &list[i]
		validName, validID := hostname.MatchString(x.name), storageID.MatchString(x.id)
		if x.kind == imageKind {
			validName, validID = imageName.MatchString(x.name), imageID.MatchString(x.id)
		}
		if !validName || seen[x.name] != 1 {
			x.keep = "Desktop cannot identify this " + x.kind + "."
			continue
		}
		x.ref = digest(x.kind, x.name, x.id)
		if x.keep == "" && !validID {
			x.keep = "Scuro reported no usable ID for this " + x.kind + ", so Desktop cannot confirm which one it would delete. " + x.terminal()
		}
	}
	return list
}

// terminal is the way out without an ID. Only a Scuro from before the ID of an
// image reports no size either.
func (x storage) terminal() string {
	if x.kind == imageKind && x.id == "" && x.bytes == 0 {
		return "Update Scuro on this host, then refresh."
	}
	return "To delete it, use this command in a terminal: scuro " + x.kind + " rm " + x.name
}

// usedBy is why an image has to stay for the machines of this account, or "".
func (x storage) usedBy(vms []Machine) string {
	users := []string{}
	for _, m := range vms {
		if m.Image == x.name {
			users = append(users, cmp.Or(m.Label, m.Name))
		}
	}
	switch len(users) {
	case 0:
		return ""
	case 1:
		return "The machine " + users[0] + " uses this image. Remove it first."
	}
	return "These machines use this image: " + strings.Join(users, ", ") + ". Remove them first."
}

// signedByAnother is why user cannot delete an image, or "". Scuro refuses it
// too, but a reason is better than a button that never works.
func (x storage) signedByAnother(user string, uid int) string {
	if x.owner == "" || string(x.owner) == user || uid == 0 {
		return ""
	}
	return "The user " + string(x.owner) + " signed this image. Only that user or root can delete it."
}

// storages gives each row of the report its reference and its reason.
func storages(vaults []vaultRecord, disks []diskRecord, images []imageRecord, vms []Machine, inv *Inventory) {
	inv.storage = map[string]storage{}
	inv.Vaults, inv.Disks, inv.Images = nil, nil, nil // a missing list is not an empty one
	keep := func(list []storage) []storage {
		for _, x := range identifyStorage(list) {
			if x.ref != "" {
				inv.storage[x.ref] = x
			}
		}
		return list
	}
	if vaults != nil {
		inv.Vaults = make([]Vault, len(vaults))
		for i, x := range keep(convert(vaults, vaultRecord.storage)) {
			inv.Vaults[i] = vaults[i].Vault
			inv.Vaults[i].Ref, inv.Vaults[i].Keep = x.ref, x.keep
		}
	}
	if disks != nil {
		inv.Disks = make([]Disk, len(disks))
		for i, x := range keep(convert(disks, diskRecord.storage)) {
			inv.Disks[i] = disks[i].Disk
			inv.Disks[i].Ref, inv.Disks[i].Keep = x.ref, x.keep
		}
	}
	if images != nil {
		inv.Images = make([]Image, len(images))
		for i, x := range keep(convert(images, imageRecord.storage)) {
			inv.Images[i] = images[i].Image
			inv.Images[i].Ref, inv.Images[i].Keep = x.ref, x.keep
			inv.Images[i].describe()
			if x.keep == "" && inv.UID != nil {
				inv.Images[i].Keep = cmp.Or(x.signedByAnother(string(inv.User), *inv.UID), x.usedBy(vms))
			}
		}
	}
}

func convert[R any](rows []R, f func(R) storage) []storage {
	out := make([]storage, len(rows))
	for i, r := range rows {
		out[i] = f(r)
	}
	return out
}

// stored reads one list again.
func (c scope) stored(kind string) ([]storage, string) {
	r := c.read(kind, "ls", "-json")
	var reply struct {
		Schema int           `json:"schema_version"`
		Vaults []vaultRecord `json:"vaults"`
		Disks  []diskRecord  `json:"disks"`
		Images []imageRecord `json:"images"`
	}
	if r.problem != "" || r.exit != 0 || json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 {
		return nil, r.failure()
	}
	var list []storage
	switch {
	case kind == vaultKind && reply.Vaults != nil:
		list = convert(reply.Vaults, vaultRecord.storage)
	case kind == diskKind && reply.Disks != nil:
		list = convert(reply.Disks, diskRecord.storage)
	case kind == imageKind && reply.Images != nil:
		list = convert(reply.Images, imageRecord.storage)
	default:
		return nil, r.failure()
	}
	return identifyStorage(list), ""
}

// storedAs returns the row with this name, or nil when it is not listed.
func (c scope) storedAs(kind, name string) (*storage, string) {
	list, unread := c.stored(kind)
	if unread != "" {
		return nil, unread
	}
	if i := slices.IndexFunc(list, func(x storage) bool { return x.name == name }); i >= 0 {
		return &list[i], ""
	}
	return nil, ""
}

// Deletion is the reviewed deletion of one vault, disk or image.
type Deletion struct {
	Error string `json:"error"` // no review: the reason
	Token string `json:"token"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`

	Size   int         `json:"mib"`
	Bytes  uint64      `json:"bytes"`
	Sealed bool        `json:"sealed"` // a vault with a key, which goes too
	Image  displayText `json:"image"`
	// Machine is the label of the saved machine with this hostname, or "".
	Machine string `json:"machine"`
	// Use says if the policy of that machine has a vault: "yes", "no" or
	// "unknown". Without a machine it is "".
	Use string `json:"use"`

	// Of an image: the vaults and disks that need it, by hostname, and
	// whether it holds an imported disk, which Scuro cannot build again.
	Vaults   []string `json:"vaults"`
	Disks    []string `json:"disks"`
	Imported bool     `json:"imported"`
	// Unknown are the vaults and disks that Scuro could not read.
	Unknown []string `json:"unknown"`

	gen         int
	storage     storage
	fingerprint string
}

// PreviewDelete reads the vault, disk or image again and looks for machines
// that use it. It changes nothing.
func (s *Session) PreviewDelete(ref string) Deletion {
	s.mu.Lock()
	c, problem := s.selected()
	x, ok := s.storage[ref]
	s.mu.Unlock()
	if problem != nil {
		return Deletion{Error: problem.Message}
	}
	if !ok {
		return Deletion{Error: "This item changed since the last read. Refresh and review it again."}
	}
	d := c.deletion(x)
	if d.Error == "" && !s.keepDeletion(c, &d) {
		return Deletion{Error: "Another host was selected."}
	}
	return d
}

// keepDeletion makes d the one review that Delete accepts.
func (s *Session) keepDeletion(c scope, d *Deletion) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return false
	}
	d.gen, d.Token = c.gen, d.fingerprint
	s.deleting = d
	return true
}

func (c scope) deletion(x storage) Deletion {
	now, unread := c.storedAs(x.kind, x.name)
	switch {
	case unread != "":
		return Deletion{Error: unread}
	case now == nil:
		// Scuro gives the same answer for absent, foreign and unreadable.
		return Deletion{Error: "Scuro no longer lists " + x.label() + " for this account."}
	case now.keep != "":
		return Deletion{Error: now.keep}
	case now.ref != x.ref:
		return Deletion{Error: "Another " + x.kind + " replaced " + x.label() + ". Refresh and review it again."}
	}
	if x.kind == imageKind {
		return c.imageDeletion(*now)
	}
	id, m, unread := c.find(x.name)
	if unread != "" {
		return Deletion{Error: "Desktop could not check which machine uses this " + x.kind + ". " + unread}
	}
	d := Deletion{Kind: x.kind, Name: x.name, Size: now.mib, Bytes: now.bytes, Sealed: now.sealed, Image: now.image, storage: *now}
	owner := ""
	if id != nil {
		if id.state != "stopped" {
			return Deletion{Error: id.label + " is " + id.state + " now. Stop the machine first."}
		}
		d.Machine, d.Use, owner = id.label, "unknown", id.ref
		if m.Spec != nil {
			d.Use = "no"
			if m.Spec.Vault > 0 {
				d.Use = "yes"
			}
		}
	}
	d.fingerprint = digest("delete", now.ref, now.mib, now.bytes, now.sealed, now.image, owner, d.Machine, d.Use)
	return d
}

// imageDeletion looks for everything that needs the image. Scuro refuses the
// deletion too while a saved machine of any user has it.
func (c scope) imageDeletion(x storage) Deletion {
	d := Deletion{Kind: x.kind, Name: x.name, Bytes: x.bytes, Imported: x.disk, Vaults: []string{}, Disks: []string{}, Unknown: []string{}, storage: x}
	if reason := x.signedByAnother(c.target.User, c.target.UID); reason != "" {
		return Deletion{Error: reason}
	}
	var (
		wg       sync.WaitGroup
		vms      []Machine
		vmUnread string
		vaults   []storage
		vaultErr string
		disks    []storage
		diskErr  string
	)
	wg.Go(func() { vms, _, vmUnread = machines(c.read("ps", "-a", "-json")) })
	wg.Go(func() { vaults, vaultErr = c.stored(vaultKind) })
	wg.Go(func() { disks, diskErr = c.stored(diskKind) })
	wg.Wait()
	if vmUnread != "" {
		return Deletion{Error: "Desktop could not check which machines use this image. " + vmUnread}
	}
	if reason := x.usedBy(vms); reason != "" {
		return Deletion{Error: reason}
	}
	for _, check := range []struct {
		kind   string
		list   []storage
		unread string
	}{
		{vaultKind, vaults, vaultErr},
		{diskKind, disks, diskErr},
	} {
		if check.unread != "" {
			return Deletion{Error: "Desktop could not check which " + check.kind + "s need this image. " + check.unread}
		}
		for _, y := range check.list {
			switch {
			case y.damaged && y.image == "":
				d.Unknown = append(d.Unknown, y.label())
			case string(y.image) != x.name:
			case check.kind == vaultKind:
				d.Vaults = append(d.Vaults, y.name)
			default:
				d.Disks = append(d.Disks, y.name)
			}
		}
	}
	d.fingerprint = digest("delete", x.ref, x.bytes, x.disk, x.damaged, d.Vaults, d.Disks, d.Unknown)
	return d
}

// Delete deletes the reviewed vault, disk or image. It reviews again first, and
// Scuro refuses the request if the ID belongs to another one.
func (s *Session) Delete(token string) Outcome {
	s.mu.Lock()
	if s.deleting == nil || s.deleting.Token != token || s.deleting.gen != s.gen || s.target == nil {
		s.mu.Unlock()
		return refuse(&Problem{kindRetry, "This review is no longer current. Review the deletion again."})
	}
	reviewed := *s.deleting
	c := scope{s, s.gen, s.ctx, *s.target, s.features}
	s.mu.Unlock()
	x := reviewed.storage
	if busy := c.begin(x.label()); busy != nil {
		return refuse(busy)
	}
	again := c.deletion(x)
	if again.Error != "" {
		s.end()
		return Outcome{Status: rejected, Message: "Nothing was deleted. " + again.Error}
	}
	if again.fingerprint != reviewed.fingerprint {
		s.end()
		if !s.keepDeletion(c, &again) {
			return refuse(&Problem{kindRetry, "Another host was selected."})
		}
		what := " or its machine changed"
		if x.kind == imageKind {
			what = " or what needs it changed"
		}
		return Outcome{Status: changed, Message: "The " + x.kind + what + " since the review. Review it again.", Deletion: &again}
	}
	s.mu.Lock()
	if s.deleting != nil && s.deleting.Token == token {
		s.deleting = nil // one review, one request
	}
	s.mu.Unlock()
	return c.deleted(x, c.write(x.remove()...))
}

// deleted interprets the exit status, because the reply is only text. After
// any other result, it looks for the vault, disk or image.
func (c scope) deleted(x storage, r result) Outcome {
	if r.unstarted {
		return Outcome{Status: rejected, Message: r.problem}
	}
	name, one := "The "+strings.TrimPrefix(x.label(), "the "), "A "+x.kind+" of "+x.name
	if x.kind == imageKind {
		one = "An image named " + x.name
	}
	if r.problem == "" && r.exit == 0 {
		return Outcome{Status: done, Message: name + " was deleted."}
	}
	reason := " " + r.failure()
	now, unread := c.storedAs(x.kind, x.name)
	switch {
	case unread != "":
		return Outcome{Status: unknown, Message: "The result is not confirmed. Refresh and look for " + x.label() + " before you try again." + reason}
	case now == nil:
		return Outcome{Status: unknown, Message: name + " is no longer listed, but Scuro did not confirm the deletion." + reason}
	case r.problem == "" && now.ref == x.ref && now.damaged == x.damaged:
		return Outcome{Status: rejected, Message: "Nothing was deleted." + reason}
	}
	return Outcome{Status: unknown, Message: "The result is not confirmed. " + one + " is still listed. Review it before you try again." + reason}
}
