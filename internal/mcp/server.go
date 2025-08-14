package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
    "time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"

	"iconforge/internal/generator"
)

// Server wraps an MCP server for icon generation
type Server struct {
	mcpServer *server.MCPServer
}

// NewServer creates a new MCP server for icon generation
func NewServer() *Server {
	s := server.NewMCPServer(
		"GoIconForge",
		"1.0.0",
		server.WithToolCapabilities(true),
		server.WithResourceCapabilities(true, false),
	)

	srv := &Server{mcpServer: s}
	srv.registerTools()
	srv.registerResources()

	return srv
}

// ServeStdio starts the MCP server with stdio transport
func (s *Server) ServeStdio() error {
	return server.ServeStdio(s.mcpServer)
}

func (s *Server) registerTools() {
	// Full icon generation tool
	s.mcpServer.AddTool(
		mcp.NewTool("generate_icons",
			mcp.WithDescription("Generate a complete set of application icons from a text prompt (may take 60-90 seconds)"),
			mcp.WithString("prompt",
				mcp.Required(),
				mcp.Description("Text prompt describing the icon to generate"),
			),
			mcp.WithString("output_dir",
				mcp.DefaultString("dist_icons"),
				mcp.Description("Absolute or relative directory path where all icon files will be saved (e.g., '/tmp/icons' or 'dist_icons'). Directory will be created if it doesn't exist."),
			),
			mcp.WithString("image_model",
				mcp.DefaultString("gpt-image-1"),
				mcp.Description("OpenAI model for PNG generation (e.g., 'gpt-image-1' - the standard model for high-quality image generation)"),
			),
			mcp.WithString("quality",
				mcp.DefaultString("high"),
				mcp.Description("Image quality: low, medium, high, auto"),
			),
			mcp.WithString("background",
				mcp.DefaultString("transparent"),
				mcp.Description("Background type: transparent, opaque"),
			),
			mcp.WithString("svg_model",
				mcp.DefaultString("gpt-4o-mini"),
				mcp.Description("OpenAI model for SVG synthesis (e.g., 'gpt-4o-mini', 'gpt-4o' - chat models that generate SVG code)"),
			),
			mcp.WithNumber("master_size",
				mcp.DefaultNumber(1024),
				mcp.Description("Master image size: 1024 or 1536"),
			),
			mcp.WithBoolean("no_svg",
				mcp.DefaultBool(false),
				mcp.Description("Skip SVG generation"),
			),
			mcp.WithString("appstore_bg",
				mcp.DefaultString("#ffffff"),
				mcp.Description("Hex background color for App Store tile (e.g., '#ffffff', '#000000', '#ff5733' - must include # prefix)"),
			),
			mcp.WithString("palette_hint",
				mcp.DefaultString(""),
				mcp.Description("Optional color palette suggestion for SVG generation (e.g., 'blue and white', 'monochrome', 'corporate colors') to guide the color scheme"),
			),
			mcp.WithString("openai_base",
				mcp.DefaultString("https://api.openai.com"),
				mcp.Description("OpenAI API base URL (use default unless connecting to a different OpenAI-compatible service or proxy)"),
			),
		),
		s.handleGenerateIcons,
	)

	// Individual component generation tools
	s.mcpServer.AddTool(
		mcp.NewTool("generate_master_png",
			mcp.WithDescription("Generate only the master PNG image (may take 30-60 seconds)"),
			mcp.WithString("prompt",
				mcp.Required(),
				mcp.Description("Text prompt describing the icon to generate"),
			),
			mcp.WithString("output_path",
				mcp.Required(),
				mcp.Description("Absolute file path where the PNG will be saved (e.g., '/tmp/my_icon.png'). Parent directory will be created if it doesn't exist."),
			),
			mcp.WithString("image_model",
				mcp.DefaultString("gpt-image-1"),
				mcp.Description("OpenAI model for PNG generation"),
			),
			mcp.WithString("quality",
				mcp.DefaultString("high"),
				mcp.Description("Image quality: low, medium, high, auto"),
			),
			mcp.WithString("background",
				mcp.DefaultString("transparent"),
				mcp.Description("Background type: transparent, opaque"),
			),
			mcp.WithNumber("size",
				mcp.DefaultNumber(1024),
				mcp.Description("Image size: 1024 or 1536"),
			),
			mcp.WithString("openai_base",
				mcp.DefaultString("https://api.openai.com"),
				mcp.Description("OpenAI API base URL"),
			),
		),
		s.handleGenerateMasterPNG,
	)

	s.mcpServer.AddTool(
		mcp.NewTool("generate_svg",
			mcp.WithDescription("Generate only an SVG icon (may take 10-30 seconds)"),
			mcp.WithString("prompt",
				mcp.Required(),
				mcp.Description("Text prompt describing the icon to generate"),
			),
			mcp.WithString("output_path",
				mcp.Required(),
				mcp.Description("Absolute file path where the SVG will be saved (e.g., '/tmp/my_icon.svg'). Parent directory will be created if it doesn't exist."),
			),
			mcp.WithString("svg_model",
				mcp.DefaultString("gpt-4o-mini"),
				mcp.Description("OpenAI model for SVG synthesis"),
			),
			mcp.WithString("palette_hint",
				mcp.DefaultString(""),
				mcp.Description("Optional palette hint for SVG generation"),
			),
			mcp.WithString("openai_base",
				mcp.DefaultString("https://api.openai.com"),
				mcp.Description("OpenAI API base URL"),
			),
		),
		s.handleGenerateSVG,
	)

	// Utility tools
	s.mcpServer.AddTool(
		mcp.NewTool("list_supported_formats",
			mcp.WithDescription("List all supported icon formats and sizes"),
		),
		s.handleListFormats,
	)
}

// extendDeadlineBy returns a context whose deadline is extended by the given duration
// if the incoming context has a deadline. If no deadline exists, the original
// context is returned along with a no-op cancel function.
func extendDeadlineBy(ctx context.Context, extra time.Duration) (context.Context, context.CancelFunc) {
    if d, ok := ctx.Deadline(); ok {
        // Create a fresh context decoupled from the parent's deadline, extended by extra
        return context.WithDeadline(context.Background(), d.Add(extra))
    }
    return ctx, func() {}
}

func (s *Server) registerResources() {
	// Resource for accessing generated icons
	s.mcpServer.AddResource(
		mcp.NewResource(
			"icons://output/{path}",
			"Generated Icon Files",
			mcp.WithResourceDescription("Access generated icon files"),
			mcp.WithMIMEType("application/octet-stream"),
		),
		s.handleIconResource,
	)
}

func (s *Server) handleGenerateIcons(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	// Allow extra time for full icon generation pipeline which includes image generation
	// This can take 60-90s total, so extend deadline by +120s
	ctx, cancel := extendDeadlineBy(ctx, 120*time.Second)
	defer cancel()
	
	prompt := req.GetString("prompt", "")
	if strings.TrimSpace(prompt) == "" {
		return mcp.NewToolResultError("prompt is required"), nil
	}

	// Check for API key
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		return mcp.NewToolResultError("OPENAI_API_KEY environment variable is not set"), nil
	}

	// Build arguments for the generator
	args := []string{
		"--prompt", prompt,
		"--out", req.GetString("output_dir", "dist_icons"),
		"--image-model", req.GetString("image_model", "gpt-image-1"),
		"--svg-model", req.GetString("svg_model", "gpt-4o-mini"),
		"--quality", req.GetString("quality", "high"),
		"--background", req.GetString("background", "transparent"),
		"--master-size", fmt.Sprintf("%.0f", req.GetFloat("master_size", 1024)),
		"--appstore-bg", req.GetString("appstore_bg", "#ffffff"),
		"--openai-base", req.GetString("openai_base", "https://api.openai.com"),
	}

	if req.GetBool("no_svg", false) {
		args = append(args, "--no-svg")
	}

	paletteHint := req.GetString("palette_hint", "")
	if paletteHint != "" {
		args = append(args, "--palette-hint", paletteHint)
	}

	// Capture stdout/stderr for the result
	oldStdout := os.Stdout
	oldStderr := os.Stderr

	var output strings.Builder

	defer func() {
		os.Stdout = oldStdout
		os.Stderr = oldStderr
	}()

	// Call the generator function directly to avoid exit issues
	func() {
		defer func() {
			if r := recover(); r != nil {
				output.WriteString(fmt.Sprintf("Generation failed: %v\n", r))
			}
		}()

		generator.Run(args)
		output.WriteString("Icon generation completed successfully!\n")
	}()

	// Build response with generated files info
	outDir := req.GetString("output_dir", "dist_icons")
	files := s.listGeneratedFiles(outDir)

	result := map[string]interface{}{
		"status":           "success",
		"output_directory": outDir,
		"generated_files":  files,
		"generation_log":   output.String(),
	}

	resultJSON, _ := json.MarshalIndent(result, "", "  ")
	return mcp.NewToolResultText(string(resultJSON)), nil
}

func (s *Server) handleGenerateMasterPNG(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
    // Allow extra time for image generation when clients impose request timeouts
    // OpenAI image generation typically takes 30-60s, so extend deadline by +90s
    ctx, cancel := extendDeadlineBy(ctx, 90*time.Second)
    defer cancel()
	prompt := req.GetString("prompt", "")
	if strings.TrimSpace(prompt) == "" {
		return mcp.NewToolResultError("prompt is required"), nil
	}

	outputPath := req.GetString("output_path", "")
	if strings.TrimSpace(outputPath) == "" {
		return mcp.NewToolResultError("output_path is required"), nil
	}

	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		return mcp.NewToolResultError("OPENAI_API_KEY environment variable is not set"), nil
	}

	// Create OpenAI client
	imageModel := req.GetString("image_model", "gpt-image-1")
	quality := req.GetString("quality", "high")
	background := req.GetString("background", "transparent")
	size := int(req.GetFloat("size", 1024))
	apiBase := req.GetString("openai_base", "https://api.openai.com")

	var client openai.Client
	if apiBase != "" && apiBase != "https://api.openai.com" {
		client = openai.NewClient(option.WithBaseURL(strings.TrimRight(apiBase, "/")), option.WithAPIKey(apiKey))
	} else {
		client = openai.NewClient()
	}

	// Generate the master PNG  
	transparent := background == "transparent"
	masterRGBA, err := generator.GenerateMasterPNGWithQuality(ctx, client, imageModel, prompt, size, transparent, quality, nil)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to generate master PNG: %v", err)), nil
	}

	// Ensure output directory exists
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to create output directory: %v", err)), nil
	}

	// Save the PNG
	if err := generator.SavePNG(masterRGBA, outputPath); err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to save PNG: %v", err)), nil
	}

	result := map[string]interface{}{
		"status":      "success",
		"output_path": outputPath,
		"size":        fmt.Sprintf("%dx%d", size, size),
		"model":       imageModel,
	}

	resultJSON, _ := json.MarshalIndent(result, "", "  ")
	return mcp.NewToolResultText(string(resultJSON)), nil
}

func (s *Server) handleGenerateSVG(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	// Allow extra time for SVG generation via chat API
	// This typically takes 10-30s, so extend deadline by +60s
	ctx, cancel := extendDeadlineBy(ctx, 60*time.Second)
	defer cancel()
	
	prompt := req.GetString("prompt", "")
	if strings.TrimSpace(prompt) == "" {
		return mcp.NewToolResultError("prompt is required"), nil
	}

	outputPath := req.GetString("output_path", "")
	if strings.TrimSpace(outputPath) == "" {
		return mcp.NewToolResultError("output_path is required"), nil
	}

	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		return mcp.NewToolResultError("OPENAI_API_KEY environment variable is not set"), nil
	}

	svgModel := req.GetString("svg_model", "gpt-4o-mini")
	paletteHint := req.GetString("palette_hint", "")
	apiBase := req.GetString("openai_base", "https://api.openai.com")

	var client openai.Client
	if apiBase != "" && apiBase != "https://api.openai.com" {
		client = openai.NewClient(option.WithBaseURL(strings.TrimRight(apiBase, "/")), option.WithAPIKey(apiKey))
	} else {
		client = openai.NewClient()
	}

	// Generate SVG
	svg, err := generator.GenerateSVG(ctx, client, svgModel, generator.BuildSVGPrompt(prompt, paletteHint))
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to generate SVG: %v", err)), nil
	}

	// Ensure output directory exists
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to create output directory: %v", err)), nil
	}

	// Save the SVG
	if err := os.WriteFile(outputPath, []byte(svg), 0o644); err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to save SVG: %v", err)), nil
	}

	result := map[string]interface{}{
		"status":      "success",
		"output_path": outputPath,
		"model":       svgModel,
		"svg_length":  len(svg),
	}

	resultJSON, _ := json.MarshalIndent(result, "", "  ")
	return mcp.NewToolResultText(string(resultJSON)), nil
}

func (s *Server) handleListFormats(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	formats := map[string]interface{}{
		"supported_formats": map[string]interface{}{
			"icns": map[string]interface{}{
				"description": "macOS application icon format",
				"sizes":       []int{16, 32, 128, 256, 512, 1024},
				"output_file": "App.icns",
			},
			"ico": map[string]interface{}{
				"description": "Windows application icon format",
				"sizes":       []int{16, 24, 32, 48, 64, 128, 256},
				"output_file": "App.ico",
			},
			"png_linux": map[string]interface{}{
				"description": "Linux desktop PNG icons",
				"sizes":       []int{16, 24, 32, 48, 64, 128, 256, 512, 1024},
				"output_dir":  "png/linux/",
			},
			"png_mac": map[string]interface{}{
				"description": "macOS PNG icons",
				"sizes":       []int{16, 32, 128, 256, 512, 1024},
				"output_dir":  "png/mac/",
			},
			"png_web": map[string]interface{}{
				"description": "Web favicons and PWA icons",
				"sizes":       []int{16, 32, 180, 192, 512},
				"output_dir":  "png/web/",
				"special_names": map[string]string{
					"16":  "favicon-16.png",
					"32":  "favicon-32.png",
					"180": "apple-touch-icon-180.png",
					"192": "pwa-192.png",
					"512": "pwa-512.png",
				},
			},
			"svg": map[string]interface{}{
				"description": "Scalable Vector Graphics icon",
				"output_file": "App.svg",
			},
			"appstore": map[string]interface{}{
				"description": "Mac App Store 1024x1024 PNG (no transparency)",
				"size":        1024,
				"output_file": "appstore/macos_1024_no_transparency.png",
			},
		},
		"master_sizes": []int{1024, 1536},
		"default_models": map[string]string{
			"image_generation": "gpt-image-1",
			"svg_generation":   "gpt-4o-mini",
		},
		"supported_parameters": map[string]interface{}{
			"quality": map[string]interface{}{
				"description": "Image generation quality level",
				"options":     []string{"low", "medium", "high", "auto"},
				"default":     "high",
			},
			"background": map[string]interface{}{
				"description": "Background transparency",
				"options":     []string{"transparent", "opaque"},
				"default":     "transparent",
			},
		},
		"path_examples": map[string]interface{}{
			"output_path_examples": []string{
				"/tmp/my_icon.png",
				"/Users/username/Desktop/icon.svg", 
				"./icons/app_icon.png",
				"C:\\temp\\icon.png",
			},
			"output_dir_examples": []string{
				"/tmp/icons",
				"./dist_icons",
				"/Users/username/Desktop/MyAppIcons",
				"C:\\temp\\icons",
			},
			"notes": "Paths can be absolute or relative. Parent directories will be created automatically.",
		},
	}

	resultJSON, _ := json.MarshalIndent(formats, "", "  ")
	return mcp.NewToolResultText(string(resultJSON)), nil
}

func (s *Server) handleIconResource(ctx context.Context, req mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
	// Extract path from URI: icons://output/{path}
	uri := req.Params.URI
	if !strings.HasPrefix(uri, "icons://output/") {
		return nil, fmt.Errorf("invalid resource URI: %s", uri)
	}

	path := strings.TrimPrefix(uri, "icons://output/")
	if path == "" {
		return nil, fmt.Errorf("path is required")
	}

	// Security check: prevent path traversal
	cleanPath := filepath.Clean(path)
	if strings.Contains(cleanPath, "..") {
		return nil, fmt.Errorf("path traversal not allowed")
	}

	// Check if file exists
	if _, err := os.Stat(cleanPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("file not found: %s", cleanPath)
	}

	// Read file content
	content, err := os.ReadFile(cleanPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %v", err)
	}

	// Determine MIME type based on extension
	mimeType := "application/octet-stream"
	switch strings.ToLower(filepath.Ext(cleanPath)) {
	case ".png":
		mimeType = "image/png"
	case ".svg":
		mimeType = "image/svg+xml"
	case ".ico":
		mimeType = "image/x-icon"
	case ".icns":
		mimeType = "image/icns"
	}

	return []mcp.ResourceContents{
		mcp.BlobResourceContents{
			URI:      req.Params.URI,
			MIMEType: mimeType,
			Blob:     base64.StdEncoding.EncodeToString(content),
		},
	}, nil
}

func (s *Server) listGeneratedFiles(outDir string) []string {
	var files []string

	// Standard output files
	standardFiles := []string{
		"master.png",
		"App.icns",
		"App.ico",
		"App.svg",
		"appstore/macos_1024_no_transparency.png",
	}

	for _, file := range standardFiles {
		fullPath := filepath.Join(outDir, file)
		if _, err := os.Stat(fullPath); err == nil {
			files = append(files, file)
		}
	}

	// PNG directories
	pngDirs := []string{"png/linux", "png/mac", "png/web"}
	for _, dir := range pngDirs {
		fullDir := filepath.Join(outDir, dir)
		if entries, err := os.ReadDir(fullDir); err == nil {
			for _, entry := range entries {
				if !entry.IsDir() {
					files = append(files, filepath.Join(dir, entry.Name()))
				}
			}
		}
	}

	return files
}
