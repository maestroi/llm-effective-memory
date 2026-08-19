package memory

import (
	"encoding/json"
	"strings"
	"time"
)

const (
	KindMemory   = "memory"
	KindDecision = "decision"
	KindHandoff  = "handoff"
	KindTask     = "task"

	DefaultSearchLimit = 5
	MaxSearchLimit     = 20
	DefaultClaimTTL    = 8 * time.Hour

	maxTitle    = 200
	maxSummary  = 800
	maxDetails  = 8000
	maxReason   = 4000
	maxQuery    = 300
	maxAgent    = 80
	maxTask     = 300
	maxPath     = 400
	maxList     = 20
	maxListItem = 400
	maxSource   = 400
	maxCommit   = 64
)

var memoryTypes = map[string]struct{}{
	"architecture": {},
	"constraint":   {},
	"convention":   {},
	"discovery":    {},
	"workaround":   {},
	"integration":  {},
	"operational":  {},
	"fact":         {},
}

var confidenceLevels = map[string]struct{}{
	"high":   {},
	"medium": {},
	"low":    {},
}

var taskStatuses = map[string]struct{}{
	"active":    {},
	"completed": {},
	"abandoned": {},
}

type Memory struct {
	ID               string `json:"id"`
	Type             string `json:"type"`
	Title            string `json:"title"`
	Summary          string `json:"summary"`
	Details          string `json:"details,omitempty"`
	SourceType       string `json:"source_type,omitempty"`
	SourcePath       string `json:"source_path,omitempty"`
	SourceCommit     string `json:"source_commit,omitempty"`
	Confidence       string `json:"confidence"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
	SupersededBy     string `json:"superseded_by,omitempty"`
	PotentiallyStale *bool  `json:"potentially_stale,omitempty"`
}

type Decision struct {
	ID               string `json:"id"`
	Topic            string `json:"topic"`
	Decision         string `json:"decision"`
	Reason           string `json:"reason"`
	SourcePath       string `json:"source_path,omitempty"`
	SourceCommit     string `json:"source_commit,omitempty"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
	SupersededBy     string `json:"superseded_by,omitempty"`
	PotentiallyStale *bool  `json:"potentially_stale,omitempty"`
}

type Handoff struct {
	ID           string   `json:"id"`
	Agent        string   `json:"agent"`
	Task         string   `json:"task"`
	Status       string   `json:"status"`
	Summary      string   `json:"summary"`
	Files        []string `json:"files,omitempty"`
	Decisions    []string `json:"decisions,omitempty"`
	Unresolved   []string `json:"unresolved,omitempty"`
	NextStep     string   `json:"next_step,omitempty"`
	SourceCommit string   `json:"source_commit,omitempty"`
	CreatedAt    string   `json:"created_at"`
}

type Task struct {
	ID        string   `json:"id"`
	Agent     string   `json:"agent"`
	Task      string   `json:"task"`
	Status    string   `json:"status"`
	Paths     []string `json:"paths,omitempty"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
	ExpiresAt string   `json:"expires_at"`
}

type Hit struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	Title        string `json:"title"`
	Summary      string `json:"summary"`
	SourcePath   string `json:"source_path,omitempty"`
	SourceCommit string `json:"source_commit,omitempty"`
	Superseded   bool   `json:"superseded,omitempty"`
}

type Status struct {
	Project           string `json:"project"`
	Database          string `json:"database"`
	Memories          int    `json:"memories"`
	Decisions         int    `json:"decisions"`
	Handoffs          int    `json:"handoffs"`
	ActiveTasks       int    `json:"active_tasks"`
	SupersededRecords int    `json:"superseded_records"`
}

type AddMemoryInput struct {
	Type         string
	Title        string
	Summary      string
	Details      string
	SourceType   string
	SourcePath   string
	SourceCommit string
	Confidence   string
}

type AddDecisionInput struct {
	Topic        string
	Decision     string
	Reason       string
	SourcePath   string
	SourceCommit string
}

type AddHandoffInput struct {
	Agent        string
	Task         string
	Status       string
	Summary      string
	Files        []string
	Decisions    []string
	Unresolved   []string
	NextStep     string
	SourceCommit string
}

type ClaimTaskInput struct {
	Agent string
	Task  string
	Paths []string
	TTL   time.Duration
}

func nowRFC3339() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}

func encodeJSONList(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func decodeJSONList(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" || s == "[]" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil
	}
	return out
}

func ptrBool(v bool) *bool { return &v }
