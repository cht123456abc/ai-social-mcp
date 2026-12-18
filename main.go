package main

import (
	"fmt"
	"os"

	"github.com/cht123456abc/ai-social-mcp/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "ai-social-mcp: startup or transport failed: %v\n", err)
		os.Exit(1)
	}
}
