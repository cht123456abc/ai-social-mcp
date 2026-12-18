package main

import (
	"fmt"
	"os"

	"github.com/cht123456abc/ai-social-mcp/internal/app"
	"github.com/cht123456abc/ai-social-mcp/internal/onboard"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "onboard" {
		if err := onboard.Run(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "ai-social-mcp onboard: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "ai-social-mcp: startup or transport failed: %v\n", err)
		os.Exit(1)
	}
}
