package memory

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

func clampLimit(limit int) int {
	if limit <= 0 {
		return DefaultSearchLimit
	}
	if limit > MaxSearchLimit {
		return MaxSearchLimit
	}
	return limit
}

func requireText(name, s string, min, max int) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) < min {
		return "", fmt.Errorf("%s is required", name)
	}
	if utf8.RuneCountInString(s) > max {
		return "", fmt.Errorf("%s exceeds %d characters", name, max)
	}
	return s, nil
}

func optionalText(name, s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		return "", fmt.Errorf("%s exceeds %d characters", name, max)
	}
	return s, nil
}

func optionalPath(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if strings.Contains(s, "..") {
		return "", fmt.Errorf("source_path must be a repository-relative path")
	}
	return optionalText("source_path", s, maxPath)
}

func validateMemoryType(t string) (string, error) {
	t = strings.ToLower(strings.TrimSpace(t))
	if _, ok := memoryTypes[t]; !ok {
		return "", fmt.Errorf("type must be one of: architecture, constraint, convention, discovery, workaround, integration, operational, fact")
	}
	return t, nil
}

func validateConfidence(c string) (string, error) {
	c = strings.ToLower(strings.TrimSpace(c))
	if c == "" {
		return "medium", nil
	}
	if _, ok := confidenceLevels[c]; !ok {
		return "", fmt.Errorf("confidence must be high, medium, or low")
	}
	return c, nil
}

func validateTaskStatus(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if _, ok := taskStatuses[s]; !ok {
		return "", fmt.Errorf("status must be active, completed, or abandoned")
	}
	return s, nil
}

func validateHandoffStatus(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "done", "blocked", "in_progress", "abandoned", "complete", "completed":
		if s == "complete" {
			s = "done"
		}
		if s == "completed" {
			s = "done"
		}
		return s, nil
	case "":
		return "", fmt.Errorf("status is required")
	default:
		return optionalText("status", s, 40)
	}
}

func validateList(name string, items []string) ([]string, error) {
	if len(items) > maxList {
		return nil, fmt.Errorf("%s: at most %d items", name, maxList)
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		it = strings.TrimSpace(it)
		if it == "" {
			continue
		}
		if utf8.RuneCountInString(it) > maxListItem {
			return nil, fmt.Errorf("%s item exceeds %d characters", name, maxListItem)
		}
		out = append(out, it)
	}
	return out, nil
}

func (in *AddMemoryInput) normalize() error {
	var err error
	if in.Type, err = validateMemoryType(in.Type); err != nil {
		return err
	}
	if in.Title, err = requireText("title", in.Title, 3, maxTitle); err != nil {
		return err
	}
	if in.Summary, err = requireText("summary", in.Summary, 8, maxSummary); err != nil {
		return err
	}
	if in.Details, err = optionalText("details", in.Details, maxDetails); err != nil {
		return err
	}
	if in.SourceType, err = optionalText("source_type", in.SourceType, 40); err != nil {
		return err
	}
	if in.SourcePath, err = optionalPath(in.SourcePath); err != nil {
		return err
	}
	if in.SourceCommit, err = optionalText("source_commit", in.SourceCommit, maxCommit); err != nil {
		return err
	}
	if in.Confidence, err = validateConfidence(in.Confidence); err != nil {
		return err
	}
	return nil
}

func (in *AddDecisionInput) normalize() error {
	var err error
	if in.Topic, err = requireText("topic", in.Topic, 3, maxTitle); err != nil {
		return err
	}
	if in.Decision, err = requireText("decision", in.Decision, 8, maxSummary); err != nil {
		return err
	}
	if in.Reason, err = requireText("reason", in.Reason, 8, maxReason); err != nil {
		return err
	}
	if in.SourcePath, err = optionalPath(in.SourcePath); err != nil {
		return err
	}
	if in.SourceCommit, err = optionalText("source_commit", in.SourceCommit, maxCommit); err != nil {
		return err
	}
	return nil
}

func (in *AddHandoffInput) normalize() error {
	var err error
	if in.Agent, err = requireText("agent", in.Agent, 1, maxAgent); err != nil {
		return err
	}
	if in.Task, err = requireText("task", in.Task, 3, maxTask); err != nil {
		return err
	}
	if in.Status, err = validateHandoffStatus(in.Status); err != nil {
		return err
	}
	if in.Summary, err = requireText("summary", in.Summary, 8, maxSummary); err != nil {
		return err
	}
	if in.NextStep, err = optionalText("next_step", in.NextStep, maxSummary); err != nil {
		return err
	}
	if in.SourceCommit, err = optionalText("source_commit", in.SourceCommit, maxCommit); err != nil {
		return err
	}
	if in.Files, err = validateList("files", in.Files); err != nil {
		return err
	}
	if in.Decisions, err = validateList("decisions", in.Decisions); err != nil {
		return err
	}
	if in.Unresolved, err = validateList("unresolved", in.Unresolved); err != nil {
		return err
	}
	return nil
}

func (in *ClaimTaskInput) normalize() error {
	var err error
	if in.Agent, err = requireText("agent", in.Agent, 1, maxAgent); err != nil {
		return err
	}
	if in.Task, err = requireText("task", in.Task, 3, maxTask); err != nil {
		return err
	}
	if in.Paths, err = validateList("paths", in.Paths); err != nil {
		return err
	}
	if in.TTL <= 0 {
		in.TTL = DefaultClaimTTL
	}
	if in.TTL > 72*time.Hour {
		in.TTL = 72 * time.Hour
	}
	return nil
}
