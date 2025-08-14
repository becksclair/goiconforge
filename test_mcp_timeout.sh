#!/bin/bash
set -e

echo "Testing MCP server timeout handling..."

# Build the MCP server
echo "Building MCP server..."
go build -o goiconforge ./cmd/goiconforge

# Check if OPENAI_API_KEY is set
if [ -z "$OPENAI_API_KEY" ]; then
    echo "❌ OPENAI_API_KEY environment variable is not set"
    echo "   Set it with: export OPENAI_API_KEY=your_api_key_here"
    exit 1
fi

echo "✅ OPENAI_API_KEY is set"

# Run the MCP server with a simple test
echo ""
echo "🚀 Starting MCP server in test mode..."
echo "   You can now test with the MCP inspector using:"
echo "   npx @modelcontextprotocol/inspector go run ./cmd/goiconforge"
echo ""
echo "   For timeout testing, try the generate_master_png tool with:"
echo "   - prompt: \"a simple test icon\""
echo "   - output_path: \"/tmp/test_icon.png\""
echo ""
echo "   This should complete within 90 seconds without timing out."
echo ""
echo "Press Ctrl+C to stop the server when done testing."

# Run the server (this will block until Ctrl+C)
go run ./cmd/goiconforge