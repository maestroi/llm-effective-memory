package memory

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/maestroi/llm-effective-memory/internal/db"
)

type Store struct {
	sql  *sql.DB
	root string
	path string
}

func New(sqlDB *sql.DB, root, path string) *Store {
	return &Store{sql: sqlDB, root: root, path: path}
}

func Open(root string) (*Store, *sql.DB, error) {
	path := db.DBPath(root)
	sqlDB, err := db.Open(path)
	if err != nil {
		return nil, nil, err
	}
	return New(sqlDB, root, path), sqlDB, nil
}

func (s *Store) Root() string { return s.root }
func (s *Store) Path() string { return s.path }

func (s *Store) nextID(ctx context.Context, tx *sql.Tx, kind string) (string, error) {
	if _, err := tx.ExecContext(ctx, `UPDATE sequences SET value = value + 1 WHERE name = ?`, kind); err != nil {
		return "", err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT value FROM sequences WHERE name = ?`, kind).Scan(&n); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s_%d", kind, n), nil
}

func (s *Store) AddMemory(ctx context.Context, in AddMemoryInput) (*Memory, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	now := nowRFC3339()
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id, err := s.nextID(ctx, tx, "mem")
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO memories(id, type, title, summary, details, source_type, source_path, source_commit, confidence, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.Type, in.Title, in.Summary, in.Details, in.SourceType, in.SourcePath, in.SourceCommit, in.Confidence, now, now,
	)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetMemory(ctx, id)
}

func (s *Store) GetMemory(ctx context.Context, id string) (*Memory, error) {
	m := &Memory{}
	var superseded sql.NullString
	err := s.sql.QueryRowContext(ctx, `
		SELECT id, type, title, summary, details, source_type, source_path, source_commit, confidence, created_at, updated_at, superseded_by
		FROM memories WHERE id = ?`, id,
	).Scan(&m.ID, &m.Type, &m.Title, &m.Summary, &m.Details, &m.SourceType, &m.SourcePath, &m.SourceCommit, &m.Confidence, &m.CreatedAt, &m.UpdatedAt, &superseded)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("memory %s not found", id)
		}
		return nil, err
	}
	if superseded.Valid {
		m.SupersededBy = superseded.String
	}
	s.markStale(m.SourcePath, m.SourceCommit, func(v bool) { m.PotentiallyStale = ptrBool(v) })
	return m, nil
}

func (s *Store) AddDecision(ctx context.Context, in AddDecisionInput) (*Decision, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	now := nowRFC3339()
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id, err := s.nextID(ctx, tx, "dec")
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO decisions(id, topic, decision, reason, source_path, source_commit, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.Topic, in.Decision, in.Reason, in.SourcePath, in.SourceCommit, now, now,
	)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetDecision(ctx, id)
}

func (s *Store) GetDecision(ctx context.Context, id string) (*Decision, error) {
	d := &Decision{}
	var superseded sql.NullString
	err := s.sql.QueryRowContext(ctx, `
		SELECT id, topic, decision, reason, source_path, source_commit, created_at, updated_at, superseded_by
		FROM decisions WHERE id = ?`, id,
	).Scan(&d.ID, &d.Topic, &d.Decision, &d.Reason, &d.SourcePath, &d.SourceCommit, &d.CreatedAt, &d.UpdatedAt, &superseded)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("decision %s not found", id)
		}
		return nil, err
	}
	if superseded.Valid {
		d.SupersededBy = superseded.String
	}
	s.markStale(d.SourcePath, d.SourceCommit, func(v bool) { d.PotentiallyStale = ptrBool(v) })
	return d, nil
}

func (s *Store) SupersedeDecision(ctx context.Context, oldID string, in AddDecisionInput) (*Decision, error) {
	oldID = strings.TrimSpace(oldID)
	if oldID == "" {
		return nil, fmt.Errorf("id is required")
	}
	if err := in.normalize(); err != nil {
		return nil, err
	}
	now := nowRFC3339()
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var exists string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM decisions WHERE id = ?`, oldID).Scan(&exists); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("decision %s not found", oldID)
		}
		return nil, err
	}
	id, err := s.nextID(ctx, tx, "dec")
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO decisions(id, topic, decision, reason, source_path, source_commit, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.Topic, in.Decision, in.Reason, in.SourcePath, in.SourceCommit, now, now,
	)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE decisions SET superseded_by = ?, updated_at = ? WHERE id = ?`, id, now, oldID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetDecision(ctx, id)
}

func (s *Store) AddHandoff(ctx context.Context, in AddHandoffInput) (*Handoff, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	now := nowRFC3339()
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id, err := s.nextID(ctx, tx, "hof")
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO handoffs(id, agent, task, status, summary, files, decisions, unresolved, next_step, source_commit, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.Agent, in.Task, in.Status, in.Summary,
		encodeJSONList(in.Files), encodeJSONList(in.Decisions), encodeJSONList(in.Unresolved),
		in.NextStep, in.SourceCommit, now,
	)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetHandoff(ctx, id)
}

func (s *Store) GetHandoff(ctx context.Context, id string) (*Handoff, error) {
	h := &Handoff{}
	var files, decisions, unresolved string
	err := s.sql.QueryRowContext(ctx, `
		SELECT id, agent, task, status, summary, files, decisions, unresolved, next_step, source_commit, created_at
		FROM handoffs WHERE id = ?`, id,
	).Scan(&h.ID, &h.Agent, &h.Task, &h.Status, &h.Summary, &files, &decisions, &unresolved, &h.NextStep, &h.SourceCommit, &h.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("handoff %s not found", id)
		}
		return nil, err
	}
	h.Files = decodeJSONList(files)
	h.Decisions = decodeJSONList(decisions)
	h.Unresolved = decodeJSONList(unresolved)
	return h, nil
}

func (s *Store) LatestHandoff(ctx context.Context, task, agent string) (*Handoff, error) {
	task = strings.TrimSpace(task)
	agent = strings.TrimSpace(agent)
	if task == "" {
		return nil, fmt.Errorf("task is required")
	}
	q := `SELECT id FROM handoffs WHERE task LIKE ?`
	args := []any{"%" + task + "%"}
	if agent != "" {
		q += ` AND agent = ?`
		args = append(args, agent)
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT 1`
	var id string
	if err := s.sql.QueryRowContext(ctx, q, args...).Scan(&id); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("no handoff found")
		}
		return nil, err
	}
	return s.GetHandoff(ctx, id)
}

func (s *Store) ClaimTask(ctx context.Context, in ClaimTaskInput) (*Task, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	s.expireClaims(ctx)
	now := time.Now().UTC()
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id, err := s.nextID(ctx, tx, "tsk")
	if err != nil {
		return nil, err
	}
	created := now.Format("2006-01-02T15:04:05.000Z")
	expires := now.Add(in.TTL).Format("2006-01-02T15:04:05.000Z")
	_, err = tx.ExecContext(ctx, `
		INSERT INTO tasks(id, agent, task, status, paths, created_at, updated_at, expires_at)
		VALUES (?, ?, ?, 'active', ?, ?, ?, ?)`,
		id, in.Agent, in.Task, encodeJSONList(in.Paths), created, created, expires,
	)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetTask(ctx, id)
}

func (s *Store) GetTask(ctx context.Context, id string) (*Task, error) {
	t := &Task{}
	var paths string
	err := s.sql.QueryRowContext(ctx, `
		SELECT id, agent, task, status, paths, created_at, updated_at, expires_at
		FROM tasks WHERE id = ?`, id,
	).Scan(&t.ID, &t.Agent, &t.Task, &t.Status, &paths, &t.CreatedAt, &t.UpdatedAt, &t.ExpiresAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("task %s not found", id)
		}
		return nil, err
	}
	t.Paths = decodeJSONList(paths)
	return t, nil
}

func (s *Store) ReleaseTask(ctx context.Context, id, status string) (*Task, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("id is required")
	}
	status, err := validateTaskStatus(status)
	if err != nil {
		return nil, err
	}
	if status == "active" {
		return nil, fmt.Errorf("release status must be completed or abandoned")
	}
	res, err := s.sql.ExecContext(ctx, `
		UPDATE tasks SET status = ?, updated_at = ? WHERE id = ? AND status = 'active'`,
		status, nowRFC3339(), id,
	)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, fmt.Errorf("active task %s not found", id)
	}
	return s.GetTask(ctx, id)
}

func (s *Store) ListActiveTasks(ctx context.Context) ([]Task, error) {
	s.expireClaims(ctx)
	rows, err := s.sql.QueryContext(ctx, `
		SELECT id, agent, task, status, paths, created_at, updated_at, expires_at
		FROM tasks WHERE status = 'active' AND expires_at > ?
		ORDER BY created_at ASC`, nowRFC3339())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Task
	for rows.Next() {
		var t Task
		var paths string
		if err := rows.Scan(&t.ID, &t.Agent, &t.Task, &t.Status, &paths, &t.CreatedAt, &t.UpdatedAt, &t.ExpiresAt); err != nil {
			return nil, err
		}
		t.Paths = decodeJSONList(paths)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) expireClaims(ctx context.Context) {
	_, _ = s.sql.ExecContext(ctx, `
		UPDATE tasks SET status = 'abandoned', updated_at = ?
		WHERE status = 'active' AND expires_at <= ?`, nowRFC3339(), nowRFC3339())
}

func (s *Store) Search(ctx context.Context, query string, types []string, limit int) ([]Hit, error) {
	q, err := requireText("query", query, 1, maxQuery)
	if err != nil {
		return nil, err
	}
	match := ftsQuery(q)
	if match == "" {
		return nil, fmt.Errorf("query has no searchable terms")
	}
	limit = clampLimit(limit)
	typeFilter, args := searchTypeClause(types)
	args = append([]any{match}, args...)
	args = append(args, limit)

	sqlStr := `
		SELECT f.id, f.kind, f.type, f.title, f.summary, f.source_path, f.source_commit,
			CASE
				WHEN f.kind = 'memory' THEN (SELECT superseded_by FROM memories WHERE id = f.id)
				WHEN f.kind = 'decision' THEN (SELECT superseded_by FROM decisions WHERE id = f.id)
				ELSE NULL
			END AS superseded_by
		FROM search_fts f
		WHERE search_fts MATCH ?` + typeFilter + `
		ORDER BY rank
		LIMIT ?`
	rows, err := s.sql.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []Hit
	for rows.Next() {
		var h Hit
		var kind, srcPath, srcCommit string
		var superseded sql.NullString
		if err := rows.Scan(&h.ID, &kind, &h.Type, &h.Title, &h.Summary, &srcPath, &srcCommit, &superseded); err != nil {
			return nil, err
		}
		if kind != KindMemory {
			h.Type = kind
		}
		h.SourcePath = srcPath
		h.SourceCommit = srcCommit
		h.Superseded = superseded.Valid && superseded.String != ""
		hits = append(hits, h)
	}
	if hits == nil {
		hits = []Hit{}
	}
	return hits, rows.Err()
}

func searchTypeClause(types []string) (string, []any) {
	if len(types) == 0 {
		return "", nil
	}
	var kinds []string
	var memTypes []string
	seen := map[string]struct{}{}
	for _, t := range types {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		switch t {
		case KindDecision, KindHandoff, KindMemory:
			kinds = append(kinds, t)
		default:
			if _, ok := memoryTypes[t]; ok {
				memTypes = append(memTypes, t)
			}
		}
	}
	if len(kinds) == 0 && len(memTypes) == 0 {
		return "", nil
	}
	var parts []string
	var args []any
	if len(kinds) > 0 {
		ph := placeholders(len(kinds))
		parts = append(parts, "f.kind IN ("+ph+")")
		for _, k := range kinds {
			args = append(args, k)
		}
	}
	if len(memTypes) > 0 {
		ph := placeholders(len(memTypes))
		parts = append(parts, "(f.kind = 'memory' AND f.type IN ("+ph+"))")
		for _, t := range memTypes {
			args = append(args, t)
		}
	}
	return " AND (" + strings.Join(parts, " OR ") + ")", args
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimRight(strings.Repeat("?,", n), ",")
}

func (s *Store) Get(ctx context.Context, id string) (any, error) {
	id = strings.TrimSpace(id)
	switch {
	case strings.HasPrefix(id, "mem_"):
		return s.GetMemory(ctx, id)
	case strings.HasPrefix(id, "dec_"):
		return s.GetDecision(ctx, id)
	case strings.HasPrefix(id, "hof_"):
		return s.GetHandoff(ctx, id)
	case strings.HasPrefix(id, "tsk_"):
		return s.GetTask(ctx, id)
	default:
		return nil, fmt.Errorf("unknown id %q", id)
	}
}

func (s *Store) Status(ctx context.Context) (Status, error) {
	s.expireClaims(ctx)
	st := Status{
		Project:  filepath.Base(s.root),
		Database: relDB(s.root, s.path),
	}
	queries := []struct {
		dest *int
		sql  string
	}{
		{&st.Memories, `SELECT COUNT(*) FROM memories`},
		{&st.Decisions, `SELECT COUNT(*) FROM decisions`},
		{&st.Handoffs, `SELECT COUNT(*) FROM handoffs`},
		{&st.ActiveTasks, `SELECT COUNT(*) FROM tasks WHERE status = 'active' AND expires_at > ?`},
		{&st.SupersededRecords, `SELECT
			(SELECT COUNT(*) FROM memories WHERE superseded_by IS NOT NULL) +
			(SELECT COUNT(*) FROM decisions WHERE superseded_by IS NOT NULL)`},
	}
	now := nowRFC3339()
	for _, q := range queries {
		var err error
		if strings.Contains(q.sql, "?") {
			err = s.sql.QueryRowContext(ctx, q.sql, now).Scan(q.dest)
		} else {
			err = s.sql.QueryRowContext(ctx, q.sql).Scan(q.dest)
		}
		if err != nil {
			return st, err
		}
	}
	return st, nil
}

func relDB(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return rel
}

func (s *Store) markStale(sourcePath, sourceCommit string, set func(bool)) {
	changed, ok := db.FileChangedSince(s.root, sourceCommit, sourcePath)
	if !ok {
		return
	}
	set(changed)
}
