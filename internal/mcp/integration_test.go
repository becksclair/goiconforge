//go:build integration

package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
)

const (
	apiKeySkipMessage           = "OPENAI_API_KEY not set, skipping integration test"
	mcpClientCreateErrorMsg     = "Failed to create MCP client: %v"
	mcpClientInitErrorMsg       = "Failed to initialize MCP client: %v"
	parseResultJSONErrorMsg     = "Failed to parse result JSON: %v"
	expectedSuccessStatusMsg    = "Expected success status, got: %v"
)

// Integration tests that use the MCP server to make real OpenAI API calls.
// This tests the complete end-to-end flow through the MCP interface.
// Requires OPENAI_API_KEY environment variable to be set.
// Use build tag: go test -tags=integration ./...

func TestMCPIntegrationFullPipeline(t *testing.T) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		t.Skip(apiKeySkipMessage)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// Create MCP server and client
	s := NewServer()
	mcpClient, err := client.NewInProcessClient(s.mcpServer)
	if err != nil {
		t.Fatalf(mcpClientCreateErrorMsg, err)
	}
	defer mcpClient.Close()

	// Initialize client
	if err := initializeMCPClient(ctx, mcpClient); err != nil {
		t.Fatalf(mcpClientInitErrorMsg, err)
	}

	dir := t.TempDir()

	// Test full icon generation pipeline
	result, err := mcpClient.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "generate_icons",
			Arguments: map[string]interface{}{
				"prompt":      "a simple blue circle icon",
				"output_dir":  dir,
				"master_size": 1024,
				"image_model": "gpt-image-1",
				"svg_model":   "gpt-4o-mini",
			},
		},
	})
	if err != nil {
		t.Fatalf("MCP generate_icons tool failed: %v", err)
	}

	// Verify result
	if len(result.Content) == 0 {
		t.Fatal("No content returned from generate_icons")
	}

	textContent, ok := mcp.AsTextContent(result.Content[0])
	if !ok {
		t.Fatal("Expected text content from generate_icons")
	}

	t.Logf("Generation result: %s", textContent.Text)

	var resultData map[string]interface{}
	if err := json.Unmarshal([]byte(textContent.Text), &resultData); err != nil {
		t.Fatalf(parseResultJSONErrorMsg, err)
	}

	// Check status
	if status, ok := resultData["status"].(string); !ok || status != "success" {
		t.Fatalf(expectedSuccessStatusMsg, resultData["status"])
	}

	// Verify all expected files are generated
	expectedFiles := []string{
		"master.png",
		"App.icns",
		"App.ico",
		filepath.Join("png", "linux", "16.png"),
		filepath.Join("png", "mac", "32.png"),
		filepath.Join("png", "web", "favicon-16.png"),
		filepath.Join("png", "web", "favicon-32.png"),
		filepath.Join("png", "web", "apple-touch-icon-180.png"),
		filepath.Join("png", "web", "pwa-192.png"),
		filepath.Join("png", "web", "pwa-512.png"),
		filepath.Join("appstore", "macos_1024_no_transparency.png"),
		"App.svg",
	}

	for _, expectedFile := range expectedFiles {
		fullPath := filepath.Join(dir, expectedFile)
		if _, err := os.Stat(fullPath); err != nil {
			t.Errorf("Expected file missing: %s", expectedFile)
		}
	}

	t.Logf("Successfully generated all files via MCP server")
}

func TestMCPIntegrationMasterPNGOnly(t *testing.T) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		t.Skip(apiKeySkipMessage)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	// Create MCP server and client
	s := NewServer()
	mcpClient, err := client.NewInProcessClient(s.mcpServer)
	if err != nil {
		t.Fatalf(mcpClientCreateErrorMsg, err)
	}
	defer mcpClient.Close()

	// Initialize client
	if err := initializeMCPClient(ctx, mcpClient); err != nil {
		t.Fatalf(mcpClientInitErrorMsg, err)
	}

	dir := t.TempDir()
	outputPath := filepath.Join(dir, "test_master.png")

	// Test master PNG generation only
	result, err := mcpClient.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "generate_master_png",
			Arguments: map[string]interface{}{
				"prompt":      "a red square icon",
				"output_path": outputPath,
				"size":        1024,
				"image_model": "gpt-image-1",
			},
		},
	})
	if err != nil {
		t.Fatalf("MCP generate_master_png tool failed: %v", err)
	}

	// Verify result
	if len(result.Content) == 0 {
		t.Fatal("No content returned from generate_master_png")
	}

	textContent, ok := mcp.AsTextContent(result.Content[0])
	if !ok {
		t.Fatal("Expected text content from generate_master_png")
	}

	var resultData map[string]interface{}
	if err := json.Unmarshal([]byte(textContent.Text), &resultData); err != nil {
		t.Fatalf(parseResultJSONErrorMsg, err)
	}

	// Check status and output path
	if status := resultData["status"]; status != "success" {
		t.Fatalf(expectedSuccessStatusMsg, status)
	}

	if returnedPath := resultData["output_path"]; returnedPath != outputPath {
		t.Fatalf("Expected output_path %s, got: %v", outputPath, returnedPath)
	}

	// Verify file exists and has reasonable size
	fileInfo, err := os.Stat(outputPath)
	if err != nil {
		t.Fatalf("Generated PNG file not found: %v", err)
	}

	if fileInfo.Size() < 1000 {
		t.Fatalf("Generated PNG file seems too small: %d bytes", fileInfo.Size())
	}

	t.Logf("Successfully generated master PNG via MCP server: %d bytes", fileInfo.Size())
}

func TestMCPIntegrationSVGOnly(t *testing.T) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		t.Skip(apiKeySkipMessage)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Create MCP server and client
	s := NewServer()
	mcpClient, err := client.NewInProcessClient(s.mcpServer)
	if err != nil {
		t.Fatalf(mcpClientCreateErrorMsg, err)
	}
	defer mcpClient.Close()

	// Initialize client
	if err := initializeMCPClient(ctx, mcpClient); err != nil {
		t.Fatalf(mcpClientInitErrorMsg, err)
	}

	dir := t.TempDir()
	outputPath := filepath.Join(dir, "test_icon.svg")

	// Test SVG generation only
	result, err := mcpClient.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "generate_svg",
			Arguments: map[string]interface{}{
				"prompt":       "a green triangle icon",
				"output_path":  outputPath,
				"svg_model":    "gpt-4o-mini",
				"palette_hint": "#00ff00",
			},
		},
	})
	if err != nil {
		t.Fatalf("MCP generate_svg tool failed: %v", err)
	}

	// Verify result
	if len(result.Content) == 0 {
		t.Fatal("No content returned from generate_svg")
	}

	textContent, ok := mcp.AsTextContent(result.Content[0])
	if !ok {
		t.Fatal("Expected text content from generate_svg")
	}

	var resultData map[string]interface{}
	if err := json.Unmarshal([]byte(textContent.Text), &resultData); err != nil {
		t.Fatalf(parseResultJSONErrorMsg, err)
	}

	// Check status
	if status := resultData["status"]; status != "success" {
		t.Fatalf(expectedSuccessStatusMsg, status)
	}

	// Verify file exists and contains SVG content
	svgContent, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("Generated SVG file not found: %v", err)
	}

	svgStr := string(svgContent)
	if !strings.Contains(svgStr, "<svg") || !strings.Contains(svgStr, "</svg>") {
		t.Fatalf("Generated file doesn't look like valid SVG: %s", svgStr)
	}

	t.Logf("Successfully generated SVG via MCP server: %d characters", len(svgStr))
}

func TestMCPIntegrationNoSVG(t *testing.T) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		t.Skip(apiKeySkipMessage)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// Create MCP server and client
	s := NewServer()
	mcpClient, err := client.NewInProcessClient(s.mcpServer)
	if err != nil {
		t.Fatalf(mcpClientCreateErrorMsg, err)
	}
	defer mcpClient.Close()

	// Initialize client
	if err := initializeMCPClient(ctx, mcpClient); err != nil {
		t.Fatalf(mcpClientInitErrorMsg, err)
	}

	dir := t.TempDir()

	// Test generation with no_svg flag
	result, err := mcpClient.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "generate_icons",
			Arguments: map[string]interface{}{
				"prompt":      "a yellow star icon",
				"output_dir":  dir,
				"master_size": 1024,
				"no_svg":      true,
			},
		},
	})
	if err != nil {
		t.Fatalf("MCP generate_icons tool failed: %v", err)
	}

	// Verify result
	if len(result.Content) == 0 {
		t.Fatal("No content returned from generate_icons")
	}

	// SVG file should not exist
	svgPath := filepath.Join(dir, "App.svg")
	if _, err := os.Stat(svgPath); err == nil {
		t.Fatalf("App.svg should not exist when no_svg is true")
	}

	// But master PNG should exist
	masterPath := filepath.Join(dir, "master.png")
	if _, err := os.Stat(masterPath); err != nil {
		t.Fatalf("master.png should exist: %v", err)
	}

	t.Logf("Successfully verified no_svg flag works via MCP server")
}

// Helper function to initialize MCP client
func initializeMCPClient(ctx context.Context, mcpClient *client.Client) error {
	initRequest := mcp.InitializeRequest{}
	initRequest.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initRequest.Params.ClientInfo = mcp.Implementation{
		Name:    "test-client",
		Version: "1.0.0",
	}
	initRequest.Params.Capabilities = mcp.ClientCapabilities{}

	_, err := mcpClient.Initialize(ctx, initRequest)
	return err
}