// Command platform-probe samples redacted page structure and checks the MCP surface.
package main

import (
	"context"
	"encoding/json"
	"errors"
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
  go run ./cmd/platform-probe probe  -platform <platform[:profile]> [-bin ./bin/ai-social-mcp] [-home <same-origin-url>]
  go run ./cmd/platform-probe verify -platform <platform[:profile]> [-bin ./bin/ai-social-mcp] [-version <ver>]`)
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

type inspectResult struct {
	State        string
	Code         string
	Account      string
	Capabilities []string
	Data         map[string]any
}

func (r inspectResult) check(operation string) error {
	if r.State != "ok" || r.Code != "" {
		if r.Code == "" {
			return fmt.Errorf("%s failed", operation)
		}
		return fmt.Errorf("%s failed (%s)", operation, r.Code)
	}
	return nil
}

func inspect(ctx context.Context, sess *mcp.ClientSession, args map[string]any) (inspectResult, error) {
	var out inspectResult
	res, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: "social_inspect", Arguments: args})
	if err != nil {
		return out, errors.New("social_inspect call failed")
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil || json.Unmarshal(b, &out) != nil {
		return out, errors.New("invalid social_inspect response")
	}
	if res.IsError && out.Code == "" {
		return out, errors.New("social_inspect returned an unspecified error")
	}
	return out, nil
}

func releaseSession(sess *mcp.ClientSession, platform string, result *error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	released, err := inspect(ctx, sess, map[string]any{"platform": platform, "session": "release"})
	if err == nil {
		err = released.check("release session")
	}
	if err == nil && released.Data["released"] != true {
		err = errors.New("session release was not confirmed")
	}
	*result = errors.Join(*result, err)
}
