package db

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	AgentDirName = ".agent"
	DBFileName   = "memory.db"
	// GlobalDBPath is reserved for a future global store. Unused in v1.
	GlobalDBPath = "~/.agent-memory/global.db"
)

// FindRoot walks from start (or cwd) to the git/project root.
// Override with AGENT_MEMORY_ROOT. Does not read other repositories' databases.
func FindRoot(start string) (string, error) {
	if env := strings.TrimSpace(os.Getenv("AGENT_MEMORY_ROOT")); env != "" {
		abs, err := filepath.Abs(env)
		if err != nil {
			return "", fmt.Errorf("AGENT_MEMORY_ROOT: %w", err)
		}
		return abs, nil
	}
	if start == "" {
		var err error
		start, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	start, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}

	if root, err := gitTopLevel(start); err == nil && root != "" {
		return root, nil
	}

	dir := start
	for {
		if isProjectRoot(dir) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("could not find project root from %s (not a git repository)", start)
		}
		dir = parent
	}
}

func isProjectRoot(dir string) bool {
	if st, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return st.IsDir() || st.Mode().IsRegular()
	}
	if _, err := os.Stat(filepath.Join(dir, AgentDirName, DBFileName)); err == nil {
		return true
	}
	return false
}

func gitTopLevel(dir string) (string, error) {
	cmd := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel")
	cmd.Env = os.Environ()
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	root := strings.TrimSpace(string(out))
	if root == "" {
		return "", fmt.Errorf("empty git toplevel")
	}
	return filepath.Clean(root), nil
}

// DBPath returns <root>/.agent/memory.db unless AGENT_MEMORY_DB is set.
func DBPath(root string) string {
	if env := strings.TrimSpace(os.Getenv("AGENT_MEMORY_DB")); env != "" {
		return env
	}
	return filepath.Join(root, AgentDirName, DBFileName)
}

// HeadCommit returns the current HEAD SHA, or empty if git is unavailable.
func HeadCommit(root string) string {
	cmd := exec.Command("git", "-C", root, "rev-parse", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// FileChangedSince reports whether path changed after commit (HEAD vs commit).
// ok is false when git cannot answer (missing commit, not a repo, empty inputs).
func FileChangedSince(root, commit, path string) (changed bool, ok bool) {
	commit = strings.TrimSpace(commit)
	path = strings.TrimSpace(path)
	if root == "" || commit == "" || path == "" {
		return false, false
	}
	// Reject path traversal; only repo-relative paths are meaningful.
	if filepath.IsAbs(path) || strings.Contains(path, "..") {
		return false, false
	}
	cmd := exec.Command("git", "-C", root, "diff", "--quiet", commit, "HEAD", "--", path)
	err := cmd.Run()
	if err == nil {
		return false, true
	}
	if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
		return true, true
	}
	return false, false
}
