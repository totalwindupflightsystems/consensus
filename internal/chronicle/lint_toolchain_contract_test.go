package chronicle

// QA-CONSENSUS-047 contract test: `make lint` must be reproducible against the
// toolchain go.mod declares, never against a newer ambient Go (which panics
// golangci-lint with "file requires newer Go version"). The Makefile derives
// GOTOOLCHAIN from go.mod's `toolchain` line; this test asserts the derivation
// stays in sync and the lint recipe actually consumes it.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestLintToolchainPin(t *testing.T) {
	root := repositoryRoot(t)

	read := func(rel string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	// go.mod must declare the toolchain the lint gate pins to.
	var toolchainRe = regexp.MustCompile(`(?m)^toolchain (go[0-9][0-9.]*)$`)
	version := toolchainRe.FindStringSubmatch(read("go.mod"))
	if version == nil {
		t.Fatal("go.mod has no `toolchain goX.Y.Z` line; the lint gate has nothing reproducible to pin to")
	}

	// The Makefile must derive GOTOOLCHAIN from that same line (single source
	// of truth), fail closed when the derivation is empty, and prefix the
	// golangci-lint invocation with the derived pin.
	makefile := read("Makefile")
	for _, required := range []string{
		`GOTOOLCHAIN ?= $(shell sed -n 's/^toolchain \(go[0-9][0-9.]*\)$$/\1/p' go.mod)`,
		"could not derive the lint toolchain from go.mod",
		"GOTOOLCHAIN=$(GOTOOLCHAIN) golangci-lint run $(PKG)",
	} {
		if !strings.Contains(makefile, required) {
			t.Errorf("Makefile missing lint-toolchain pin requirement %q", required)
		}
	}

	// The recipe must not fall back to a bare golangci-lint invocation that
	// would pick up an ambient GOTOOLCHAIN (auto → first Go on PATH).
	if strings.Contains(makefile, "\tgolangci-lint run") {
		t.Error("Makefile lint recipe still invokes golangci-lint without the GOTOOLCHAIN pin")
	}
}
