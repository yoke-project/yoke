package release_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yoke-project/yoke/internal/release"
)

// heldRelease is a release on the forge as gh states it, and the commands it was given.
type heldRelease struct {
	assets map[string]string // name to digest; nil when the release does not exist
	calls  [][]string
}

func (f *heldRelease) gh(args ...string) ([]byte, error) {
	f.calls = append(f.calls, args)
	if args[0] != "api" {
		return nil, nil
	}
	if f.assets == nil {
		return nil, errors.New("HTTP 404: Not Found")
	}
	type asset struct {
		Name   string `json:"name"`
		Digest string `json:"digest"`
	}
	var r struct {
		Assets []asset `json:"assets"`
	}
	for n, d := range f.assets {
		r.Assets = append(r.Assets, asset{n, d})
	}
	return json.Marshal(r)
}

func (f *heldRelease) handed() []string {
	for _, c := range f.calls {
		if c[0] == "release" && (c[1] == "upload" || c[1] == "create") {
			return c
		}
	}
	return nil
}

func built(t *testing.T, dir, name, content string) (string, string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(content))
	return path, "sha256:" + hex.EncodeToString(sum[:])
}

// std: yoke:the-release-verb.08
func TestAReleaseNotYetMadeIsMadeWithTheFiles(t *testing.T) {
	dir := t.TempDir()
	a, _ := built(t, dir, "yk-0.1.0-source.tar.gz", "a")
	f := &heldRelease{}
	if err := release.ToForgeWith(f.gh, "o/yk", "v0.1.0", []string{a}); err != nil {
		t.Fatal(err)
	}
	h := f.handed()
	if h == nil || h[1] != "create" || !slices.Contains(h, a) || !slices.Contains(h, "o/yk") {
		t.Fatalf("handed %q", h)
	}
	if !strings.HasPrefix(f.calls[0][1], "repos/o/yk/releases/tags/v0.1.0") {
		t.Fatalf("asked %q", f.calls[0])
	}
}

// std: yoke:the-release-verb.09
func TestAFileTheReleaseHoldsWithTheSameBytesIsLeftAndTheOthersHandedOver(t *testing.T) {
	dir := t.TempDir()
	a, da := built(t, dir, "yk-0.1.0-source.tar.gz", "a")
	b, _ := built(t, dir, "yk-template-0.1.0.tar.gz", "b")
	f := &heldRelease{assets: map[string]string{filepath.Base(a): da}}
	if err := release.ToForgeWith(f.gh, "", "v0.1.0", []string{a, b}); err != nil {
		t.Fatal(err)
	}
	h := f.handed()
	if h == nil || h[1] != "upload" || slices.Contains(h, a) || !slices.Contains(h, b) || slices.Contains(h, "--clobber") {
		t.Fatalf("handed %q", h)
	}
	f = &heldRelease{assets: map[string]string{filepath.Base(a): da}}
	if err := release.ToForgeWith(f.gh, "", "v0.1.0", []string{a}); err != nil || f.handed() != nil {
		t.Fatalf("handed %q, %v", f.handed(), err)
	}
}

// std: yoke:the-release-verb.10
func TestAFileTheReleaseHoldsWithOtherBytesIsRefusedAndNothingHandedOver(t *testing.T) {
	dir := t.TempDir()
	a, _ := built(t, dir, "yk-0.1.0-source.tar.gz", "rebuilt")
	b, _ := built(t, dir, "yk-template-0.1.0.tar.gz", "b")
	for _, held := range []string{"sha256:" + strings.Repeat("0", 64), ""} {
		f := &heldRelease{assets: map[string]string{filepath.Base(a): held}}
		err := release.ToForgeWith(f.gh, "", "v0.1.0", []string{b, a})
		if err == nil || !strings.Contains(err.Error(), "yk-0.1.0-source.tar.gz") || !strings.Contains(err.Error(), "not replaced") {
			t.Fatalf("held %q: %v", held, err)
		}
		if f.handed() != nil {
			t.Fatalf("held %q: handed %q", held, f.handed())
		}
	}
}
