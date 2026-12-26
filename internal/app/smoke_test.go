package app

import (
	"context"

	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cht123456abc/ai-social-mcp/internal/social"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func cleanEnv(overrides ...string) []string {
	var env []string
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "AI_SOCIAL_") {
			continue
		}
		env = append(env, entry)
	}
	return append(env, overrides...)
}

func TestStdio(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 80*time.Second)
	defer cancel()
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(dataDir, "tasks.sqlite")
	if err := os.WriteFile(sentinel, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		b, err := os.ReadFile(sentinel)
		if err != nil || string(b) != "outside" {
			t.Error("unexpected access outside product directory", err)
		}
	})
	bin := filepath.Join(root, "bin", "ai-social-mcp")
	if err := os.MkdirAll(filepath.Dir(bin), 0700); err != nil {
		t.Fatal(err)
	}
	// Isolate the smoke database from the local operator's ledger via AI_SOCIAL_DATA_DIR.
	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-ldflags=-s -w", "-o", bin, "../..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = cleanEnv("AI_SOCIAL_DATA_DIR=" + dataDir)
	client, err := mcp.NewClient(&mcp.Implementation{Name: "smoke", Version: "1"}, nil).Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ls, err := client.ListTools(ctx, nil)
	if err != nil || len(ls.Tools) != 5 || client.InitializeResult().ServerInfo.Version != social.Version || social.Version != "3.13.0" {
		t.Fatal("v3 five-tool surface", client.InitializeResult().ServerInfo.Version, err)
	}
	ledger := filepath.Join(dataDir, "v3", "tasks.sqlite")
	if _, err = os.Stat(ledger); !os.IsNotExist(err) {
		t.Fatal("discovery opened the ledger", err)
	}
	if r := callLegacy(t, client, "social_inspect", map[string]any{}); r.Code != "" || r.Data["version"] != social.Version {
		t.Fatal(r)
	}
	if _, err = os.Stat(ledger); err != nil {
		t.Fatal(err)
	}
}

func TestLazyServiceLifecycle(t *testing.T) {
	calls := 0
	l := &lazyService{open: func() (*social.Service, error) {
		calls++
		if calls == 1 {
			return nil, os.ErrPermission
		}
		return social.New(":memory:", nil)
	}}
	if _, err := l.get(); err != os.ErrPermission {
		t.Fatal(err)
	}
	results := make(chan *social.Service, 12)
	for range cap(results) {
		go func() {
			s, err := l.get()
			if err != nil {
				t.Error(err)
			}
			results <- s
		}()
	}
	first := <-results
	for i := 1; i < cap(results); i++ {
		if <-results != first {
			t.Fatal("multiple services")
		}
	}
	l.close()
	if s, err := l.get(); err == nil || s != nil || calls != 2 {
		t.Fatal("reopened after shutdown", calls)
	}
}
