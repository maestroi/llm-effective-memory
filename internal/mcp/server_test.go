package mcpserver

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/maestroi/llm-effective-memory/internal/db"
	"github.com/maestroi/llm-effective-memory/internal/memory"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMemorySearchGetRoundTrip(t *testing.T) {
	dir := t.TempDir()
	sqlDB, err := db.Open(filepath.Join(dir, "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	store := memory.New(sqlDB, dir, filepath.Join(dir, "memory.db"))
	ctx := context.Background()
	if _, err := store.AddMemory(ctx, memory.AddMemoryInput{
		Type:    "constraint",
		Title:   "Retry policy",
		Summary: "Retry transport errors and HTTP 5xx only",
		Details: "Do not retry HTTP 4xx. This detail must not appear in search hits.",
	}); err != nil {
		t.Fatal(err)
	}

	server := NewServer(store)
	t1, t2 := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, t1, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	session, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })

	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "memory_search",
		Arguments: map[string]any{"query": "retry transport", "limit": 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("search error: %+v", res)
	}
	raw, _ := json.Marshal(res.StructuredContent)
	if !json.Valid(raw) {
		t.Fatalf("invalid structured content: %v", res.StructuredContent)
	}
	s := string(raw)
	if !contains(s, "mem_1") {
		t.Fatalf("missing id in %s", s)
	}
	if contains(s, "Do not retry HTTP 4xx") {
		t.Fatalf("search leaked details: %s", s)
	}

	got, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "memory_get",
		Arguments: map[string]any{"id": "mem_1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(got.StructuredContent)
	if !contains(string(raw), "Do not retry HTTP 4xx") {
		t.Fatalf("get missing details: %s", raw)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || (len(s) > 0 && indexOf(s, sub) >= 0))
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
