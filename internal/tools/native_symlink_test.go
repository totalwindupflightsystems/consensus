package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeWorkspaceSymlinks(t *testing.T) {
	workspace, outside := t.TempDir(), t.TempDir()
	outsideFile := filepath.Join(outside, "victim.txt")
	if err := os.WriteFile(outsideFile, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{
		"file-link": outsideFile,
		"dir-link":  outside,
		"dangling":  filepath.Join(outside, "missing"),
	} {
		if err := os.Symlink(target, filepath.Join(workspace, name)); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	for _, path := range []string{"file-link", "dir-link/victim.txt", "dangling"} {
		for name, handler := range map[string]NativeHandler{"read": nativeReadFile, "write": nativeWriteFile, "edit": nativeEditFile} {
			t.Run(name+"/"+path, func(t *testing.T) {
				_, err := handler(ctx, map[string]any{"path": path, "content": "changed", "old_string": "original", "new_string": "changed"}, workspace)
				if err == nil {
					t.Fatalf("%s accepted %s", name, path)
				}
			})
		}
	}
	if got, err := os.ReadFile(outsideFile); err != nil || string(got) != "original" {
		t.Fatalf("outside file = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(outside, "missing")); !os.IsNotExist(err) {
		t.Fatalf("dangling target created: %v", err)
	}

	if _, err := nativeWriteFile(ctx, map[string]any{"path": "new/dir/file.txt", "content": "inside"}, workspace); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(workspace, "new/dir/file.txt"), filepath.Join(workspace, "inside-link")); err != nil {
		t.Fatal(err)
	}
	if got, err := nativeReadFile(ctx, map[string]any{"path": "inside-link"}, workspace); err != nil || got != "inside" {
		t.Fatalf("read = %q, %v", got, err)
	}
	if _, err := nativeWriteFile(ctx, map[string]any{"path": "inside-link", "content": "updated"}, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := nativeEditFile(ctx, map[string]any{"path": "inside-link", "old_string": "updated", "new_string": "edited"}, workspace); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(workspace, "new/dir/file.txt")); err != nil || string(got) != "edited" {
		t.Fatalf("inside file = %q, %v", got, err)
	}
	if _, err := nativeReadFile(ctx, map[string]any{"path": "missing"}, workspace); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing read: %v", err)
	}
}

func TestNativeRootRejectsSymlinkSwappedAfterValidation(t *testing.T) {
	workspace, outside := t.TempDir(), t.TempDir()
	victim := filepath.Join(outside, "victim")
	if err := os.WriteFile(victim, []byte("safe"), 0o644); err != nil {
		t.Fatal(err)
	}
	root, name, _, err := openWorkspacePath(map[string]any{"path": "target"}, workspace, "write_file")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	// Deterministically model a swap between validation and the actual open;
	// this does not attempt to reproduce a probabilistic concurrent schedule.
	if err := os.Symlink(victim, filepath.Join(workspace, "target")); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(name, []byte("escaped"), 0o644); err == nil {
		t.Fatal("rooted write followed swapped outside symlink")
	}
	if _, err := root.ReadFile(name); err == nil {
		t.Fatal("rooted read followed swapped outside symlink")
	}
	if f, err := root.OpenFile(name, os.O_RDWR, 0); err == nil {
		_ = f.Close()
		t.Fatal("rooted edit open followed swapped outside symlink")
	}
	if err := os.Symlink(outside, filepath.Join(workspace, "parent")); err != nil {
		t.Fatal(err)
	}
	if err := root.MkdirAll("parent/new", 0o755); err == nil {
		t.Fatal("rooted mkdir followed swapped outside symlink")
	}
	if _, err := os.Stat(filepath.Join(outside, "new")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("outside directory created: %v", err)
	}
	if got, err := os.ReadFile(victim); err != nil || string(got) != "safe" {
		t.Fatalf("outside file = %q, %v", got, err)
	}
}

func TestNativeGlobConfined(t *testing.T) {
	workspace, outside := t.TempDir(), t.TempDir()
	for _, path := range []string{filepath.Join(workspace, "inside.txt"), filepath.Join(outside, "secret.txt")} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(workspace, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(workspace, "escape.txt")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ pattern, want string }{{"*.txt", "inside.txt"}, {"escape/*.txt", ""}, {"escape.txt", ""}} {
		t.Run(tc.pattern, func(t *testing.T) {
			out, err := nativeGlob(context.Background(), map[string]any{"pattern": tc.pattern}, workspace)
			if err != nil {
				if tc.want != "" {
					t.Fatalf("positive glob: %v", err)
				}
				return // Refusing an escaping pattern is also permitted.
			}
			var matches []string
			if err := json.Unmarshal([]byte(out), &matches); err != nil {
				t.Fatal(err)
			}
			if strings.Join(matches, ",") != tc.want {
				t.Fatalf("matches = %v, want %q", matches, tc.want)
			}
		})
	}
}
