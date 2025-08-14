package mcp

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestNewServer(t *testing.T) {
	s := NewServer()
	if s == nil {
		t.Fatal("NewServer returned nil")
	}
	if s.mcpServer == nil {
		t.Fatal("MCP server not initialized")
	}
}

func TestMCPServerBasicFunctionality(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Create an in-process client to test the server
	s := NewServer()
	mcpClient, err := client.NewInProcessClient(s.mcpServer)
	if err != nil {
		t.Fatalf("Failed to create in-process client: %v", err)
	}
	defer mcpClient.Close()

	// Initialize the client
	initRequest := mcp.InitializeRequest{}
	initRequest.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initRequest.Params.ClientInfo = mcp.Implementation{
		Name:    "test-client",
		Version: "1.0.0",
	}
	initRequest.Params.Capabilities = mcp.ClientCapabilities{}

	_, err = mcpClient.Initialize(ctx, initRequest)
	if err != nil {
		t.Fatalf("Failed to initialize client: %v", err)
	}

	t.Run("ListTools", func(t *testing.T) {
		toolsResult, err := mcpClient.ListTools(ctx, mcp.ListToolsRequest{})
		if err != nil {
			t.Fatalf("Failed to list tools: %v", err)
		}

		expectedTools := []string{"generate_icons", "generate_master_png", "generate_svg", "list_supported_formats"}
		if len(toolsResult.Tools) < len(expectedTools) {
			t.Errorf("Expected at least %d tools, got %d", len(expectedTools), len(toolsResult.Tools))
		}

		toolNames := make(map[string]bool)
		for _, tool := range toolsResult.Tools {
			toolNames[tool.Name] = true
		}

		for _, expectedTool := range expectedTools {
			if !toolNames[expectedTool] {
				t.Errorf("Expected tool %s not found", expectedTool)
			}
		}
	})

	t.Run("ListSupportedFormats", func(t *testing.T) {
		result, err := mcpClient.CallTool(ctx, mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name:      "list_supported_formats",
				Arguments: map[string]interface{}{},
			},
		})
		if err != nil {
			t.Fatalf("Failed to call list_supported_formats tool: %v", err)
		}

		if len(result.Content) == 0 {
			t.Fatal("No content returned from list_supported_formats")
		}

		textContent, ok := mcp.AsTextContent(result.Content[0])
		if !ok {
			t.Fatal("Expected text content from list_supported_formats")
		}

		var formats map[string]interface{}
		if err := json.Unmarshal([]byte(textContent.Text), &formats); err != nil {
			t.Fatalf("Failed to parse formats JSON: %v", err)
		}

		supportedFormats, ok := formats["supported_formats"].(map[string]interface{})
		if !ok {
			t.Fatal("Expected supported_formats object")
		}

		expectedFormats := []string{"icns", "ico", "png_linux", "png_mac", "png_web", "svg", "appstore"}
		for _, expectedFormat := range expectedFormats {
			if _, exists := supportedFormats[expectedFormat]; !exists {
				t.Errorf("Expected format %s not found", expectedFormat)
			}
		}
	})

	t.Run("GenerateIconsNoAPIKey", func(t *testing.T) {
		// Temporarily remove API key
		originalAPIKey := os.Getenv("OPENAI_API_KEY")
		os.Unsetenv("OPENAI_API_KEY")
		defer func() {
			if originalAPIKey != "" {
				os.Setenv("OPENAI_API_KEY", originalAPIKey)
			}
		}()

		result, err := mcpClient.CallTool(ctx, mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "generate_icons",
				Arguments: map[string]interface{}{
					"prompt":     "A test icon",
					"output_dir": t.TempDir(),
				},
			},
		})
		if err != nil {
			t.Fatalf("Tool call failed with error: %v", err)
		}

		if len(result.Content) == 0 {
			t.Fatal("No content returned")
		}

		textContent, ok := mcp.AsTextContent(result.Content[0])
		if !ok {
			t.Fatal("Expected text content")
		}

		if !contains(textContent.Text, "OPENAI_API_KEY") {
			t.Error("Expected API key error message")
		}
	})

	t.Run("GenerateIconsEmptyPrompt", func(t *testing.T) {
		result, err := mcpClient.CallTool(ctx, mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "generate_icons",
				Arguments: map[string]interface{}{
					"prompt":     "",
					"output_dir": t.TempDir(),
				},
			},
		})
		if err != nil {
			t.Fatalf("Tool call failed with error: %v", err)
		}

		if len(result.Content) == 0 {
			t.Fatal("No content returned")
		}

		textContent, ok := mcp.AsTextContent(result.Content[0])
		if !ok {
			t.Fatal("Expected text content")
		}

		if !contains(textContent.Text, "prompt is required") {
			t.Error("Expected prompt required error message")
		}
	})

	t.Run("GenerateMasterPNGEmptyPrompt", func(t *testing.T) {
		tempDir := t.TempDir()

		result, err := mcpClient.CallTool(ctx, mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "generate_master_png",
				Arguments: map[string]interface{}{
					"prompt":      "",
					"output_path": tempDir + "/test.png",
				},
			},
		})
		if err != nil {
			t.Fatalf("Tool call failed with error: %v", err)
		}

		if len(result.Content) == 0 {
			t.Fatal("No content returned")
		}

		textContent, ok := mcp.AsTextContent(result.Content[0])
		if !ok {
			t.Fatal("Expected text content")
		}

		if !contains(textContent.Text, "prompt is required") {
			t.Error("Expected prompt required error message")
		}
	})

	t.Run("GenerateSVGEmptyPrompt", func(t *testing.T) {
		tempDir := t.TempDir()

		result, err := mcpClient.CallTool(ctx, mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "generate_svg",
				Arguments: map[string]interface{}{
					"prompt":      "",
					"output_path": tempDir + "/test.svg",
				},
			},
		})
		if err != nil {
			t.Fatalf("Tool call failed with error: %v", err)
		}

		if len(result.Content) == 0 {
			t.Fatal("No content returned")
		}

		textContent, ok := mcp.AsTextContent(result.Content[0])
		if !ok {
			t.Fatal("Expected text content")
		}

		if !contains(textContent.Text, "prompt is required") {
			t.Error("Expected prompt required error message")
		}
	})
}

func TestMCPServerResources(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	s := NewServer()
	mcpClient, err := client.NewInProcessClient(s.mcpServer)
	if err != nil {
		t.Fatalf("Failed to create in-process client: %v", err)
	}
	defer mcpClient.Close()

	// Initialize the client
	initRequest := mcp.InitializeRequest{}
	initRequest.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initRequest.Params.ClientInfo = mcp.Implementation{
		Name:    "test-client",
		Version: "1.0.0",
	}
	initRequest.Params.Capabilities = mcp.ClientCapabilities{}

	_, err = mcpClient.Initialize(ctx, initRequest)
	if err != nil {
		t.Fatalf("Failed to initialize client: %v", err)
	}

	t.Run("ListResources", func(t *testing.T) {
		resourcesResult, err := mcpClient.ListResources(ctx, mcp.ListResourcesRequest{})
		if err != nil {
			t.Fatalf("Failed to list resources: %v", err)
		}

		if len(resourcesResult.Resources) == 0 {
			t.Fatal("Expected at least one resource")
		}

		found := false
		for _, resource := range resourcesResult.Resources {
			if contains(resource.URI, "icons://output/") {
				found = true
				break
			}
		}
		if !found {
			t.Error("Expected icons resource not found")
		}
	})

	t.Run("ReadResourceNotFound", func(t *testing.T) {
		_, err := mcpClient.ReadResource(ctx, mcp.ReadResourceRequest{
			Params: mcp.ReadResourceParams{
				URI: "icons://output/nonexistent.png",
			},
		})
		if err == nil {
			t.Error("Expected error for nonexistent resource")
		}
	})

	t.Run("ReadResourcePathTraversal", func(t *testing.T) {
		_, err := mcpClient.ReadResource(ctx, mcp.ReadResourceRequest{
			Params: mcp.ReadResourceParams{
				URI: "icons://output/../../../etc/passwd",
			},
		})
		if err == nil {
			t.Error("Expected error for path traversal attempt")
		}
	})
}

func TestMCPServerIntegration(t *testing.T) {
	// Test that the server can be created without errors
	s := NewServer()
	if s == nil {
		t.Fatal("Failed to create server")
	}

	// Test server info
	if s.mcpServer == nil {
		t.Fatal("MCP server not initialized")
	}
}

// Helper function
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 || 
		(len(s) > len(substr) && s[:len(substr)] == substr) ||
		(len(s) > len(substr) && s[len(s)-len(substr):] == substr) ||
		indexOf(s, substr) >= 0)
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}