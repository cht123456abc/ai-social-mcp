// Command platform-probe standardizes two-stage platform onboarding and read-only verification:
//   - probe:  Stage-1 CDP exploration and PII-sanitized DOM/API clue extraction
//   - verify: Stage-2 built-in driver read-only smoke verification (plus Stage-1 guard checks)
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "probe":
		err = runProbe(os.Args[2:])
	case "verify":
		err = runVerify(os.Args[2:])
	case "-h", "--help", "help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "platform-probe %s: %v\n", os.Args[1], err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `Usage:
  go run ./cmd/platform-probe probe  -platform <slug> -home <url> [-list <url>] [-upload <url>] [-api <urls>] [-cookie <name>] [-headed] [-builtin]
  go run ./cmd/platform-probe verify -platform <slug> [-bin ./bin/ai-social-mcp] [-extra <slug>] [-version <ver>]`)
}

func filteredEnv(overrides ...string) []string {
	var env []string
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "AI_SOCIAL_") {
			if strings.HasPrefix(entry, "AI_SOCIAL_CHROME=") || strings.HasPrefix(entry, "AI_SOCIAL_DATA_DIR=") {
				env = append(env, entry)
			}
			continue
		}
		env = append(env, entry)
	}
	return append(env, overrides...)
}

func connectMCP(ctx context.Context, bin string, env []string) (*mcp.ClientSession, error) {
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = env
	client := mcp.NewClient(&mcp.Implementation{Name: "platform-probe", Version: "1.0"}, nil)
	return client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
}

func callTool(ctx context.Context, sess *mcp.ClientSession, name string, args map[string]any) (map[string]any, time.Duration, error) {
	t0 := time.Now()
	res, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	dur := time.Since(t0).Round(10 * time.Millisecond)
	if err != nil {
		return nil, dur, fmt.Errorf("%s: %w", name, err)
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		return nil, dur, fmt.Errorf("%s marshal: %w", name, err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, dur, fmt.Errorf("%s unmarshal: %w", name, err)
	}
	return out, dur, nil
}
