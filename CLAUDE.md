# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

### Build & Development

```sh
# Build the binary
go build -o goiconforge ./cmd/goiconforge
# OR use Makefile
make build

# Run during development
go run ./cmd/goiconforge --prompt "your icon description"

# Clean build artifacts
make clean
```

### Testing

```sh
# Run all tests
go test ./...

# Run with coverage
go test ./... -cover

# Generate HTML coverage report
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out
```

## Architecture

**Entry Point**: `cmd/goiconforge/main.go` - thin wrapper that calls `generator.Run(os.Args[1:])`

**Core Logic**: `internal/generator/generator.go` - contains the complete CLI implementation with this pipeline:

1. Flag validation (requires `--prompt` and `OPENAI_API_KEY`)
2. OpenAI client instantiation (supports `--openai-base` for testing)
3. Master PNG generation via image model (default `gpt-image-1`)
4. Image normalization to square format via `scaleToSquare`
5. Multi-format asset generation: ICNS, ICO, PNG sets for mac/linux/web, App Store variant
6. Optional SVG generation via chat model (default `gpt-4o-mini`)

## Key Implementation Details

### Error Handling

- Use `fail()` function for termination - prints "❌" + message to stderr then calls `osExit(1)`
- Tests override `osExit` variable to capture exit behavior without terminating process
- Never inline `os.Exit` calls elsewhere

### Helper Functions

Reusable utilities in `generator.go`:

- `scaleToSquare` - normalizes images to square aspect ratio
- `compositeBackground` - adds background for formats requiring opacity
- `savePNG(Set)`, `saveICO`, `saveICNS` - format-specific writers
- `parseHexColor`, `oneOf`, `optSeed`, `tern`, `rename` - general utilities

### OpenAI Integration

- Custom fields not in SDK use `SetExtraFields` map approach
- SVG prompt construction via `buildSVGPrompt(userPrompt, paletteHint)`
- SVG output must be raw `<svg>` content (no code fences)

### Testing Patterns

- API mocking via `mockAPIServer` for `/v1/images/generations` and `/v1/chat/completions`
- Tests use `option.WithBaseURL(server.URL + "/v1")` for mock endpoints
- Exit path tests wrap `Run` and replace `osExit` with panic sentinel

## Size Constants

```go
macPNGSizes   = []int{16, 32, 128, 256, 512, 1024}
winICOSizes   = []int{16, 24, 32, 48, 64, 128, 256}  
linuxPNGSizes = []int{16, 24, 32, 48, 64, 128, 256, 512, 1024}
webPNGSizes   = []int{16, 32, 180, 192, 512} // favicon + PWA + apple-touch
```

## Dependencies

- `github.com/openai/openai-go` - API client
- `github.com/disintegration/imaging` - image processing
- `github.com/jackmordaunt/icns` - ICNS format encoder  
- `github.com/sergeymakinen/go-ico` - ICO format encoder

## Environment

Requires `OPENAI_API_KEY` environment variable for operation.
