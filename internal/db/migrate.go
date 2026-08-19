package db

import (
	"database/sql"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/maestroi/llm-effective-memory/migrations"
)

func Migrate(db *sql.DB) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at TEXT NOT NULL
		)`); err != nil {
		return fmt.Errorf("schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(migrations.SQL, ".")
	if err != nil {
		return err
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		files = append(files, e.Name())
	}
	sort.Strings(files)

	for _, name := range files {
		version, err := parseVersion(name)
		if err != nil {
			return err
		}
		var n int
		if err := db.QueryRow(`SELECT COUNT(1) FROM schema_migrations WHERE version = ?`, version).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		body, err := fs.ReadFile(migrations.SQL, name)
		if err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if err := execScript(tx, string(body)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := tx.Exec(
			`INSERT INTO schema_migrations(version, applied_at) VALUES (?, ?)`,
			version, time.Now().UTC().Format(time.RFC3339),
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func execScript(tx *sql.Tx, body string) error {
	for _, stmt := range splitSQL(body) {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("%w in %q", err, preview(stmt))
		}
	}
	return nil
}

func splitSQL(body string) []string {
	var stmts []string
	var b strings.Builder
	depth := 0
	for _, line := range strings.Split(body, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "--") {
			continue
		}
		upper := strings.ToUpper(trim)
		if strings.HasSuffix(upper, " BEGIN") || upper == "BEGIN" {
			depth++
		}
		b.WriteString(line)
		b.WriteByte('\n')
		if strings.HasPrefix(upper, "END") {
			if depth > 0 {
				depth--
			}
		}
		if depth == 0 && strings.HasSuffix(trim, ";") {
			s := strings.TrimSpace(b.String())
			s = strings.TrimSuffix(s, ";")
			if s != "" {
				stmts = append(stmts, s)
			}
			b.Reset()
		}
	}
	if s := strings.TrimSpace(b.String()); s != "" {
		stmts = append(stmts, s)
	}
	return stmts
}

func preview(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 80 {
		return s[:80] + "..."
	}
	return s
}

func parseVersion(name string) (int, error) {
	base := strings.TrimSuffix(name, ".sql")
	num, _, _ := strings.Cut(base, "_")
	v, err := strconv.Atoi(num)
	if err != nil {
		return 0, fmt.Errorf("migration filename %q must start with a number", name)
	}
	return v, nil
}
