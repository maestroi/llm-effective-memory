package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIInitStatusSearch(t *testing.T) {
	root := t.TempDir()
	runGit(t, root, "init")
	runGit(t, root, "config", "user.email", "t@example.com")
	runGit(t, root, "config", "user.name", "t")
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("# Keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := run([]string{"init", "--root", root, "--instructions"}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"init", "--root", root, "--instructions"}); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "# Keep") || strings.Count(string(body), "<!-- agent-memory:start -->") != 1 {
		t.Fatalf("AGENTS.md: %s", body)
	}
	if err := run([]string{"status", "--root", root}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"onboard", "--root", root}); err != nil {
		t.Fatal(err)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
