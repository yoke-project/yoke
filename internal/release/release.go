// Package release is `yoke`'s release verb: it publishes what the tags on this commit name into this
// repository's own ecosystems, and emits one manifest line per publication.
//
// It runs where a release's tag is seen. It reads its own tree and nothing else — no sibling, and never
// the manifest, which the release command reads and appends to.
package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
	"golang.org/x/mod/sumdb/dirhash"
	"golang.org/x/mod/zip"
)

// Config is what the verb runs with.
type Config struct {
	Root string // the checkout, at the commit being released
	// Invoked is the tag whose placing invoked this run, where one did: the run publishes what that tag
	// names and leaves the commit's other tags to their own runs. Empty, every release tag on the
	// commit is published.
	Invoked string
	// Proxy asks the module proxy to serve a module at a version, which is what publishes it, and
	// returns what the proxy served.
	Proxy func(module, version string) (Served, error)
	Today func() time.Time
	Out   io.Writer // the lines, and nothing else
	Err   io.Writer

	// What a programs tag hands over as files: each artifact built for every architecture, and the
	// source archive, named for Source, when Source is not empty. Upload hands them to the tag's
	// release, which Releases, followed by the tag, locates.
	Artifacts []Artifact
	Source    string
	// Modules is whether the source archive is joined by the modules archive, the vendor directory of
	// the tagged tree, built from offline before either is handed over (619).
	Modules  bool
	Releases string
	Upload   func(tag string, files []string) error
	// Conformance is the directory the release's measuring left, one directory per family measured;
	// where it is set, the joined report is handed over beside the other files.
	Conformance string
	// Installer is the path, in the tagged tree, of the script that obtains a release; where it is set,
	// the script is handed over beside the other files, carrying the release's version and their digests.
	Installer string

	// What a definitions tag publishes beside its module: the packages, made at a version into a
	// directory, each to its registry. Settle is how many times, Pause apart, a registry is asked for a
	// version it was just given before the publication is taken as failed. PackagesOnly publishes the
	// packages and nothing else.
	Packages     func(version, dir string) (crate, wheel string, err error)
	Registries   []Registry
	Settle       int
	Pause        time.Duration
	PackagesOnly bool
	// Family is a family publishing its package: its `vX.Y.Z` tags publish the packages, and nothing
	// else is published.
	Family bool
	// SourceRelease is a family consumed as its source: its `vX.Y.Z` tags hand over the source archive,
	// named for Source, to the tag's release, and nothing else is published.
	SourceRelease bool
	// Template, where it is set, is the family whose `vX.Y.Z` tags also hand over the archive of the tagged
	// tree's `template/` directory to the tag's release: the starting tree of a Plugin project.
	Template string

	// Forge, where it is set, is asked what was merged since the previous programs tag, and the release
	// a programs tag hands its files to is described with it. Repository is where, as owner/name.
	Forge      Forge
	Repository string
}

// Artifact is one archive of programs, built from the packages named, with files of the tagged tree
// carried at the paths they have there.
type Artifact struct {
	Name     string
	Packages []string
	Files    []string
}

// Served is what the module proxy served for a module at a version: the h1: digest Go's checksum
// database records, and the sha256 of the zip itself, which is the file a recipe fetches.
type Served struct {
	Sum string // h1:
	Zip string // hex sha256 of the zip
}

// Line is one publication, in the manifest's fixed shape and order.
type Line struct {
	Line          string   `json:"line"` // "publication"
	Published     string   `json:"published"`
	Version       string   `json:"version"`
	Commit        string   `json:"commit"`
	Digests       []string `json:"digests"`
	Where         string   `json:"where"`
	Authenticated string   `json:"authenticated"` // the mechanism a reader verifies it by
	Licence       string   `json:"licence"`
	Notices       []string `json:"notices"`
	Day           string   `json:"day"`
}

// The licence `yoke`'s role assigns, which every artifact it publishes carries.
const licence = "Apache-2.0"

// A Go module is published by the proxy serving it, and authenticated by the checksum database.
const (
	goProxy = "https://proxy.golang.org"
	goSumDB = "https://sum.golang.org"
)

// A module a tag names: `vX.Y.Z` the programs, the root module; `proto/vX.Y.Z` the definitions.
type tagged struct {
	tag, subdir, version string
}

// Run performs the verb, and returns its exit status. Every publication is checked before any line is
// written, so a refusal leaves no line behind.
func Run(cfg Config) int {
	fail := func(format string, a ...any) int {
		fmt.Fprintf(cfg.Err, "release: "+format+"\n", a...)
		return 1
	}
	listed, err := gitIn(cfg.Root, "tag", "--points-at", "HEAD")
	if err != nil {
		return fail("the tags on this commit cannot be read: %v", err)
	}
	commit, err := gitIn(cfg.Root, "rev-parse", "HEAD")
	if err != nil {
		return fail("the commit cannot be read: %v", err)
	}
	if cfg.Invoked != "" {
		if !slices.Contains(strings.Fields(listed), cfg.Invoked) {
			return fail("the run was invoked by %s, which does not name this commit", cfg.Invoked)
		}
		listed = cfg.Invoked
	}
	var modules []tagged
	for _, tag := range strings.Fields(listed) {
		version, subdir := tag, ""
		if rest, isDefinitions := strings.CutPrefix(tag, "proto/"); isDefinitions {
			if cfg.Family || cfg.SourceRelease {
				continue
			}
			version, subdir = rest, "proto"
		}
		if semver.IsValid(version) && semver.Canonical(version) == version {
			modules = append(modules, tagged{tag: tag, subdir: subdir, version: version})
		}
	}
	if len(modules) == 0 {
		fmt.Fprintln(cfg.Err, "release: nothing is published from this commit — no release tag names it")
		return 0
	}
	sort.Slice(modules, func(i, j int) bool { return modules[i].subdir < modules[j].subdir })

	// A family's template is checked before anything is handed over, so that a tree without one publishes
	// nothing.
	if cfg.Template != "" {
		for _, m := range modules {
			if m.subdir == "" {
				if _, err := gitIn(cfg.Root, "cat-file", "-e", m.tag+":template"); err != nil {
					return fail("the family's template is handed over from template/, and %s holds no template/", m.tag)
				}
			}
		}
	}

	// The notices the tree states, which every artifact of it carries (E3).
	notices := []string{}
	if _, err := os.Stat(filepath.Join(cfg.Root, "NOTICE")); err == nil {
		notices = append(notices, "NOTICE")
	}

	var lines []Line
	for _, m := range modules {
		if cfg.PackagesOnly || cfg.Family || cfg.SourceRelease {
			continue
		}
		path, err := modulePath(filepath.Join(cfg.Root, m.subdir, "go.mod"))
		if err != nil {
			return fail("the module %s names cannot be read: %v", m.tag, err)
		}
		digest, err := treeDigest(cfg.Root, module.Version{Path: path, Version: m.version}, m.tag, m.subdir)
		if err != nil {
			return fail("the digest of %s@%s cannot be computed: %v", path, m.version, err)
		}
		served, err := cfg.Proxy(path, m.version)
		if err != nil {
			return fail("the proxy did not serve %s@%s: %v", path, m.version, err)
		}
		if served.Sum != digest {
			return fail("the proxy serves %s@%s as %s, which differs from the tree's %s", path, m.version, served.Sum, digest)
		}
		// The zip's own digest is the one a recipe checks, the h1: being a hash of its contents.
		if served.Zip == "" {
			return fail("the proxy served no zip of %s@%s, whose digest the line carries", path, m.version)
		}
		lines = append(lines, Line{Line: "publication", Published: path, Version: m.version, Commit: commit,
			Digests: []string{digest, "sha256:" + served.Zip}, Where: goProxy, Authenticated: goSumDB, Licence: licence,
			Notices: notices, Day: cfg.Today().UTC().Format(time.DateOnly)})
	}

	// A definitions tag also publishes the definitions packages, each to its registry; in a family, its
	// release tag publishes its package.
	packagesAt, what := "proto", "the definitions packages"
	if cfg.Family {
		packagesAt, what = "", "the family's packages"
	}
	for _, m := range modules {
		if m.subdir != packagesAt || len(cfg.Registries) == 0 {
			continue
		}
		published, err := cfg.publishPackages(m.version, commit, notices)
		if err != nil {
			return fail("%s at %s were not all published:\n%v", what, m.version, err)
		}
		lines = append(lines, published...)
	}

	// A programs tag also hands over files: the artifacts and the source archive, uploaded to its release.
	for _, m := range modules {
		if cfg.PackagesOnly || cfg.Family || m.subdir != "" || (len(cfg.Artifacts) == 0 && cfg.Source == "") {
			continue
		}
		handed, err := handOver(cfg, m.tag, strings.TrimPrefix(m.version, "v"), notices)
		if err != nil {
			return fail("the files of %s could not be handed over: %v", m.tag, err)
		}
		if cfg.Forge != nil {
			if err := cfg.Describe(m.tag); err != nil {
				return fail("the release %s could not be described: %v", m.tag, err)
			}
		}
		for _, f := range handed {
			lines = append(lines, Line{Line: "publication", Published: f.published, Version: m.version, Commit: commit,
				Digests: []string{f.digest}, Where: cfg.Releases + m.tag, Authenticated: origin(cfg.Releases),
				Licence: licence, Notices: notices, Day: cfg.Today().UTC().Format(time.DateOnly)})
		}
	}
	// A family's release tag also hands over its template: the archive of the tagged tree's template/.
	for _, m := range modules {
		if cfg.Template == "" || m.subdir != "" {
			continue
		}
		f, err := handOverTemplate(cfg, m.tag, strings.TrimPrefix(m.version, "v"))
		if err != nil {
			return fail("the template of %s could not be handed over: %v", m.tag, err)
		}
		lines = append(lines, Line{Line: "publication", Published: f.published, Version: m.version, Commit: commit,
			Digests: []string{f.digest}, Where: cfg.Releases + m.tag, Authenticated: origin(cfg.Releases),
			Licence: licence, Notices: notices, Day: cfg.Today().UTC().Format(time.DateOnly)})
	}
	out := json.NewEncoder(cfg.Out)
	out.SetEscapeHTML(false)
	for _, l := range lines {
		if err := out.Encode(l); err != nil {
			return fail("a line could not be written: %v", err)
		}
	}
	return 0
}

func gitIn(root string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

func modulePath(goMod string) (string, error) {
	data, err := os.ReadFile(goMod)
	if err != nil {
		return "", err
	}
	if path := modfile.ModulePath(data); path != "" {
		return path, nil
	}
	return "", fmt.Errorf("%s declares no module", goMod)
}

// treeDigest is the digest Go's checksum database records for a module: its zip, made from the tagged
// tree as the proxy makes it, hashed.
func treeDigest(root string, m module.Version, revision, subdir string) (string, error) {
	file, err := os.CreateTemp("", "yoke-release-*.zip")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	if err := zip.CreateFromVCS(file, m, root, revision, subdir); err != nil {
		file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	return dirhash.HashZip(file.Name(), dirhash.Hash1)
}

// FromProxy asks the public module proxy for a module at a version, with a module cache of its own and
// nothing exempted from the checksum database, and returns the digest it served.
func FromProxy(path, version string) (Served, error) {
	cache, err := os.MkdirTemp("", "yoke-release-cache-")
	if err != nil {
		return Served{}, err
	}
	defer func() {
		filepath.WalkDir(cache, func(p string, d os.DirEntry, _ error) error { os.Chmod(p, 0o700); return nil })
		os.RemoveAll(cache)
	}()
	command := exec.Command("go", "mod", "download", "-json", path+"@"+version)
	command.Dir = cache
	command.Env = append(environmentWithout("GOPRIVATE", "GONOPROXY", "GONOSUMDB", "GONOSUMCHECK", "GOINSECURE", "GOFLAGS"),
		"GOPROXY="+goProxy, "GOSUMDB=sum.golang.org", "GOMODCACHE="+cache, "GOWORK=off")
	out, err := command.Output()
	var answer struct{ Sum, Zip, Error string }
	if json.Unmarshal(out, &answer) != nil && err != nil {
		return Served{}, err
	}
	if answer.Error != "" {
		return Served{}, fmt.Errorf("%s", answer.Error)
	}
	zipped, err := os.ReadFile(answer.Zip)
	if err != nil {
		return Served{}, fmt.Errorf("the zip the proxy served cannot be read: %v", err)
	}
	sum := sha256.Sum256(zipped)
	return Served{Sum: answer.Sum, Zip: hex.EncodeToString(sum[:])}, nil
}

func environmentWithout(names ...string) []string {
	var env []string
	for _, variable := range os.Environ() {
		name, _, _ := strings.Cut(variable, "=")
		keep := true
		for _, n := range names {
			keep = keep && name != n
		}
		if keep {
			env = append(env, variable)
		}
	}
	return env
}

// The architectures every artifact is built for.
var architectures = []string{"amd64", "arm64"}

// A file handed over: what it publishes, and the digest of its bytes.
type handed struct {
	published, path, digest string
}

// handOver builds every artifact for every architecture and the source archive, from the tagged tree,
// and uploads them to the tag's release. Every archive is written the same way from the same tree —
// its entries' times the tag's commit's, their owners nobody, the compression's header empty — so two
// builds give the same bytes.
func handOver(cfg Config, tag, version string, notices []string) ([]handed, error) {
	dir, err := os.MkdirTemp("", "yoke-release-files-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	stamp, err := gitIn(cfg.Root, "log", "-1", "--format=%ct", tag)
	if err != nil {
		return nil, err
	}
	seconds, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil {
		return nil, err
	}
	when := time.Unix(seconds, 0).UTC()
	// The programs are built in a clone at the tag, so nothing beside the tagged tree reaches a build and
	// each program names the tag's version, unmodified.
	tree := filepath.Join(dir, "tree")
	if _, err := gitIn(cfg.Root, "clone", "-q", "--shared", "--no-checkout", cfg.Root, tree); err != nil {
		return nil, err
	}
	if _, err := gitIn(tree, "checkout", "-q", "--detach", tag); err != nil {
		return nil, err
	}
	licensed, err := os.ReadFile(filepath.Join(tree, "LICENSE"))
	if err != nil {
		return nil, err
	}

	var files []handed
	for _, a := range cfg.Artifacts {
		for _, arch := range architectures {
			var entries []entry
			for _, pkg := range a.Packages {
				program := filepath.Join(dir, arch, filepath.Base(pkg))
				build := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w -buildid=", "-o", program, pkg)
				build.Dir = tree
				build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+arch)
				if said, err := build.CombinedOutput(); err != nil {
					return nil, fmt.Errorf("%s for %s does not build: %v\n%s", pkg, arch, err, said)
				}
				data, err := os.ReadFile(program)
				if err != nil {
					return nil, err
				}
				entries = append(entries, entry{name: filepath.Base(pkg), mode: 0o755, data: data})
			}
			for _, name := range a.Files {
				data, err := os.ReadFile(filepath.Join(tree, filepath.FromSlash(name)))
				if err != nil {
					return nil, err
				}
				entries = append(entries, entry{name: name, mode: 0o644, data: data})
			}
			entries = append(entries, entry{name: "LICENSE", mode: 0o644, data: licensed})
			for _, name := range notices {
				data, err := os.ReadFile(filepath.Join(tree, name))
				if err != nil {
					return nil, err
				}
				entries = append(entries, entry{name: name, mode: 0o644, data: data})
			}
			name := fmt.Sprintf("%s-%s-linux-%s.tar.gz", a.Name, version, arch)
			if err := writeArchive(filepath.Join(dir, name), entries, when); err != nil {
				return nil, err
			}
			files = append(files, handed{published: fmt.Sprintf("%s-linux-%s", a.Name, arch), path: filepath.Join(dir, name)})
		}
	}
	if cfg.Source != "" {
		// The archive of the tagged tree git makes, compressed as every other archive here is.
		archive := exec.Command("git", "-C", cfg.Root, "archive", "--format=tar", "--prefix="+cfg.Source+"-"+version+"/", tag)
		tarred, err := archive.Output()
		if err != nil {
			return nil, fmt.Errorf("the source archive cannot be made: %v", err)
		}
		name := fmt.Sprintf("%s-%s-source.tar.gz", cfg.Source, version)
		if err := writeCompressed(filepath.Join(dir, name), tarred); err != nil {
			return nil, err
		}
		files = append(files, handed{published: cfg.Source + "-source", path: filepath.Join(dir, name)})
		if cfg.Modules {
			modules, err := modulesArchive(cfg, tree, dir, version, tarred, when)
			if err != nil {
				return nil, err
			}
			files = append(files, handed{published: cfg.Source + "-modules", path: modules})
		}
	}
	if cfg.Conformance != "" {
		order, err := Planned(cfg.Conformance)
		if err != nil {
			return nil, err
		}
		report, err := Join(cfg.Conformance, "v"+version, order)
		if err != nil {
			return nil, fmt.Errorf("the conformance report cannot be joined: %v", err)
		}
		name := fmt.Sprintf("yoke-conformance-report-%s.json", version)
		if err := os.WriteFile(filepath.Join(dir, name), report, 0o644); err != nil {
			return nil, err
		}
		files = append(files, handed{published: "yoke-conformance-report", path: filepath.Join(dir, name)})
	}

	var paths []string
	for i, f := range files {
		data, err := os.ReadFile(f.path)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(data)
		files[i].digest = "sha256:" + hex.EncodeToString(sum[:])
		paths = append(paths, f.path)
	}
	if cfg.Installer != "" {
		script, err := os.ReadFile(filepath.Join(tree, filepath.FromSlash(cfg.Installer)))
		if err != nil {
			return nil, err
		}
		var sums []string
		for _, f := range files {
			if strings.HasSuffix(f.path, ".tar.gz") {
				sums = append(sums, strings.TrimPrefix(f.digest, "sha256:")+"  "+filepath.Base(f.path))
			}
		}
		stamped, err := StampInstaller(script, version, sums)
		if err != nil {
			return nil, err
		}
		path := filepath.Join(dir, InstallerName)
		if err := os.WriteFile(path, stamped, 0o755); err != nil {
			return nil, err
		}
		sum := sha256.Sum256(stamped)
		files = append(files, handed{published: "yoke-install", path: path, digest: "sha256:" + hex.EncodeToString(sum[:])})
		paths = append(paths, path)
	}
	if err := cfg.Upload(tag, paths); err != nil {
		return nil, err
	}
	return files, nil
}

// handOverTemplate archives the tagged tree's template/ as git makes it, compressed as every other archive
// here is, so two runs give the same bytes, and uploads it to the tag's release.
func handOverTemplate(cfg Config, tag, version string) (handed, error) {
	dir, err := os.MkdirTemp("", "yoke-release-template-")
	if err != nil {
		return handed{}, err
	}
	defer os.RemoveAll(dir)
	tarred, err := exec.Command("git", "-C", cfg.Root, "archive", "--format=tar", tag, "template/").Output()
	if err != nil {
		return handed{}, fmt.Errorf("the template's archive cannot be made: %v", err)
	}
	name := fmt.Sprintf("yoke-plugin-template-%s-%s.tar.gz", cfg.Template, version)
	path := filepath.Join(dir, name)
	if err := writeCompressed(path, tarred); err != nil {
		return handed{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return handed{}, err
	}
	sum := sha256.Sum256(data)
	if err := cfg.Upload(tag, []string{path}); err != nil {
		return handed{}, err
	}
	return handed{published: "yoke-plugin-template-" + cfg.Template, path: path, digest: "sha256:" + hex.EncodeToString(sum[:])}, nil
}

type entry struct {
	name string
	mode int64
	data []byte
}

// writeArchive writes the entries as a gzipped tar, every header fixed but the name, the mode and the size.
func writeArchive(path string, entries []entry, when time.Time) error {
	var tarred bytes.Buffer
	w := tar.NewWriter(&tarred)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: e.mode, Size: int64(len(e.data)), ModTime: when, Typeflag: tar.TypeReg, Format: tar.FormatPAX}
		if err := w.WriteHeader(h); err != nil {
			return err
		}
		if _, err := w.Write(e.data); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	return writeCompressed(path, tarred.Bytes())
}

// writeCompressed gzips data with an empty header, so the bytes depend on the data alone.
func writeCompressed(path string, data []byte) error {
	var out bytes.Buffer
	z, err := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if err != nil {
		return err
	}
	if _, err := z.Write(data); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, out.Bytes(), 0o644)
}

// origin is the scheme and host of where releases live: what authenticates a file served there.
func origin(releases string) string {
	u, err := url.Parse(releases)
	if err != nil || u.Host == "" {
		return releases
	}
	return u.Scheme + "://" + u.Host
}

// ToForge hands the files to the tag's release on the forge, making the release when it does not yet
// exist. A file the release already holds under the same name is left as it is when its bytes are the
// same, and refused when they differ: what a release published is what the manifest names, and a run
// that builds other bytes, from a tag moved to another commit or a build that is not reproducible, must
// not replace it. A refusal hands over nothing.
func ToForge(tag string, files []string) error {
	return toForge(func(args ...string) ([]byte, error) { return exec.Command("gh", args...).Output() },
		os.Getenv("GITHUB_REPOSITORY"), tag, files)
}

// toForge is ToForge with the forge's command given, and the repository, empty for the checkout's own.
func toForge(gh func(args ...string) ([]byte, error), repository, tag string, files []string) error {
	run := func(args ...string) ([]byte, error) {
		said, err := gh(args...)
		if err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				said = append(said, exit.Stderr...)
			}
			return nil, fmt.Errorf("gh %s: %v\n%s", args[0], err, said)
		}
		return said, nil
	}
	repo := []string{}
	where := "repos/{owner}/{repo}"
	if repository != "" {
		repo = []string{"-R", repository}
		where = "repos/" + repository
	}
	held, err := gh("api", where+"/releases/tags/"+tag)
	if err != nil {
		_, err := run(append(append([]string{"release", "create", tag, "--verify-tag", "--title", tag, "--notes", ""}, files...), repo...)...)
		return err
	}
	var release struct {
		Assets []struct {
			Name   string `json:"name"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(held, &release); err != nil {
		return fmt.Errorf("the release %s as the forge states it: %v", tag, err)
	}
	digests := map[string]string{}
	for _, a := range release.Assets {
		digests[a.Name] = a.Digest
	}
	var missing []string
	for _, f := range files {
		held, ok := digests[filepath.Base(f)]
		if !ok {
			missing = append(missing, f)
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		if built := "sha256:" + hex.EncodeToString(sum[:]); held != built {
			return fmt.Errorf("the release %s already holds %s as %s, and this run built %s: a published file is not replaced",
				tag, filepath.Base(f), orNone(held), built)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	_, err = run(append(append([]string{"release", "upload", tag}, missing...), repo...)...)
	return err
}

func orNone(digest string) string {
	if digest == "" {
		return "a file the forge states no digest for"
	}
	return digest
}

// modulesArchive writes the vendor directory of the tagged tree as an archive beside the source archive,
// under the same prefix, and builds the tree from the two unpacked together with no module proxy and an
// empty module cache: an archive a build cannot use offline is not handed over.
func modulesArchive(cfg Config, tree, dir, version string, source []byte, when time.Time) (string, error) {
	vendor := exec.Command("go", "mod", "vendor")
	vendor.Dir = tree
	if said, err := vendor.CombinedOutput(); err != nil {
		return "", fmt.Errorf("the modules of %s cannot be vendored: %v\n%s", version, err, said)
	}
	prefix := cfg.Source + "-" + version + "/"
	var entries []entry
	err := filepath.WalkDir(filepath.Join(tree, "vendor"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(tree, path)
		entries = append(entries, entry{name: prefix + filepath.ToSlash(rel), mode: 0o644, data: data})
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
	name := filepath.Join(dir, fmt.Sprintf("%s-%s-modules.tar.gz", cfg.Source, version))
	if err := writeArchive(name, entries, when); err != nil {
		return "", err
	}
	// The two archives unpacked together, built as a packager builds them: nothing fetched.
	offline, err := os.MkdirTemp("", "yoke-release-offline-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(offline)
	unpack := exec.Command("tar", "-x", "-C", offline)
	unpack.Stdin = bytes.NewReader(source)
	if said, err := unpack.CombinedOutput(); err != nil {
		return "", fmt.Errorf("the source archive cannot be unpacked: %v\n%s", err, said)
	}
	for _, e := range entries {
		path := filepath.Join(offline, filepath.FromSlash(e.name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, e.data, 0o644); err != nil {
			return "", err
		}
	}
	cache, err := os.MkdirTemp("", "yoke-release-cache-")
	if err != nil {
		return "", err
	}
	defer func() { exec.Command("chmod", "-R", "u+w", cache).Run(); os.RemoveAll(cache) }()
	build := exec.Command("go", "build", "./...")
	build.Dir = filepath.Join(offline, strings.TrimSuffix(prefix, "/"))
	build.Env = append(environmentWithout("GOFLAGS", "GOPROXY", "GOMODCACHE"), "GOFLAGS=-mod=vendor", "GOPROXY=off", "GOMODCACHE="+cache, "CGO_ENABLED=0")
	if said, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%s does not build offline from the source archive and the modules archive: %v\n%s", version, err, said)
	}
	fmt.Fprintf(cfg.Err, "release: %s built offline from the source archive and the modules archive\n", version)
	return name, nil
}
