# Simple Makefile for goiconforge

BINARY := goiconforge
CMD_DIR := ./cmd/goiconforge

.PHONY: all build clean run

all: build

build:
	@echo "Building $(BINARY) from $(CMD_DIR)..."
	go build -o $(BINARY) $(CMD_DIR)
	@echo "Built ./$(BINARY)"

run: build
	@echo "Run with OPENAI_API_KEY=... ./$(BINARY) --prompt '...'"

clean:
	@echo "Cleaning..."
	-rm -f $(BINARY)
	@echo "Cleaned"

test:
	go test ./...

test-integration:
	go test -tags=integration ./...

inspect: build
	bunx @modelcontextprotocol/inspector ./goiconforge mcp