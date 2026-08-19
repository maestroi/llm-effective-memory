package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/maestroi/llm-effective-memory/internal/db"
	"github.com/maestroi/llm-effective-memory/internal/install"
	mcpserver "github.com/maestroi/llm-effective-memory/internal/mcp"
	"github.com/maestroi/llm-effective-memory/internal/memory"
	"github.com/maestroi/llm-effective-memory/prompts"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "agent-memory: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		args = []string{"help"}
	}
	switch args[0] {
	case "mcp":
		return cmdMCP()
	case "init":
		return cmdInit(args[1:])
	case "status":
		return cmdStatus(args[1:])
	case "search":
		return cmdSearch(args[1:])
	case "onboard":
		return cmdOnboard(args[1:])
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	case "version", "-v", "--version":
		fmt.Println(mcpserver.Version)
		return nil
	default:
		return fmt.Errorf("unknown command %q\n%s", args[0], usage)
	}
}

const usage = `agent-memory — project-local memory for coding agents

Commands:
  mcp                 run the MCP server on stdio
  init                create .agent/memory.db, gitignore, optional instructions
  status              show record counts
  search <query>      search compact summaries
  onboard             print the onboarding prompt
  version             print version

Init flags:
  --instructions      add/update AGENTS.md, CLAUDE.md, Cursor rule
  --mcp-config        add agent-memory to .mcp.json, .cursor/mcp.json, .codex/config.toml
  --root PATH         project root (default: detect from cwd)
`

func cmdMCP() error {
	root, err := db.FindRoot("")
	if err != nil {
		return err
	}
	store, sqlDB, err := memory.Open(root)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	return mcpserver.Run(context.Background(), store)
}

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	instructions := fs.Bool("instructions", false, "install agent instruction snippets")
	mcpConfig := fs.Bool("mcp-config", false, "write MCP client config files")
	rootFlag := fs.String("root", "", "project root")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root := *rootFlag
	var err error
	if root == "" {
		root, err = db.FindRoot("")
		if err != nil {
			return err
		}
	}
	store, sqlDB, err := memory.Open(root)
	if err != nil {
		return err
	}
	sqlDB.Close()
	res, err := install.Run(install.Options{Root: root, Instructions: *instructions, MCPConfig: *mcpConfig})
	if err != nil {
		return err
	}
	fmt.Printf("Initialized %s\n", res.Database)
	for _, p := range append(append([]string{}, res.Wrote...), res.Updated...) {
		fmt.Printf("  %s\n", p)
	}
	_ = store
	return nil
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	rootFlag := fs.String("root", "", "project root")
	if err := fs.Parse(args); err != nil {
		return err
	}
	store, sqlDB, err := openStore(*rootFlag)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	st, err := store.Status(context.Background())
	if err != nil {
		return err
	}
	fmt.Printf("Project: %s\nDatabase: %s\n\nMemories: %d\nDecisions: %d\nHandoffs: %d\nActive tasks: %d\nSuperseded records: %d\n",
		st.Project, st.Database, st.Memories, st.Decisions, st.Handoffs, st.ActiveTasks, st.SupersededRecords)
	return nil
}

func cmdSearch(args []string) error {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	rootFlag := fs.String("root", "", "project root")
	limit := fs.Int("limit", memory.DefaultSearchLimit, "max results")
	types := fs.String("types", "", "comma-separated type filters")
	if err := fs.Parse(args); err != nil {
		return err
	}
	q := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if q == "" {
		return fmt.Errorf("usage: agent-memory search <query>")
	}
	store, sqlDB, err := openStore(*rootFlag)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	var typeList []string
	if *types != "" {
		typeList = strings.Split(*types, ",")
	}
	hits, err := store.Search(context.Background(), q, typeList, *limit)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(hits)
}

func cmdOnboard(args []string) error {
	fs := flag.NewFlagSet("onboard", flag.ContinueOnError)
	rootFlag := fs.String("root", "", "project root")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root := *rootFlag
	if root == "" {
		if r, err := db.FindRoot(""); err == nil {
			root = r
		}
	}
	if root != "" {
		p := filepath.Join(root, ".agent", "onboarding.md")
		if b, err := os.ReadFile(p); err == nil {
			fmt.Print(string(b))
			fmt.Fprintf(os.Stderr, "\n# source: %s\n", p)
			return nil
		}
	}
	fmt.Print(string(prompts.Onboarding))
	return nil
}

func openStore(root string) (*memory.Store, interface{ Close() error }, error) {
	var err error
	if root == "" {
		root, err = db.FindRoot("")
		if err != nil {
			return nil, nil, err
		}
	}
	store, sqlDB, err := memory.Open(root)
	if err != nil {
		return nil, nil, err
	}
	return store, sqlDB, nil
}
