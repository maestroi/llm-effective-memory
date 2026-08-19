package memory

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/maestroi/llm-effective-memory/internal/db"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "memory.db")
	sqlDB, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	return New(sqlDB, dir, path)
}

func TestAddGetMemory(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	m, err := s.AddMemory(ctx, AddMemoryInput{
		Type:         "architecture",
		Title:        "SQLite per project",
		Summary:      "Each repository has its own .agent/memory.db file.",
		Details:      "No global DB in v1.",
		SourcePath:   "internal/db/open.go",
		SourceCommit: "abc123",
		Confidence:   "high",
		SourceType:   "onboarding",
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != "mem_1" {
		t.Fatalf("id=%s", m.ID)
	}
	got, err := s.GetMemory(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != m.Title || got.Details != "No global DB in v1." {
		t.Fatalf("%+v", got)
	}
}

func TestMemoryAddRejectsShortDump(t *testing.T) {
	s := testStore(t)
	_, err := s.AddMemory(context.Background(), AddMemoryInput{Type: "fact", Title: "x", Summary: "short"})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestSearchFTSAndLimit(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	for i := 0; i < 8; i++ {
		title := "Retry policy " + string(rune('A'+i))
		_, err := s.AddMemory(ctx, AddMemoryInput{
			Type:    "constraint",
			Title:   title,
			Summary: "Retry transport errors and HTTP 5xx only, never 4xx.",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.AddDecision(ctx, AddDecisionInput{
		Topic:    "Retry policy",
		Decision: "Retry transport errors and HTTP 5xx only",
		Reason:   "Client errors are not transient and must fail fast.",
	})
	if err != nil {
		t.Fatal(err)
	}
	hits, err := s.Search(ctx, "retry transport", nil, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 5 {
		t.Fatalf("len=%d want 5: %+v", len(hits), hits)
	}
	for _, h := range hits {
		if h.Summary == "" || h.ID == "" {
			t.Fatalf("compact hit missing fields: %+v", h)
		}
	}
	hits, err = s.Search(ctx, "retry", []string{"decision"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Type != "decision" {
		t.Fatalf("decision filter: %+v", hits)
	}
}

func TestDecisionSupersede(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	old, err := s.AddDecision(ctx, AddDecisionInput{
		Topic:    "Storage",
		Decision: "Use JSON files for agent memory storage",
		Reason:   "Easy to inspect in an editor without extra tools.",
	})
	if err != nil {
		t.Fatal(err)
	}
	neu, err := s.SupersedeDecision(ctx, old.ID, AddDecisionInput{
		Topic:    "Storage",
		Decision: "Use SQLite with FTS5 for agent memory storage",
		Reason:   "Need concurrent readers and compact ranked search.",
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetDecision(ctx, old.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SupersededBy != neu.ID {
		t.Fatalf("old.superseded_by=%s want %s", got.SupersededBy, neu.ID)
	}
	if got.Decision == neu.Decision {
		t.Fatal("old decision text should be unchanged")
	}
	if neu.SupersededBy != "" {
		t.Fatal("new decision should not be superseded")
	}
}

func TestHandoffLatest(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	_, err := s.AddHandoff(ctx, AddHandoffInput{
		Agent:    "claude",
		Task:     "auth subsystem",
		Status:   "done",
		Summary:  "Mapped login flow and session cookie handling.",
		Files:    []string{"internal/auth/session.go"},
		NextStep: "Onboard the token refresh path.",
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.AddHandoff(ctx, AddHandoffInput{
		Agent:      "cursor",
		Task:       "auth subsystem",
		Status:     "blocked",
		Summary:    "Token refresh depends on an undocumented vendor quirk.",
		Unresolved: []string{"Need vendor docs for refresh skew."},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.LatestHandoff(ctx, "auth", "")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != second.ID {
		t.Fatalf("latest=%s want %s", got.ID, second.ID)
	}
	got, err = s.LatestHandoff(ctx, "auth", "claude")
	if err != nil {
		t.Fatal(err)
	}
	if got.Agent != "claude" {
		t.Fatalf("agent=%s", got.Agent)
	}
}

func TestTaskClaimReleaseExpiry(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	c, err := s.ClaimTask(ctx, ClaimTaskInput{
		Agent: "codex",
		Task:  "rewrite retry helper",
		Paths: []string{"internal/provider/retry.go"},
	})
	if err != nil {
		t.Fatal(err)
	}
	active, err := s.ListActiveTasks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 1 {
		t.Fatalf("active=%d", len(active))
	}
	if _, err := s.ReleaseTask(ctx, c.ID, "completed"); err != nil {
		t.Fatal(err)
	}
	active, err = s.ListActiveTasks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 0 {
		t.Fatalf("after release active=%d", len(active))
	}

	exp, err := s.ClaimTask(ctx, ClaimTaskInput{Agent: "claude", Task: "expire me please", Paths: nil})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.sql.Exec(`UPDATE tasks SET expires_at = ? WHERE id = ?`, time.Now().UTC().Add(-time.Hour).Format("2006-01-02T15:04:05.000Z"), exp.ID)
	if err != nil {
		t.Fatal(err)
	}
	active, err = s.ListActiveTasks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 0 {
		t.Fatalf("expired still listed: %+v", active)
	}
	got, err := s.GetTask(ctx, exp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "abandoned" {
		t.Fatalf("status=%s want abandoned", got.Status)
	}
}

func TestConcurrentWrites(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	const n = 20
	var wg sync.WaitGroup
	errc := make(chan error, n)
	wg.Add(n)
	for i := 0; i < n; i++ {
		i := i
		go func() {
			defer wg.Done()
			_, err := s.AddMemory(ctx, AddMemoryInput{
				Type:    "fact",
				Title:   "Concurrent write " + string(rune('A'+i%26)),
				Summary: "SQLite WAL should accept parallel writers with a busy timeout.",
			})
			errc <- err
		}()
	}
	wg.Wait()
	close(errc)
	for err := range errc {
		if err != nil {
			t.Fatal(err)
		}
	}
	st, err := s.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Memories != n {
		t.Fatalf("memories=%d want %d", st.Memories, n)
	}
}

func TestGetUnknownID(t *testing.T) {
	s := testStore(t)
	if _, err := s.Get(context.Background(), "nope"); err == nil {
		t.Fatal("expected error")
	}
}
