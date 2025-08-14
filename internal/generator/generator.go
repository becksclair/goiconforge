package generator

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/disintegration/imaging"
	"github.com/jackmordaunt/icns"
	ico "github.com/sergeymakinen/go-ico"
)

const (
	defaultImageModel = "gpt-image-1"
	defaultSVGModel   = "gpt-4o-mini"
)

var (
	macPNGSizes   = []int{16, 32, 128, 256, 512, 1024}
	winICOSizes   = []int{16, 24, 32, 48, 64, 128, 256}
	linuxPNGSizes = []int{16, 24, 32, 48, 64, 128, 256, 512, 1024}
	webPNGSizes   = []int{16, 32, 180, 192, 512} // favicon + PWA + apple-touch
)

// Run is the CLI entrypoint; it accepts os.Args[1:]
func Run(argv []string) {
	// replicate flag.FlagSet to avoid interfering with global flags
	fs := flag.NewFlagSet("goiconforge", flag.ExitOnError)
	var (
		prompt      = fs.String("prompt", "", "Text prompt describing the icon to generate (required).")
		outDir      = fs.String("out", "dist_icons", "Output directory.")
		imageModel  = fs.String("image-model", defaultImageModel, "OpenAI model for PNG generation.")
		svgModel    = fs.String("svg-model", defaultSVGModel, "OpenAI model for SVG synthesis.")
		seed        = fs.Int("seed", -1, "Optional seed for reproducibility (>=0).")
		masterSize  = fs.Int("master-size", 2048, "Master size: 1024, 1536, 2048.")
		noSVG       = fs.Bool("no-svg", false, "Skip SVG generation.")
		appStoreBG  = fs.String("appstore-bg", "#ffffff", "Hex background for App Store tile (no alpha).")
		paletteHint = fs.String("palette-hint", "", "Optional palette hint for the SVG prompt.")
		apiBase     = fs.String("openai-base", "https://api.openai.com", "OpenAI API base URL.")
	)
	fs.Parse(argv)

	if strings.TrimSpace(*prompt) == "" {
		fail("missing --prompt")
	}
	if !oneOf(*masterSize, []int{1024, 1536, 2048}) {
		fail("--master-size must be 1024, 1536, or 2048")
	}
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		fail("OPENAI_API_KEY is not set")
	}

	ctx := context.Background()
	must(os.MkdirAll(*outDir, 0o755))

	// ---- 1) Generate master transparent PNG via OpenAI ----
	fmt.Println("→ Generating master transparent PNG...")
	masterRGBA, err := generateMasterPNG(ctx, *apiBase, apiKey, *imageModel, *prompt, *masterSize, true, "high", optSeed(*seed))
	must(err)

	masterPath := filepath.Join(*outDir, "master.png")
	must(savePNG(masterRGBA, masterPath))
	fmt.Println("   saved:", masterPath)

	// Normalize to 1024 square for container formats
	fmt.Println("→ Preparing container source image...")
	src1024 := scaleToSquare(masterRGBA, 1024)

	// ---- 2) ICNS (macOS) ----
	fmt.Println("→ Building macOS .icns")
	icnsPath := filepath.Join(*outDir, "App.icns")
	must(saveICNS(src1024, icnsPath))

	// ---- 3) ICO (Windows) ----
	fmt.Println("→ Building Windows .ico")
	icoPath := filepath.Join(*outDir, "App.ico")
	must(saveICO(masterRGBA, icoPath, winICOSizes))

	// ---- 4) Desktop PNG packs (Linux/mac convenience) ----
	fmt.Println("→ Exporting desktop PNG sets")
	must(savePNGSet(masterRGBA, filepath.Join(*outDir, "png", "linux"), linuxPNGSizes))
	must(savePNGSet(masterRGBA, filepath.Join(*outDir, "png", "mac"), macPNGSizes))

	// ---- 5) Web favicons / PWA ----
	fmt.Println("→ Exporting web favicons")
	webDir := filepath.Join(*outDir, "png", "web")
	must(savePNGSet(masterRGBA, webDir, webPNGSizes))
	// Rename to common names
	must(rename(filepath.Join(webDir, "16.png"), filepath.Join(webDir, "favicon-16.png")))
	must(rename(filepath.Join(webDir, "32.png"), filepath.Join(webDir, "favicon-32.png")))
	must(rename(filepath.Join(webDir, "180.png"), filepath.Join(webDir, "apple-touch-icon-180.png")))
	must(rename(filepath.Join(webDir, "192.png"), filepath.Join(webDir, "pwa-192.png")))
	must(rename(filepath.Join(webDir, "512.png"), filepath.Join(webDir, "pwa-512.png")))

	// ---- 6) Mac App Store flat 1024 (no alpha) ----
	fmt.Println("→ Creating App Store 1024 tile (flatten alpha)")
	storeDir := filepath.Join(*outDir, "appstore")
	must(os.MkdirAll(storeDir, 0o755))
	appBG, err := parseHexColor(*appStoreBG)
	must(err)
	storeTile := compositeBackground(scaleToSquare(masterRGBA, 1024), appBG)
	must(savePNG(storeTile, filepath.Join(storeDir, "macos_1024_no_transparency.png")))

	// ---- 7) SVG variant via Chat ----
	if !*noSVG {
		fmt.Println("→ Generating SVG variant via text model")
		svg, err := generateSVG(ctx, *apiBase, apiKey, *svgModel, buildSVGPrompt(*prompt, *paletteHint))
		must(err)
		must(os.WriteFile(filepath.Join(*outDir, "App.svg"), []byte(svg), 0o644))
	}

	fmt.Println("✅ Done. Check:", *outDir)
}

// ---------- OpenAI calls (REST) ----------

type imagesReq struct {
	Model      string `json:"model"`
	Prompt     string `json:"prompt"`
	Size       string `json:"size,omitempty"`
	Background string `json:"background,omitempty"` // "transparent" for alpha
	Quality    string `json:"quality,omitempty"`    // "high"
	N          int    `json:"n,omitempty"`
	Seed       *int   `json:"seed,omitempty"`
}

type imagesResp struct {
	Data []struct {
		B64 string `json:"b64_json"`
	} `json:"data"`
}

func generateMasterPNG(ctx context.Context, baseURL, apiKey, model, prompt string, side int, transparent bool, quality string, seed *int) (image.Image, error) {
	body := imagesReq{
		Model:      model,
		Prompt:     prompt,
		Size:       fmt.Sprintf("%dx%d", side, side),
		Background: tern(transparent, "transparent", "white"),
		Quality:    quality,
		N:          1,
		Seed:       seed,
	}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/v1/images/generations", &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	res, err := httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		b, _ := io.ReadAll(res.Body)
		return nil, fmt.Errorf("images API %d: %s", res.StatusCode, string(b))
	}
	var out imagesResp
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Data) == 0 || out.Data[0].B64 == "" {
		return nil, errors.New("no image returned")
	}
	raw, err := base64.StdEncoding.DecodeString(out.Data[0].B64)
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return img, nil
}

func buildSVGPrompt(userPrompt, paletteHint string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Design a single, clean SVG app icon based on this prompt:\n---\n%s\n---\n", userPrompt)
	b.WriteString("Constraints:\n- Output ONLY raw SVG markup, no code fences, no commentary.\n")
	b.WriteString("- viewBox=\"0 0 1024 1024\", width=\"1024\", height=\"1024\".\n")
	b.WriteString("- Minimal paths (<2000 chars total), no raster images.\n- Up to 3 subtle gradients max. No text.\n")
	b.WriteString("- Transparent background; shapes define silhouette; legible at 16px.\n")
	if strings.TrimSpace(paletteHint) != "" {
		fmt.Fprintf(&b, "- Palette hint: %s\n", paletteHint)
	}
	return b.String()
}

type chatReq struct {
	Model       string    `json:"model"`
	Temperature float32   `json:"temperature,omitempty"`
	Messages    []chatMsg `json:"messages"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
}

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResp struct {
	Choices []struct {
		Message chatMsg `json:"message"`
	} `json:"choices"`
}

func generateSVG(ctx context.Context, baseURL, apiKey, model, prompt string) (string, error) {
	reqBody := chatReq{
		Model:       model,
		Temperature: 0.2,
		MaxTokens:   2000,
		Messages: []chatMsg{
			{Role: "system", Content: "You are an SVG icon designer. Output ONLY raw SVG markup."},
			{Role: "user", Content: prompt},
		},
	}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(reqBody); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/v1/chat/completions", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	res, err := httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		b, _ := io.ReadAll(res.Body)
		return "", fmt.Errorf("chat API %d: %s", res.StatusCode, string(b))
	}
	var out chatResp
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", errors.New("no SVG returned")
	}
	svg := strings.TrimSpace(out.Choices[0].Message.Content)
	if !strings.Contains(strings.ToLower(svg), "<svg") {
		return "", errors.New("SVG generation failed (no <svg> tag)")
	}
	return svg, nil
}

// ---------- Image helpers ----------

func scaleToSquare(img image.Image, side int) *image.NRGBA {
	// Fit longest side, preserve aspect, then center on transparent square
	resized := imaging.Fit(img, side, side, imaging.Lanczos)
	canvas := imaging.New(side, side, color.NRGBA{0, 0, 0, 0})
	return imaging.PasteCenter(canvas, resized)
}

func compositeBackground(img image.Image, bg color.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(img.Bounds())
	// fill bg
	for y := 0; y < dst.Bounds().Dy(); y++ {
		for x := 0; x < dst.Bounds().Dx(); x++ {
			dst.SetNRGBA(x, y, bg)
		}
	}
	draw.Draw(dst, dst.Bounds(), img, image.Point{}, draw.Over)
	return dst
}

func savePNG(img image.Image, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func savePNGSet(master image.Image, dir string, sizes []int) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, s := range sizes {
		im := scaleToSquare(master, s)
		if err := savePNG(im, filepath.Join(dir, fmt.Sprintf("%d.png", s))); err != nil {
			return err
		}
	}
	return nil
}

func saveICO(master image.Image, path string, sizes []int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var variants []image.Image
	for _, s := range sizes {
		variants = append(variants, scaleToSquare(master, s))
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return ico.EncodeAll(f, variants)
}

func saveICNS(src1024 image.Image, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	// Library resizes to all required ICNS slots internally.
	return icns.Encode(f, src1024)
}

// ---------- misc utils ----------

func parseHexColor(s string) (c color.NRGBA, err error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(s) {
	case 6:
		_, err = fmt.Sscanf(s, "%02x%02x%02x", &c.R, &c.G, &c.B)
		c.A = 255
	case 8:
		_, err = fmt.Sscanf(s, "%02x%02x%02x%02x", &c.R, &c.G, &c.B, &c.A)
	default:
		err = fmt.Errorf("invalid hex color: %q", s)
	}
	return
}

func rename(src, dst string) error {
	if _, err := os.Stat(src); err == nil {
		return os.Rename(src, dst)
	}
	return nil
}

func tern[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}

func oneOf(v int, set []int) bool {
	for _, x := range set {
		if v == x {
			return true
		}
	}
	return false
}

func optSeed(s int) *int {
	if s >= 0 {
		return &s
	}
	return nil
}

func httpClient() *http.Client {
	return &http.Client{Timeout: 60 * time.Second}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "❌", msg)
	osExit(1)
}

func must(err error) {
	if err != nil {
		fail(err.Error())
	}
}

// osExit is a variable to allow tests to stub process exit behavior.
var osExit = os.Exit
