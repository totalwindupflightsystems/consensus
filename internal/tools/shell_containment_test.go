package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeShellFailsClosedWithoutBubblewrap(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	_, err := nativeShell(context.Background(), map[string]any{"command": "echo unsafe > output"}, workspace)
	if err == nil || !strings.Contains(err.Error(), "bwrap") {
		t.Fatalf("expected bubblewrap startup error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(workspace, "output")); !os.IsNotExist(err) {
		t.Fatalf("command ran without isolation: %v", err)
	}
}

func TestNativeShellWorkspaceContainment(t *testing.T) {
	parent := t.TempDir()
	workspace := filepath.Join(parent, "workspace")
	if err := os.Mkdir(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(parent, "escaped")
	if err := os.Symlink(parent, filepath.Join(workspace, "link")); err != nil {
		t.Fatal(err)
	}
	cases := []string{
		"echo -n ESCAPE > ../escaped",
		fmt.Sprintf("printf escape > %q", outside),
		"printf escape > link/escaped",
		"sh -c 'printf escape > ../escaped'",
		"p=../escaped; printf escape > \"$p\"",
	}
	for _, command := range cases {
		t.Run(command, func(t *testing.T) {
			_, err := nativeShell(context.Background(), map[string]any{"command": command}, workspace)
			if err == nil {
				t.Fatalf("escape succeeded: %s", command)
			}
			if _, err := os.Stat(outside); !os.IsNotExist(err) {
				t.Fatalf("outside file exists or cannot be checked: %v", err)
			}
		})
	}
	out, err := nativeShell(context.Background(), map[string]any{"command": "printf SAFE > inside && cat inside"}, workspace)
	if err != nil || strings.TrimSpace(out) != "SAFE" {
		t.Fatalf("workspace command: output=%q err=%v", out, err)
	}
	data, err := os.ReadFile(filepath.Join(workspace, "inside"))
	if err != nil || string(data) != "SAFE" {
		t.Fatalf("workspace file: %q, %v", data, err)
	}
}
