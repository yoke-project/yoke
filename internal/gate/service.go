package gate

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yoke-project/yoke/internal/version"
)

// SocketCeiling is the longest Unix domain socket path the kernel binds: 108 bytes with the terminator.
const SocketCeiling = 107

// ObjectNameCeiling is the longest name a host-wide object may carry: a filename's limit.
const ObjectNameCeiling = 255

// SubscriberWidth bounds the one path component nobody declares, a subscriber's identity: the digits of
// a 64-bit counter. A counter can be budgeted for, and a name a client chose cannot.
const SubscriberWidth = 20

// ManifestPath is where the service form finds a plugin's Manifest in the scanned directory.
func ManifestPath(dir, plugin string) string { return filepath.Join(dir, plugin, "manifest.yaml") }

// BundleManifestPath is where a bundle holds a plugin's Manifest: `manifests/<plugin>.yaml`.
func BundleManifestPath(dir, plugin string) string { return filepath.Join(dir, plugin+".yaml") }

// crossDocument is phase 3: each plugin unit against its Manifest, needs against bindings in both
// directions. A Manifest the document names is checked, and what it refuses refuses the deployment.
func (c *checker) crossDocument() bool {
	if c.in.Manifests == "" {
		return false
	}
	c.manifests = map[string]*Manifest{}
	checked := map[string]bool{}
	for _, name := range c.deployment.Order {
		u := c.deployment.Units[name]
		if u.Kind != "plugin" {
			continue
		}
		path := ManifestPath(c.in.Manifests, u.Plugin)
		if c.doc.Kind == Descriptor {
			path = BundleManifestPath(c.in.Manifests, u.Plugin)
		}
		if !checked[u.Plugin] {
			checked[u.Plugin] = true
			if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
				c.refuse("plugin.manifest.missing", fmt.Sprintf("units.%s.plugin", name), "the unit %s names the plugin %s, and this host has no Manifest for it at %s", name, u.Plugin, path)
				continue
			}
			report, m := CheckManifest(Read(path, Composition))
			for _, f := range report.Findings {
				c.report.Findings = append(c.report.Findings, f)
			}
			if m != nil {
				c.manifests[u.Plugin] = m
			}
		}
	}
	for _, name := range c.deployment.Order {
		if u := c.deployment.Units[name]; u.Kind == "plugin" {
			if m := c.manifests[u.Plugin]; m != nil {
				c.bindings(u, m)
			}
		}
	}
	c.unitCycles()
	return true
}

// unitBindings are the units a plugin unit's unit needs are bound to, by need, for the units whose
// Manifest was read.
func (c *checker) unitBindings(u Unit) map[string]string {
	out := map[string]string{}
	if m := c.manifests[u.Plugin]; u.Kind == "plugin" && m != nil {
		for _, n := range m.Needs {
			if bound, there := u.Bind[n.Key()]; n.Class == "unit" && there {
				out[n.Name] = bound
			}
		}
	}
	return out
}

// unitCycles refuses a set of unit-need bindings that closes a cycle, depends_on edges counted with them:
// each unit on it would wait for itself.
func (c *checker) unitCycles() {
	d := c.deployment
	edges := map[string][]string{}
	viaNeed := map[[2]string]bool{}
	for _, name := range d.Order {
		u := d.Units[name]
		edges[name] = append(edges[name], u.DependsOn...)
		for _, bound := range c.unitBindings(u) {
			edges[name] = append(edges[name], bound)
			viaNeed[[2]string{name, bound}] = true
		}
	}
	state := map[string]int{} // 0 unseen, 1 on the path, 2 done
	var path []string
	reported := false
	var walk func(string)
	walk = func(n string) {
		if reported {
			return
		}
		state[n] = 1
		path = append(path, n)
		for _, next := range edges[n] {
			if _, there := d.Units[next]; !there {
				continue
			}
			if state[next] == 1 {
				start := slices.Index(path, next)
				cycle := append(slices.Clone(path[start:]), next)
				need := false
				for i := 0; i+1 < len(cycle); i++ {
					need = need || viaNeed[[2]string{cycle[i], cycle[i+1]}]
				}
				if need {
					c.refuse("bind.unit.cycle", joined("units", next), "the units %s use one another in a cycle, and each would wait for itself", strings.Join(cycle, " → "))
					reported = true
					return
				}
				continue
			}
			if state[next] == 0 {
				walk(next)
			}
		}
		path = path[:len(path)-1]
		state[n] = 2
	}
	for _, name := range d.Order {
		if state[name] == 0 {
			walk(name)
		}
	}
}

// unitBinding checks a unit need's binding: a Plugin unit of this document, declaring every question and
// stream the need uses.
func (c *checker) unitBinding(u Unit, m *Manifest, need, bound, at string) {
	target, there := c.deployment.Units[bound]
	switch {
	case !there:
		c.refuse("bind.unit.unknown", at, "the unit %s binds its need %s to %s, and no unit is named %s", u.Name, need, bound, bound)
		return
	case target.Kind != "plugin":
		c.refuse("bind.unit.kind", at, "the unit %s binds its need %s to %s, which is of kind %s and answers nothing: only a Plugin unit meets a unit need", u.Name, need, bound, target.Kind)
		return
	}
	other := c.manifests[target.Plugin]
	if other == nil {
		return
	}
	var streams []string
	for _, s := range other.Streams {
		streams = append(streams, s.ID)
	}
	use := m.Uses[need]
	for _, q := range use.Questions {
		if !slices.Contains(other.Queries, q) {
			c.refuse("bind.unit.undeclared", at, "the unit %s uses the question %s of %s, which %s does not declare", u.Name, q, bound, other.ID)
		}
	}
	for _, s := range use.Streams {
		if !slices.Contains(streams, s) {
			c.refuse("bind.unit.undeclared", at, "the unit %s uses the stream %s of %s, which %s does not declare", u.Name, s, bound, other.ID)
		}
	}
}

// bindings joins a plugin unit's binding to what its Manifest needs: every need but a secret is bound,
// nothing is bound that is not needed, a secret is never bound, and every reference resolves — a binding
// against the unit's own and its Manifest's needs, a parameter as in any unit.
func (c *checker) bindings(u Unit, m *Manifest) {
	at := fmt.Sprintf("units.%s.bind", u.Name)
	needs := map[string]Need{}
	for _, n := range m.Needs {
		needs[n.Key()] = n
		bound, there := u.Bind[n.Key()]
		if !there && (n.Class == "device" || n.Class == "unit") {
			c.refuse("unit.needs.unbound", at, "the plugin %s needs %s, and the unit %s binds nothing to %s", m.ID, written(n), u.Name, n.Key())
		}
		if there && n.Class == "unit" {
			c.unitBinding(u, m, n.Name, bound, joined(at, n.Key()))
		}
	}
	for _, key := range sortedKeys(u.Bind) {
		n, needed := needs[key]
		if !needed {
			c.refuse("bind.undeclared", joined(at, key), "the unit %s binds %s, which the Manifest of %s never declares: the composing document cannot widen what it asked for", u.Name, key, m.ID)
			continue
		}
		c.unbindable(n, joined(at, key))
	}
	check := func(value, location string) {
		for _, match := range reference.FindAllStringSubmatch(value, -1) {
			key, isBind := strings.CutPrefix(match[1], "bind.")
			if isBind {
				if _, bound := u.Bind[key]; bound {
					continue
				}
				if n, needed := needs[key]; needed && materialised(n) {
					continue
				}
			} else if c.declared(u.Name, match[1]) {
				// A parameter resolves for a plugin unit as for any unit: in its group, then in shared.
				continue
			}
			c.refuse("substitution.unresolved", location, "the reference %s in the unit %s resolves in neither scope", match[0], u.Name)
		}
	}
	for i, a := range u.Args {
		check(a, fmt.Sprintf("units.%s.args.%d", u.Name, i))
	}
	for _, k := range sortedKeys(u.Env) {
		check(u.Env[k], fmt.Sprintf("units.%s.env.%s", u.Name, k))
	}
	for _, k := range sortedKeys(u.Bind) {
		check(u.Bind[k], fmt.Sprintf("units.%s.bind.%s", u.Name, k))
	}
}

func written(n Need) string {
	if n.Name != "" {
		return n.Class + ":" + n.Name
	}
	return n.Class
}

// component checks the executable of the unit name, at where in the document: there, executable, and of
// the digest a descriptor states for it. A finding names it as shown.
func (c *checker) component(executable, shown, where, name string, u Unit) {
	location := joined("units", name)
	info, err := os.Stat(executable)
	switch {
	case err != nil:
		c.refuse("component.missing", where, "the executable %s of the unit %s is not there", shown, name)
	case !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0:
		c.refuse("component.not_executable", where, "the executable %s of the unit %s is there and cannot be executed", shown, name)
	case c.doc.Kind == Descriptor && u.Digest != "":
		if got, err := fileDigest(executable); err != nil {
			c.refuse("component.missing", where, "the executable %s of the unit %s cannot be read: %v", shown, name, err)
		} else if got != u.Digest {
			c.refuse("component.digest", joined(location, "digest"), "the executable %s of the unit %s is %s, and the descriptor states %s", shown, name, got, u.Digest)
		}
	}
}

// projectComponents is what phase 4 checks while composing: the components a descriptor names are the
// project's and not the host's, at the path each `exec` names beside the descriptor, and they are the
// files the bundle will carry. Nothing else of the host is checked, and the phase is named as not run.
func (c *checker) projectComponents() {
	if c.doc.Kind != Descriptor || c.deployment == nil {
		return
	}
	dir := filepath.Dir(c.doc.Path)
	for _, name := range c.deployment.Order {
		if u := c.deployment.Units[name]; u.Exec != "" {
			c.component(filepath.Join(dir, u.Exec), u.Exec, joined(joined("units", name), "exec"), name, u)
		}
	}
}

// hostFacts is phase 4: what the host that will run the deployment must hold. It is not run while
// composing, where the host in hand is not the target.
func (c *checker) hostFacts() bool {
	if c.in.Moment == Composing {
		c.projectComponents()
		return false
	}
	h := c.in.Host
	if h == nil {
		return false
	}
	at := func(marks ...Moment) bool { return slices.Contains(marks, c.in.Moment) }
	longest, longestPath := 0, ""
	longestLabel := ""
	fits := func(path string) {
		if len(path) > longest {
			longest, longestPath = len(path), path
		}
	}
	for _, name := range []string{"plugin.sock", "operator.sock", "shell.sock"} {
		fits(filepath.Join(h.RuntimeRoot, name))
	}
	for _, name := range c.deployment.Order {
		u := c.deployment.Units[name]
		location := joined("units", name)
		needs := u.Needs
		executable, where := u.Exec, joined(location, "exec")
		if u.Kind == "plugin" {
			executable, where = filepath.Join(h.Executables, u.Plugin), joined(location, "plugin")
			if m := c.manifests[u.Plugin]; m != nil {
				needs = m.Needs
				for _, s := range m.Streams {
					id := s.ID
					if s.Family {
						// A family's member is measured at its longest: the family, a dot and the widest key.
						id = Member(s.ID, strings.Repeat("k", KeyWidth))
					}
					// A stream that tolerates loss may be carried on a ring, whose label derives from the
					// instance, the unit and the stream.
					if label := "yoke-" + h.Instance + "-" + name + "-" + id; s.ToleratesLoss && len(label) > len(longestLabel) {
						longestLabel = label
					}
					fits(filepath.Join(h.RuntimeRoot, "plugins", name, "streams", id+".sock"))
					fits(filepath.Join(h.RuntimeRoot, "plugins", name, "subscribers", id, strings.Repeat("0", SubscriberWidth)))
				}
			}
		}
		fits(filepath.Join(h.RuntimeRoot, "plugins", name+".sock"))
		for need := range c.unitBindings(u) {
			fits(filepath.Join(h.RuntimeRoot, "needs", name, need+".sock"))
		}
		if c.doc.Kind == Descriptor {
			// A descriptor names every program, a Plugin's included, inside its bundle.
			executable, where = "", joined(location, "exec")
			if u.Exec != "" {
				executable = filepath.Join(h.Bundle, u.Exec)
			}
		}
		if executable != "" && at(Installing, Creating, Starting) {
			c.component(executable, executable, where, name, u)
		}
		if m := c.manifests[u.Plugin]; u.Kind == "plugin" && u.ManifestDigest != "" && m != nil && at(Installing, Creating, Starting) {
			if got, err := fileDigest(m.Path); err == nil && got != u.ManifestDigest {
				c.refuse("plugin.manifest.digest", joined(location, "manifest_digest"), "the Manifest %s of the plugin %s is %s, and the unit %s states %s", m.Path, u.Plugin, got, name, u.ManifestDigest)
			}
		}
		for _, n := range needs {
			switch {
			case n.Class == "device" && at(Creating, Starting):
				path, bound := u.Bind[n.Key()]
				if !bound || hasReference(path) {
					continue
				}
				if _, err := os.Stat(path); err != nil {
					c.refuse("path.missing", joined(joined(location, "bind"), n.Key()), "the unit %s binds %s to %s, which does not exist on this host", name, n.Key(), path)
				}
			case n.Class == "secret" && at(Starting):
				path := SecretPath(h.StateDir, n.Name, c.manifests[u.Plugin].RewritesSecret(n.Name))
				if _, err := os.Stat(path); err != nil {
					c.refuse("secret.missing", location, "the unit %s needs the secret %s, and the instance's store holds none at %s", name, n.Name, path)
				}
			}
		}
	}
	// A routable channel presents the certificate chain and key the instance's store holds for it, read
	// when the Core binds it: what is not there to read refuses the start, naming the channel.
	if at(Starting) && h.StateDir != "" {
		for _, name := range slices.Sorted(maps.Keys(c.deployment.Channels)) {
			if a := c.deployment.Channels[name].Address; a == nil || a.Class != "routable" {
				continue
			}
			for _, file := range [][2]string{{".crt", "certificate chain"}, {".key", "private key"}} {
				ext, what := file[0], file[1]
				path := filepath.Join(h.StateDir, "tls", name+ext)
				if f, err := os.Open(path); err != nil {
					c.refuse("channel.tls.missing", joined("channels", name), "the routable channel %s has no readable %s at %s", name, what, path)
				} else {
					f.Close()
				}
			}
		}
	}
	// A routable channel establishes its caller through the host's authentication service, so a host that
	// cannot be asked refuses the start rather than binding a channel nobody can pass.
	if at(Starting) && h.Authentication != nil {
		var needing []string
		for _, name := range slices.Sorted(maps.Keys(c.deployment.Channels)) {
			if a := c.deployment.Channels[name].Address; a != nil && a.Class == "routable" && a.Caller == "authenticated" {
				needing = append(needing, name)
			}
		}
		if len(needing) > 0 {
			if err := h.Authentication(); err != nil {
				for _, name := range needing {
					c.refuse("auth.unavailable", joined("channels", name), "the routable channel %s requires its caller to be authenticated, and the host's authentication service cannot be asked: %v", name, err)
				}
			}
		}
	}
	// The engine is looked for where a unit names an image, and only there.
	if h.Engine != nil && at(Installing, Creating, Starting) && slices.ContainsFunc(c.deployment.Order, func(name string) bool {
		return c.deployment.Units[name].Image != ""
	}) {
		if facts, err := h.Engine(); err != nil {
			c.refuse("engine.unreachable", "", "the deployment declares containerised units, and the container engine cannot be reached: %v", err)
		} else {
			c.engine = &facts
		}
	}
	if head := c.deployment.Head; c.doc.Kind == Descriptor && at(Installing, Creating, Starting) {
		if h.Arch != "" && head.Arch != h.Arch {
			c.refuse("arch.mismatch", "arch", "the descriptor is for %s, and this host is %s", head.Arch, h.Arch)
		}
		if h.Core != nil {
			if r, err := version.ParseRange(head.Core); err == nil && !r.Contains(*h.Core) {
				c.refuse("core.range", "core", "the descriptor needs a Core in %s, and this host executes %s", head.Core, h.Core)
			}
		}
	}
	if h.RuntimeDir != nil && at(Creating, Starting) {
		if info, err := os.Stat(*h.RuntimeDir); *h.RuntimeDir == "" || err != nil || !info.IsDir() {
			c.refuse("runtime.dir.missing", "", "the launching account has no runtime directory (XDG_RUNTIME_DIR %q), and an instance's sockets "+
				"and claim go nowhere else: give the account a login session through pam_systemd, or let it linger with "+
				"loginctl enable-linger", *h.RuntimeDir)
		}
	}
	if i := c.in.Instance; i != nil && c.doc.Kind == Descriptor {
		sum := sha256.Sum256(c.doc.Bytes)
		if got := "sha256:" + hex.EncodeToString(sum[:]); i.DescriptorDigest != "" && got != i.DescriptorDigest && at(Starting) {
			c.refuse("descriptor.digest", "", "the descriptor %s is %s, and the instance record pins %s", c.doc.Path, got, i.DescriptorDigest)
		}
		if err := Readable(c.deployment.Head.Data, i.Stamp, c.deployment.Head.Version); err != nil && at(Creating, Starting) {
			c.refuse("data.range", "data", "%v", err)
		}
	}
	if longest > SocketCeiling && at(Installing, Creating, Starting) {
		c.refuse("socket.path.ceiling", "", "the longest socket path this deployment can produce is %d characters, %s, and the ceiling is %d", longest, longestPath, SocketCeiling)
	}
	if len(longestLabel) > ObjectNameCeiling && at(Installing, Creating, Starting) {
		c.refuse("object.name.ceiling", "", "the longest name of a ring this deployment can create is %d characters, %s, and the ceiling is %d", len(longestLabel), longestLabel, ObjectNameCeiling)
	}
	return true
}

// Readable says whether a version declaring the data range given may read state the version stamped last
// wrote. An omitted upper end means the declaring version; no range, or no stamp, admits anything.
func Readable(data, stamp, ver string) error {
	if data == "" || stamp == "" {
		return nil
	}
	r, err := version.ParseRange(data)
	if err != nil {
		return err
	}
	wrote, err := version.Parse(stamp)
	if err != nil {
		return fmt.Errorf("the state's stamp %q is not a version", stamp)
	}
	within, read := r.Contains(wrote), data
	if !strings.Contains(data, "<") {
		// An omitted upper end is the declaring version, and the range is named as it is read.
		within, read = within && wrote.Compare(version.MustParse(ver)) <= 0, data+" up to "+ver
	}
	if !within {
		return fmt.Errorf("%s declares it reads state written by %s, and %s last wrote this instance's state", ver, read, stamp)
	}
	return nil
}

// fileDigest is a file's sha256 digest, as `sha256:<hex>`.
func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}
