package install

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/maestroi/llm-effective-memory/prompts"
	"github.com/maestroi/llm-effective-memory/templates"
)

const (
	StartMark = "<!-- agent-memory:start -->"
	EndMark   = "<!-- agent-memory:end -->"
)

type Options struct {
	Root         string
	Instructions bool
	MCPConfig    bool
}

type Result struct {
	Root     string
	Database string
	Wrote    []string
	Updated  []string
}

func Run(opt Options) (Result, error) {
	var res Result
	res.Root = opt.Root
	agentDir := filepath.Join(opt.Root, ".agent")
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		return res, err
	}
	res.Database = filepath.Join(agentDir, "memory.db")

	giChanged, err := ensureGitignore(opt.Root)
	if err != nil {
		return res, err
	}
	if giChanged {
		res.Updated = append(res.Updated, ".gitignore")
	}

	onboardDst := filepath.Join(agentDir, "onboarding.md")
	wroteOnboard, err := writeIfChanged(onboardDst, prompts.Onboarding)
	if err != nil {
		return res, err
	}
	if wroteOnboard {
		res.Wrote = append(res.Wrote, filepath.Join(".agent", "onboarding.md"))
	}

	if opt.Instructions {
		if err := upsertInstructions(opt.Root, &res); err != nil {
			return res, err
		}
	}
	if opt.MCPConfig {
		if err := upsertMCPConfigs(opt.Root, &res); err != nil {
			return res, err
		}
	}
	return res, nil
}

func writeIfChanged(path string, body []byte) (bool, error) {
	cur, err := os.ReadFile(path)
	if err == nil && string(cur) == string(body) {
		return false, nil
	}
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		return false, err
	}
	return true, nil
}

func ensureGitignore(root string) (bool, error) {
	path := filepath.Join(root, ".gitignore")
	needed := []string{
		".agent/memory.db",
		".agent/memory.db-wal",
		".agent/memory.db-shm",
		".agent/*.db",
		".agent/*.db-*",
		".agent/bin/",
	}
	var existing string
	b, err := os.ReadFile(path)
	if err == nil {
		existing = string(b)
	} else if !os.IsNotExist(err) {
		return false, err
	}
	var add []string
	for _, line := range needed {
		if !gitignoreHas(existing, line) {
			add = append(add, line)
		}
	}
	if len(add) == 0 {
		return false, nil
	}
	out := existing
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	if out != "" && !strings.Contains(out, "agent-memory") {
		out += "\n# agent-memory\n"
	} else if out == "" {
		out = "# agent-memory\n"
	}
	out += strings.Join(add, "\n") + "\n"
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

func gitignoreHas(content, line string) bool {
	for _, l := range strings.Split(content, "\n") {
		if strings.TrimSpace(l) == line {
			return true
		}
	}
	return false
}

func upsertInstructions(root string, res *Result) error {
	if err := upsertFile(filepath.Join(root, "AGENTS.md"), templates.Agents, res, "AGENTS.md"); err != nil {
		return err
	}
	if err := upsertFile(filepath.Join(root, "CLAUDE.md"), templates.Claude, res, "CLAUDE.md"); err != nil {
		return err
	}
	rulesDir := filepath.Join(root, ".cursor", "rules")
	if err := os.MkdirAll(rulesDir, 0o755); err != nil {
		return err
	}
	return upsertFile(filepath.Join(rulesDir, "shared-memory.mdc"), templates.Cursor, res, ".cursor/rules/shared-memory.mdc")
}

func upsertFile(path, body string, res *Result, rel string) error {
	created := false
	cur, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		created = true
		cur = nil
	}
	next, err := UpsertSection(string(cur), body)
	if err != nil {
		return err
	}
	if next == string(cur) {
		return nil
	}
	if err := os.WriteFile(path, []byte(next), 0o644); err != nil {
		return err
	}
	if created {
		res.Wrote = append(res.Wrote, rel)
	} else {
		res.Updated = append(res.Updated, rel)
	}
	return nil
}

func innerPolicy(body string) string {
	start := strings.Index(body, StartMark)
	end := strings.Index(body, EndMark)
	if start >= 0 && end > start {
		return strings.TrimSpace(body[start+len(StartMark) : end])
	}
	return strings.TrimSpace(body)
}

func wrapSection(inner string) string {
	return StartMark + "\n\n" + strings.TrimSpace(inner) + "\n\n" + EndMark + "\n"
}

func UpsertSection(existing, body string) (string, error) {
	section := wrapSection(innerPolicy(body))
	if existing == "" {
		if strings.Contains(body, StartMark) && strings.Contains(body, EndMark) {
			return strings.TrimSpace(body) + "\n", nil
		}
		return section, nil
	}
	start := strings.Index(existing, StartMark)
	end := strings.Index(existing, EndMark)
	if start >= 0 && end >= 0 && end > start {
		end += len(EndMark)
		for end < len(existing) && (existing[end] == '\n' || existing[end] == '\r') {
			end++
		}
		return existing[:start] + section + existing[end:], nil
	}
	if start >= 0 || end >= 0 {
		return "", fmt.Errorf("unbalanced %s / %s markers", StartMark, EndMark)
	}
	out := existing
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out + "\n" + section, nil
}

func upsertMCPConfigs(root string, res *Result) error {
	if err := mergeJSONMCP(filepath.Join(root, ".mcp.json"), res, ".mcp.json"); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(root, ".cursor"), 0o755); err != nil {
		return err
	}
	if err := mergeJSONMCP(filepath.Join(root, ".cursor", "mcp.json"), res, ".cursor/mcp.json"); err != nil {
		return err
	}
	return upsertCodexTOML(filepath.Join(root, ".codex", "config.toml"), res)
}

func mergeJSONMCP(path string, res *Result, rel string) error {
	entry := map[string]any{
		"command": "agent-memory",
		"args":    []string{"mcp"},
	}
	data := map[string]any{"mcpServers": map[string]any{}}
	created := false
	b, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		created = true
	} else if err := json.Unmarshal(b, &data); err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	servers, _ := data["mcpServers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
		data["mcpServers"] = servers
	}
	if _, exists := servers["agent-memory"]; exists {
		return nil
	}
	servers["agent-memory"] = entry
	out, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, append(out, '\n'), 0o644); err != nil {
		return err
	}
	if created {
		res.Wrote = append(res.Wrote, rel)
	} else {
		res.Updated = append(res.Updated, rel)
	}
	return nil
}

func upsertCodexTOML(path string, res *Result) error {
	const block = `[mcp_servers.agent-memory]
command = "agent-memory"
args = ["mcp"]
`
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if strings.Contains(string(b), "[mcp_servers.agent-memory]") {
		return nil
	}
	created := err != nil
	out := string(b)
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	if out != "" {
		out += "\n"
	}
	out += block
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		return err
	}
	if created {
		res.Wrote = append(res.Wrote, ".codex/config.toml")
	} else {
		res.Updated = append(res.Updated, ".codex/config.toml")
	}
	return nil
}
