// Package tools: QA-CONSENSUS-051 — the documented temp fallback workspace must
// degrade, not fail, when the shared root belongs to another uid.
//
// Live defect this file is the falsifier for: <os.TempDir()>/consensus-workspaces
// is created mode 0755 by whichever OS user gets there first. A second user on
// the same host then cannot MkdirAll a per-session child inside it, so
// ResolveWorkspace returned "workspace: create ...: permission denied" and every
// tool call in that session failed (TestToolRegistration_ApprovalFlowEndToEnd
// red at tool_register_approval_flow_test.go:211 on a shared /tmp host).
//
// The shared root is simulated inside a t.TempDir() via the fallbackRoot seam, so
// these tests never touch the live /tmp/consensus-workspaces that other agent
// sessions are using.
package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withFallbackRoot points the fallback workspace root at dir for the duration of
// the test and clears CONSENSUS_TOOL_WORKSPACE so the fallback branch is reached.
func withFallbackRoot(t *testing.T, dir string) {
	t.Helper()
	previous := fallbackRoot
	fallbackRoot = func() string { return dir }
	t.Cleanup(func() { fallbackRoot = previous })
	t.Setenv(WorkspaceEnvVar, "")
}

// TestResolveWorkspace_DegradesToPerUIDWhenSharedRootUnwritable is AC arm (3)a:
// the shared root exists but is not writable by this uid.
func TestResolveWorkspace_DegradesToPerUIDWhenSharedRootUnwritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permission checks, so EACCES cannot be simulated")
	}
	base := t.TempDir()
	sharedRoot := filepath.Join(base, fallbackWorkspaceDir)
	if err := os.MkdirAll(sharedRoot, 0o755); err != nil {
		t.Fatalf("seed shared root: %v", err)
	}
	if err := os.Chmod(sharedRoot, 0o555); err != nil {
		t.Fatalf("make shared root read-only: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(sharedRoot, 0o755) })
	withFallbackRoot(t, base)

	got, err := ResolveWorkspace(context.Background(), nil, "sess-per-uid")
	if err != nil {
		t.Fatalf("ResolveWorkspace must degrade when the shared root is present-but-unwritable, got error: %v", err)
	}
	if got == "" {
		t.Fatal("ResolveWorkspace returned an empty workspace path")
	}
	info, statErr := os.Stat(got)
	if statErr != nil || !info.IsDir() {
		t.Fatalf("returned workspace %q is not a usable directory: %v", got, statErr)
	}

	perUIDSuffix := fmt.Sprintf("%s-%d", fallbackWorkspaceDir, os.Getuid())
	if !strings.Contains(got, perUIDSuffix) {
		t.Fatalf("fallback workspace %q must live under the per-uid root %q", got, perUIDSuffix)
	}
	if strings.HasPrefix(got, sharedRoot+string(os.PathSeparator)) {
		t.Fatalf("fallback workspace %q must not be inside the unwritable shared root", got)
	}
	if base := filepath.Base(got); base != "sess-per-uid" {
		t.Fatalf("fallback workspace %q must keep the session name as its leaf", got)
	}
}

// TestResolveWorkspace_UsesSharedRootWhenWritable pins the healthy path: a
// writable shared root keeps the documented layout, so the degradation above is
// a fallback and never the default.
func TestResolveWorkspace_UsesSharedRootWhenWritable(t *testing.T) {
	base := t.TempDir()
	withFallbackRoot(t, base)

	got, err := ResolveWorkspace(context.Background(), nil, "sess-shared")
	if err != nil {
		t.Fatalf("ResolveWorkspace on a writable root: %v", err)
	}
	want := filepath.Join(base, fallbackWorkspaceDir, "sess-shared")
	if got != want {
		t.Fatalf("writable shared root must keep the documented layout: got %q, want %q", got, want)
	}
	perUIDSuffix := fmt.Sprintf("%s-%d", fallbackWorkspaceDir, os.Getuid())
	if strings.Contains(got, perUIDSuffix) {
		t.Fatalf("writable shared root must not degrade to the per-uid root: %q", got)
	}
}
