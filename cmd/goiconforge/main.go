package main

import (
	"os"

	"iconforge/internal/generator"
	"iconforge/internal/mcp"
)

func main() {
	args := os.Args[1:]

	// Check if first argument is "mcp" to run MCP server
	if len(args) > 0 && args[0] == "mcp" {
		server := mcp.NewServer()
		if err := server.ServeStdio(); err != nil {
			os.Exit(1)
		}
		return
	}

	// Default behavior: run CLI generator
	generator.Run(args)
}
