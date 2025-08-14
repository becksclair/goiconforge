# Copilot Instructions for goiconforge

## Project Overview
A Go CLI tool that generates multi-format app icons from OpenAI image/chat endpoints. Single-purpose: text prompt → complete icon package (PNG, SVG, ICNS, ICO, favicons).

## Architecture
- **Entry point**: `cmd/goiconforge/main.go` - thin wrapper calling `generator.Run()`
- **Core logic**: `internal/generator/generator.go` - self-contained CLI with OpenAI integration
- **Output**: `dist_icons/` - structured multi-platform icon sets

## Key Patterns

### CLI Design
- Uses `flag.NewFlagSet()` to avoid global flag pollution
- Single `Run(argv []string)` entry point for testability
- Fail-fast validation with `fail()` helper
- Required env var: `OPENAI_API_KEY`

### Image Processing Pipeline
1. Generate master PNG (1024/1536/2048px) via OpenAI Images API
2. Scale master to platform-specific formats using `scaleToSquare()`
3. Export structured directory tree:
   ```
   dist_icons/
   ├── App.{icns,ico,svg}
   ├── master.png
   ├── png/{linux,mac,web}/
   └── appstore/
   ```

### OpenAI Integration
- **Images API**: Generates PNG with `background: "transparent"`
- **Chat API**: Synthesizes SVG with structured prompts
- Custom request structs (`imagesReq`, `chatReq`) with optional seed support
- 60s timeout, proper error handling with API response codes

### Platform-Specific Exports
- **macOS**: ICNS via `github.com/jackmordaunt/icns` (auto-resizes internally)
- **Windows**: Multi-size ICO via `github.com/sergeymakinen/go-ico`
- **Web**: Named favicons (`favicon-16.png`, `pwa-192.png`, etc.)
- **App Store**: Flattened 1024px with configurable background color

## Development Workflow

### Build & Run
```bash
# Development
go run ./cmd/goiconforge --prompt "description"

# Production build
make build  # creates ./goiconforge binary

# Environment
export OPENAI_API_KEY="..."
```

### Key CLI Options
- `--prompt`: Core image description (required)
- `--master-size`: 1024/1536/2048 (affects quality/cost)
- `--palette-hint`: Guides SVG color scheme
- `--appstore-bg`: Hex color for App Store tile background
- `--no-svg`: Skip chat-based SVG generation

### Image Processing Libraries
- `github.com/disintegration/imaging`: Resize/fit with Lanczos
- Platform icon libraries handle format-specific encoding
- Transparent background preservation throughout pipeline

## Error Handling Conventions
- `must(err)` for fatal errors (prints + `os.Exit(1)`)
- `fail(msg)` for CLI validation errors
- API errors include HTTP status + response body

## Testing Approach
- Main logic in `internal/generator` for unit testing
- `Run()` function accepts args slice (no global state)
- Image processing functions are pure (deterministic given inputs)
