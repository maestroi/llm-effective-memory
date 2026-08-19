package mcpserver

import (
	"context"

	"github.com/maestroi/llm-effective-memory/internal/memory"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Version is overwritten at release time via -ldflags.
var Version = "dev"

const serverInstructions = `Project-local durable memory for coding agents. Search selectively when prior decisions, constraints, investigations, or handoffs may affect the current task. Do not search for isolated work. Keep queries narrow and limits small. Repository state and user instructions beat memory.`

type Handler struct {
	Store *memory.Store
}

func NewServer(store *memory.Store) *mcp.Server {
	h := &Handler{Store: store}
	server := mcp.NewServer(&mcp.Implementation{Name: "agent-memory", Version: Version}, &mcp.ServerOptions{
		Instructions: serverInstructions,
	})
	h.register(server)
	return server
}

func Run(ctx context.Context, store *memory.Store) error {
	return NewServer(store).Run(ctx, &mcp.StdioTransport{})
}

func (h *Handler) register(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{Name: "memory_search", Description: descSearch}, h.search)
	mcp.AddTool(server, &mcp.Tool{Name: "memory_get", Description: descGet}, h.get)
	mcp.AddTool(server, &mcp.Tool{Name: "memory_add", Description: descMemoryAdd}, h.addMemory)
	mcp.AddTool(server, &mcp.Tool{Name: "decision_add", Description: descDecisionAdd}, h.addDecision)
	mcp.AddTool(server, &mcp.Tool{Name: "decision_get", Description: descDecisionGet}, h.getDecision)
	mcp.AddTool(server, &mcp.Tool{Name: "decision_supersede", Description: descDecisionSupersede}, h.supersede)
	mcp.AddTool(server, &mcp.Tool{Name: "handoff_add", Description: descHandoffAdd}, h.addHandoff)
	mcp.AddTool(server, &mcp.Tool{Name: "handoff_latest", Description: descHandoffLatest}, h.latestHandoff)
	mcp.AddTool(server, &mcp.Tool{Name: "task_claim", Description: descTaskClaim}, h.claim)
	mcp.AddTool(server, &mcp.Tool{Name: "task_release", Description: descTaskRelease}, h.release)
	mcp.AddTool(server, &mcp.Tool{Name: "task_list_active", Description: descTaskList}, h.listActive)
}

type searchIn struct {
	Query string   `json:"query" jsonschema:"narrow search query for decisions, memories, or handoffs"`
	Types []string `json:"types,omitempty" jsonschema:"optional filters: architecture, constraint, convention, discovery, workaround, integration, operational, fact, decision, handoff"`
	Limit int      `json:"limit,omitempty" jsonschema:"max results, default 5, max 20"`
}

type searchOut struct {
	Results []memory.Hit `json:"results" jsonschema:"compact summaries; call memory_get for full records"`
}

func (h *Handler) search(ctx context.Context, _ *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, searchOut, error) {
	hits, err := h.Store.Search(ctx, in.Query, in.Types, in.Limit)
	if err != nil {
		return nil, searchOut{}, err
	}
	return nil, searchOut{Results: hits}, nil
}

type idIn struct {
	ID string `json:"id" jsonschema:"record id such as mem_1, dec_1, hof_1, or tsk_1"`
}

func (h *Handler) get(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, any, error) {
	rec, err := h.Store.Get(ctx, in.ID)
	return nil, rec, err
}

type memoryAddIn struct {
	Type         string `json:"type" jsonschema:"architecture, constraint, convention, discovery, workaround, integration, operational, or fact"`
	Title        string `json:"title" jsonschema:"short title, not a transcript"`
	Summary      string `json:"summary" jsonschema:"one or two sentence durable fact"`
	Details      string `json:"details,omitempty" jsonschema:"optional extra durable detail; do not paste logs or source code"`
	SourceType   string `json:"source_type,omitempty" jsonschema:"optional: agent, user, onboarding, repo"`
	SourcePath   string `json:"source_path,omitempty" jsonschema:"optional repository-relative file path"`
	SourceCommit string `json:"source_commit,omitempty" jsonschema:"optional git commit SHA"`
	Confidence   string `json:"confidence,omitempty" jsonschema:"high, medium, or low; default medium"`
}

func (h *Handler) addMemory(ctx context.Context, _ *mcp.CallToolRequest, in memoryAddIn) (*mcp.CallToolResult, *memory.Memory, error) {
	m, err := h.Store.AddMemory(ctx, memory.AddMemoryInput{
		Type: in.Type, Title: in.Title, Summary: in.Summary, Details: in.Details,
		SourceType: in.SourceType, SourcePath: in.SourcePath, SourceCommit: in.SourceCommit,
		Confidence: in.Confidence,
	})
	return nil, m, err
}

type decisionAddIn struct {
	Topic        string `json:"topic" jsonschema:"decision topic"`
	Decision     string `json:"decision" jsonschema:"the decision that was adopted"`
	Reason       string `json:"reason" jsonschema:"why this decision was made"`
	SourcePath   string `json:"source_path,omitempty" jsonschema:"optional repository-relative file path"`
	SourceCommit string `json:"source_commit,omitempty" jsonschema:"optional git commit SHA"`
}

func (h *Handler) addDecision(ctx context.Context, _ *mcp.CallToolRequest, in decisionAddIn) (*mcp.CallToolResult, *memory.Decision, error) {
	d, err := h.Store.AddDecision(ctx, memory.AddDecisionInput{
		Topic: in.Topic, Decision: in.Decision, Reason: in.Reason,
		SourcePath: in.SourcePath, SourceCommit: in.SourceCommit,
	})
	return nil, d, err
}

func (h *Handler) getDecision(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, *memory.Decision, error) {
	d, err := h.Store.GetDecision(ctx, in.ID)
	return nil, d, err
}

type supersedeIn struct {
	ID           string `json:"id" jsonschema:"id of the decision being replaced"`
	Topic        string `json:"topic" jsonschema:"decision topic"`
	Decision     string `json:"decision" jsonschema:"the new decision"`
	Reason       string `json:"reason" jsonschema:"why the previous decision is being replaced"`
	SourcePath   string `json:"source_path,omitempty"`
	SourceCommit string `json:"source_commit,omitempty"`
}

func (h *Handler) supersede(ctx context.Context, _ *mcp.CallToolRequest, in supersedeIn) (*mcp.CallToolResult, *memory.Decision, error) {
	d, err := h.Store.SupersedeDecision(ctx, in.ID, memory.AddDecisionInput{
		Topic: in.Topic, Decision: in.Decision, Reason: in.Reason,
		SourcePath: in.SourcePath, SourceCommit: in.SourceCommit,
	})
	return nil, d, err
}

type handoffAddIn struct {
	Agent        string   `json:"agent" jsonschema:"agent name, for example claude, cursor, or codex"`
	Task         string   `json:"task" jsonschema:"short task or topic name"`
	Status       string   `json:"status" jsonschema:"done, blocked, in_progress, or abandoned"`
	Summary      string   `json:"summary" jsonschema:"what happened; not a transcript"`
	Files        []string `json:"files,omitempty" jsonschema:"relevant repository paths"`
	Decisions    []string `json:"decisions,omitempty" jsonschema:"important decisions made during the work"`
	Unresolved   []string `json:"unresolved,omitempty" jsonschema:"open questions or blockers"`
	NextStep     string   `json:"next_step,omitempty" jsonschema:"suggested next step for the following agent"`
	SourceCommit string   `json:"source_commit,omitempty"`
}

func (h *Handler) addHandoff(ctx context.Context, _ *mcp.CallToolRequest, in handoffAddIn) (*mcp.CallToolResult, *memory.Handoff, error) {
	hf, err := h.Store.AddHandoff(ctx, memory.AddHandoffInput{
		Agent: in.Agent, Task: in.Task, Status: in.Status, Summary: in.Summary,
		Files: in.Files, Decisions: in.Decisions, Unresolved: in.Unresolved,
		NextStep: in.NextStep, SourceCommit: in.SourceCommit,
	})
	return nil, hf, err
}

type latestIn struct {
	Task  string `json:"task" jsonschema:"task or topic to look up"`
	Agent string `json:"agent,omitempty" jsonschema:"optional agent name filter"`
}

func (h *Handler) latestHandoff(ctx context.Context, _ *mcp.CallToolRequest, in latestIn) (*mcp.CallToolResult, *memory.Handoff, error) {
	hf, err := h.Store.LatestHandoff(ctx, in.Task, in.Agent)
	return nil, hf, err
}

type claimIn struct {
	Agent string   `json:"agent" jsonschema:"agent name"`
	Task  string   `json:"task" jsonschema:"what this agent is working on"`
	Paths []string `json:"paths,omitempty" jsonschema:"repository paths being changed; claims are advisory"`
}

func (h *Handler) claim(ctx context.Context, _ *mcp.CallToolRequest, in claimIn) (*mcp.CallToolResult, *memory.Task, error) {
	tk, err := h.Store.ClaimTask(ctx, memory.ClaimTaskInput{Agent: in.Agent, Task: in.Task, Paths: in.Paths})
	return nil, tk, err
}

type releaseIn struct {
	ID     string `json:"id" jsonschema:"task id from task_claim"`
	Status string `json:"status" jsonschema:"completed or abandoned"`
}

func (h *Handler) release(ctx context.Context, _ *mcp.CallToolRequest, in releaseIn) (*mcp.CallToolResult, *memory.Task, error) {
	tk, err := h.Store.ReleaseTask(ctx, in.ID, in.Status)
	return nil, tk, err
}

type listOut struct {
	Tasks []memory.Task `json:"tasks"`
}

func (h *Handler) listActive(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listOut, error) {
	tasks, err := h.Store.ListActiveTasks(ctx)
	if err != nil {
		return nil, listOut{}, err
	}
	if tasks == nil {
		tasks = []memory.Task{}
	}
	return nil, listOut{Tasks: tasks}, nil
}

const (
	descSearch = `Search durable project memory for previous decisions, investigations, constraints, blockers, conventions, and agent handoffs.

Use this when prior project history may materially affect the current task.

Do not call it routinely for isolated work.

Use narrow task-specific searches and retrieve full records only when needed. Results are summaries only; call memory_get for details.`

	descGet = `Retrieve a complete memory, decision, handoff, or task record by id (mem_*, dec_*, hof_*, tsk_*).

Call this only after memory_search (or a known id) indicates the record is relevant. Do not fetch records speculatively.

If potentially_stale is true, verify the current repository before trusting the record.`

	descMemoryAdd = `Add durable project knowledge: architecture, constraints, conventions, discoveries, workarounds, integrations, operational notes, or facts.

Require a real title and summary. Do not dump conversation transcripts, logs, source code, or temporary debug output.

Prefer source_path and source_commit over copying file contents.`

	descDecisionAdd = `Record an adopted project decision with topic, decision, and reason.

Do not overwrite history. If a previous decision on this topic exists, use decision_supersede instead of silently replacing it.`

	descDecisionGet = `Retrieve a full decision record by id (dec_*).`

	descDecisionSupersede = `Replace an existing decision with a new one. The old record is kept and marked superseded_by the new id. Never silently mutate the previous decision text.`

	descHandoffAdd = `Record a concise agent handoff after substantial work: status, summary, files, decisions, unresolved issues, and next step.

Do not paste the session transcript.`

	descHandoffLatest = `Fetch the most recent handoff matching a task/topic, optionally filtered by agent. Use before continuing work another agent started.`

	descTaskClaim = `Advise other agents that you are doing substantial work on shared paths. Claims are not exclusive locks and expire automatically (default 8 hours). Skip this for tiny isolated edits.`

	descTaskRelease = `Mark a claimed task completed or abandoned so other agents know the claim is finished.`

	descTaskList = `List active (non-expired) task claims. Check this before substantial changes to shared code when concurrent agent work is likely.`
)
