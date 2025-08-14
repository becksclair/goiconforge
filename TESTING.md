# Testing Guide

## Test Types

This project has two types of tests:

### Unit Tests (default)
These tests use mocked OpenAI API responses and run quickly without requiring an API key:

```bash
# Run all unit tests
go test ./...

# Run with coverage
go test ./... -cover
```

### Integration Tests
These tests use the MCP (Model Context Protocol) server to make real OpenAI API calls, testing the complete end-to-end flow. They require a valid `OPENAI_API_KEY`:

```bash
# Set your OpenAI API key
export OPENAI_API_KEY=your_api_key_here

# Run integration tests
go test -tags=integration ./...

# Run specific integration test
go test -tags=integration ./internal/mcp -run TestMCPIntegrationFullPipeline
```

## Test Files

- `generator_test.go` - Core unit tests with mocks for utility functions
- `generator_unit_test.go` - Unit tests for the main Run() function with mocks
- `internal/mcp/integration_test.go` - Integration tests that use the MCP server with real OpenAI API calls
- `internal/mcp/server_test.go` - MCP server unit tests

## Integration Test Details

The integration tests will:
1. Check for `OPENAI_API_KEY` environment variable
2. Skip tests if not present (no failure)
3. Create an in-process MCP server and client
4. Make real API calls to OpenAI through the MCP server
5. Generate actual PNG and SVG files
6. Verify all expected output files are created
7. Test all MCP server endpoints end-to-end

### Available Integration Tests

- `TestMCPIntegrationFullPipeline` - Complete icon generation pipeline
- `TestMCPIntegrationMasterPNGOnly` - Test individual PNG generation
- `TestMCPIntegrationSVGOnly` - Test individual SVG generation  
- `TestMCPIntegrationNoSVG` - Test `no_svg` flag functionality

**Note**: Integration tests will consume OpenAI API credits and may take 1-2 minutes per test to run. They have appropriate timeouts to handle API response delays.

## MCP Server Timeout Handling

The MCP server automatically extends request timeouts for operations that interact with OpenAI APIs:

- `generate_master_png`: +90 seconds (image generation typically takes 30-60s)
- `generate_icons`: +120 seconds (full pipeline with image + SVG generation)  
- `generate_svg`: +60 seconds (SVG generation typically takes 10-30s)

When using tools like `@modelcontextprotocol/inspector`, these extended timeouts prevent premature timeout errors during API calls.