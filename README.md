# goiconforge (refactored layout)

This repository is a small Go CLI that generates app icons using OpenAI image/chat endpoints and local image processing.

Project layout

- `cmd/goiconforge` - main package with a thin wrapper that calls the internal generator.
- `internal/generator` - contains the CLI logic and helper functions. Entrypoint: `generator.Run(args []string)`
- `dist_icons/` - example output produced by the CLI (kept from original project)

Build & run

Ensure you have Go 1.25+ installed and `OPENAI_API_KEY` set.

Build:

```sh
cd /Users/rebecca/projects/goiconforge
go build -o goiconforge ./cmd/goiconforge
```

Run as CLI (example):

```sh
OPENAI_API_KEY=... ./goiconforge --prompt "minimal red circular app icon" --out dist_icons
```

```sh
OPENAI_API_KEY=... ./goiconforge \
  --prompt "Sleek media-downloader icon: play triangle morphing into download arrow, abstract waveform ring, magenta/pink gradients, clean vector lines, tech-cinematic vibe" \
  --out dist_icons \
  --palette-hint "vibrant pinks, deep magenta, soft glow accents" \
  --master-size 1024
```

Run as MCP Server:

```sh
# Start the MCP server (communicates via stdin/stdout)
./goiconforge mcp

# Or use with Claude Desktop, add to your configuration:
# {
#   "mcpServers": {
#     "goiconforge": {
#       "command": "/path/to/goiconforge",
#       "args": ["mcp"]
#     }
#   }
# }
```

Or during development:

```sh
go run ./cmd/goiconforge --prompt "..."
```

## MCP Server

goiconforge now includes a Model Context Protocol (MCP) server that allows AI coding agents to generate custom application icons programmatically.

### Available MCP Tools

- **`generate_icons`** - Generate a complete set of application icons (ICNS, ICO, PNG sets, SVG)
- **`generate_master_png`** - Generate only the master PNG image
- **`generate_svg`** - Generate only an SVG icon
- **`list_supported_formats`** - List all supported icon formats and sizes

### Available MCP Resources

- **`icons://output/{path}`** - Access generated icon files

### Usage with AI Agents

When using with Claude Desktop or other MCP-compatible clients, the AI agent can:

1. Generate complete icon sets with: `generate_icons` tool
2. Create individual PNG or SVG files with specific tools
3. Access generated files through the resource interface
4. Get information about supported formats and sizes

All tools support the same parameters as the CLI version, including custom models, seeds, palette hints, and output customization.

### Configuration

Set the `OPENAI_API_KEY` environment variable before starting the MCP server.

Notes

- The original `main.go` was replaced with a small shim pointing to `cmd/goiconforge`.
- Module path is `iconforge` as before; no `go.mod` changes were required.
- MCP server functionality is implemented in `internal/mcp/`.

## Testing & Coverage

Run the full test suite:

```sh
go test ./...
```

Generate coverage report (terminal):

```sh
go test ./... -cover
```

HTML coverage report:

```sh
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out
```

Tests include:

- HTTP API generation functions (mocked servers for PNG & SVG endpoints)
- Image helpers (`scaleToSquare`, `compositeBackground`, PNG/ICO/ICNS writers)
- Utility functions and CLI validation/error paths

Exit handling is testable via an injected `osExit` variable so `fail()` can be verified without terminating the process.

## License

This project is licensed under the MIT License. See [LICENSE](LICENSE) for details.
