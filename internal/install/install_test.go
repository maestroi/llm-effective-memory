package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpsertSectionIdempotent(t *testing.T) {
	body := "Policy A"
	first, err := UpsertSection("", body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(first, StartMark) || !strings.Contains(first, "Policy A") {
		t.Fatalf("%s", first)
	}
	second, err := UpsertSection(first, "Policy B")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(second, "Policy A") || strings.Count(second, StartMark) != 1 {
		t.Fatalf("replace failed: %s", second)
	}
	prefixed := "# Title\n\nkeep me\n\n" + first
	third, err := UpsertSection(prefixed, "Policy C")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(third, "keep me") || !strings.Contains(third, "Policy C") || strings.Contains(third, "Policy A") {
		t.Fatalf("%s", third)
	}
}

func TestRunIdempotent(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("# Existing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("node_modules/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r1, err := Run(Options{Root: root, Instructions: true, MCPConfig: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(r1.Wrote)+len(r1.Updated) == 0 {
		t.Fatal("expected writes")
	}
	agents1, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	gi1, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	r2, err := Run(Options{Root: root, Instructions: true, MCPConfig: true})
	if err != nil {
		t.Fatal(err)
	}
	_ = r2
	agents2, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	gi2, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if string(agents1) != string(agents2) {
		t.Fatal("AGENTS.md changed on rerun")
	}
	if string(gi1) != string(gi2) {
		t.Fatal(".gitignore changed on rerun")
	}
	if !strings.Contains(string(agents1), "# Existing") {
		t.Fatal("lost existing AGENTS.md content")
	}
	if !strings.Contains(string(gi1), "node_modules/") {
		t.Fatal("lost existing gitignore")
	}
	if !strings.Contains(string(gi1), ".agent/memory.db") {
		t.Fatal("missing db gitignore")
	}
}
