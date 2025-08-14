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

Run (example):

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

Or during development:

```sh
go run ./cmd/goiconforge --prompt "..."
```

Notes

- The original `main.go` was replaced with a small shim pointing to `cmd/goiconforge`.
- Module path is `iconforge` as before; no `go.mod` changes were required.
