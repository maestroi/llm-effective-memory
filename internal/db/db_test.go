package db

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestOpenMigrateIdempotent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "memory.db")
	db1, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db1.Close()

	var n int
	if err := db1.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("migrations=%d want 1", n)
	}
	var table string
	if err := db1.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='memories'`).Scan(&table); err != nil {
		t.Fatal(err)
	}

	db1.Close()
	db2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	if err := db2.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("after re-open migrations=%d want 1", n)
	}
}

func TestFindRootGit(t *testing.T) {
	root := t.TempDir()
	run(t, root, "git", "init")
	nested := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := FindRoot(nested)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(root)
	got, _ = filepath.EvalSymlinks(got)
	if got != want {
		t.Fatalf("root=%s want %s", got, want)
	}
	if DBPath(got) != filepath.Join(got, ".agent", "memory.db") {
		t.Fatalf("db path %s", DBPath(got))
	}
}

func TestFindRootEnvOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGENT_MEMORY_ROOT", dir)
	got, err := FindRoot("/tmp")
	if err != nil {
		t.Fatal(err)
	}
	if got != dir {
		t.Fatalf("got %s want %s", got, dir)
	}
}

func TestFindRootMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGENT_MEMORY_ROOT", "")
	if _, err := FindRoot(dir); err == nil {
		t.Fatal("expected error")
	}
}

func TestFileChangedSince(t *testing.T) {
	root := t.TempDir()
	run(t, root, "git", "init")
	run(t, root, "git", "remote", "add", "origin", "git@github.com:maestroi/llm-effective-memory.git")
	run(t, root, "git", "config", "user.email", "t@example.com")
	run(t, root, "git", "config", "user.name", "t")
	path := filepath.Join(root, "readme.txt")
	if err := os.WriteFile(path, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, root, "git", "add", "readme.txt")
	if err := tryRun(root, "git", "commit", "-m", "one"); err != nil {
		t.Skipf("git commit unavailable: %v", err)
	}
	sha := HeadCommit(root)
	if sha == "" {
		t.Fatal("empty sha")
	}
	changed, ok := FileChangedSince(root, sha, "readme.txt")
	if !ok || changed {
		t.Fatalf("changed=%v ok=%v", changed, ok)
	}
	if err := os.WriteFile(path, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, root, "git", "add", "readme.txt")
	if err := tryRun(root, "git", "commit", "-m", "two"); err != nil {
		t.Skipf("git commit unavailable: %v", err)
	}
	changed, ok = FileChangedSince(root, sha, "readme.txt")
	if !ok || !changed {
		t.Fatalf("after edit changed=%v ok=%v", changed, ok)
	}
}

func TestFileChangedSinceInvalid(t *testing.T) {
	changed, ok := FileChangedSince("", "abc", "file.go")
	if changed || ok {
		t.Fatal("empty root should not claim an answer")
	}
	changed, ok = FileChangedSince("/tmp", "abc", "../secret")
	if changed || ok {
		t.Fatal("path traversal should not claim an answer")
	}
}

func TestFileChangedSinceStubGit(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "git")
	script := "#!/bin/sh\n" +
		`if [ "$1" = "-C" ]; then shift 2; fi
if [ "$1" = "diff" ]; then
  if [ "$3" = "changed" ]; then exit 1; fi
  exit 0
fi
exit 0
`
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	changed, ok := FileChangedSince("/repo", "same", "file.go")
	if !ok || changed {
		t.Fatalf("unchanged: changed=%v ok=%v", changed, ok)
	}
	changed, ok = FileChangedSince("/repo", "changed", "file.go")
	if !ok || !changed {
		t.Fatalf("changed: changed=%v ok=%v", changed, ok)
	}
}

func tryRun(dir string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %v: %v\n%s", name, args, err, out)
	}
	return nil
}

func run(t *testing.T, dir string, name string, args ...string) {
	t.Helper()
	if err := tryRun(dir, name, args...); err != nil {
		t.Fatal(err)
	}
}
