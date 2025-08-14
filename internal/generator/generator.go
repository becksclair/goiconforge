package generator

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/disintegration/imaging"
	"github.com/jackmordaunt/icns"
	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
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
		quality     = fs.String("quality", "high", "Image quality: low, medium, high, auto.")
		background  = fs.String("background", "transparent", "Background type: transparent, opaque.")
		masterSize  = fs.Int("master-size", 1024, "Master size: 1024, 1536.")
		noSVG       = fs.Bool("no-svg", false, "Skip SVG generation.")
		appStoreBG  = fs.String("appstore-bg", "#ffffff", "Hex background for App Store tile (no alpha).")
		paletteHint = fs.String("palette-hint", "", "Optional palette hint for the SVG prompt.")
		apiBase     = fs.String("openai-base", "https://api.openai.com", "OpenAI API base URL.")
	)
	fs.Parse(argv)

	if strings.TrimSpace(*prompt) == "" {
		fail("missing --prompt")
	}
	if !oneOf(*masterSize, []int{1024, 1536}) {
		fail("--master-size must be 1024 or 1536")
	}
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		fail("OPENAI_API_KEY is not set")
	}

	ctx := context.Background()

	// Prepare OpenAI client (respects OPENAI_API_KEY env by default)
	var client openai.Client
	if *apiBase != "" && *apiBase != "https://api.openai.com" { // custom base for tests
		client = openai.NewClient(option.WithBaseURL(strings.TrimRight(*apiBase, "/")), option.WithAPIKey(apiKey))
	} else {
		client = openai.NewClient() // picks up env OPENAI_API_KEY
	}
	must(os.MkdirAll(*outDir, 0o755))

	// ---- 1) Generate master PNG via OpenAI ----
	transparent := *background == "transparent"
	fmt.Printf("→ Generating master %s PNG...\n", *background)
	masterRGBA, err := GenerateMasterPNGWithQuality(ctx, client, *imageModel, *prompt, *masterSize, transparent, *quality, nil)
	must(err)

	masterPath := filepath.Join(*outDir, "master.png")
	must(SavePNG(masterRGBA, masterPath))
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
	must(SavePNG(storeTile, filepath.Join(storeDir, "macos_1024_no_transparency.png")))

	// ---- 7) SVG variant via Chat ----
	if !*noSVG {
		fmt.Println("→ Generating SVG variant via text model")
		svg, err := GenerateSVG(ctx, client, *svgModel, BuildSVGPrompt(*prompt, *paletteHint))
		must(err)
		must(os.WriteFile(filepath.Join(*outDir, "App.svg"), []byte(svg), 0o644))
	}

	fmt.Println("✅ Done. Check:", *outDir)
}

// ---------- OpenAI calls (SDK) ----------

func GenerateMasterPNG(ctx context.Context, client openai.Client, model, prompt string, side int, transparent bool, seed *int) (image.Image, error) {
	return GenerateMasterPNGWithQuality(ctx, client, model, prompt, side, transparent, "high", seed)
}

func GenerateMasterPNGWithQuality(ctx context.Context, client openai.Client, model, prompt string, side int, transparent bool, quality string, seed *int) (image.Image, error) {
	// openai-go ImageGenerateParams currently exposes core fields; background & quality may not yet be first-class,
	// so we leverage SetExtraFields for transparency & quality if supported by backend.
	params := openai.ImageGenerateParams{
		Model:  model,
		Prompt: prompt,
		// NOTE: Omit ResponseFormat – some backends now default to base64 JSON and reject unknown parameter.
		N: openai.Int(1),
	}
	// Size enumeration supports specific constants; only set if 1024, else send via extra field.
	if side == 1024 {
		params.Size = openai.ImageGenerateParamsSize1024x1024
	} else {
		params.SetExtraFields(map[string]any{"size": fmt.Sprintf("%dx%d", side, side)})
	}
	if transparent {
		params.Background = openai.ImageGenerateParamsBackgroundTransparent
	} else {
		params.Background = openai.ImageGenerateParamsBackgroundOpaque
	}
	
	// Set quality parameter
	switch quality {
	case "low":
		params.Quality = openai.ImageGenerateParamsQualityLow
	case "medium":
		params.Quality = openai.ImageGenerateParamsQualityMedium  
	case "high":
		params.Quality = openai.ImageGenerateParamsQualityHigh
	case "auto":
		params.Quality = openai.ImageGenerateParamsQualityAuto
	default:
		params.Quality = openai.ImageGenerateParamsQualityHigh // fallback
	}
	// Note: Seed parameter removed as it's not supported by OpenAI API
	resp, err := client.Images.Generate(ctx, params)
	if err != nil {
		return nil, err
	}
	if len(resp.Data) == 0 {
		return nil, errors.New("no image returned")
	}
	// Prefer base64 JSON field when present, else attempt to treat URL/content future-proof.
	b64 := resp.Data[0].B64JSON
	var img image.Image
	var decErr error
	if b64 != "" {
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return nil, err
		}
		img, decErr = png.Decode(bytes.NewReader(raw))
	} else if resp.Data[0].URL != "" {
		// Fallback: attempt to fetch URL (rare in current tests; keep simple w/ httpClient)
		cli := httpClient()
		res, err := cli.Get(resp.Data[0].URL)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		img, decErr = png.Decode(res.Body)
	} else {
		return nil, errors.New("empty image data")
	}
	if decErr != nil {
		return nil, decErr
	}
	return img, nil
}

func BuildSVGPrompt(userPrompt, paletteHint string) string {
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

func GenerateSVG(ctx context.Context, client openai.Client, model, prompt string) (string, error) {
	completion, err := client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model: model,
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage("You are an SVG icon designer. Output ONLY raw SVG markup."),
			openai.UserMessage(prompt),
		},
		MaxTokens: openai.Int(2000),
	})
	if err != nil {
		return "", err
	}
	if len(completion.Choices) == 0 {
		return "", errors.New("no SVG returned")
	}
	svg := strings.TrimSpace(completion.Choices[0].Message.Content)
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

func SavePNG(img image.Image, path string) error {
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
		if err := SavePNG(im, filepath.Join(dir, fmt.Sprintf("%d.png", s))); err != nil {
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


func httpClient() *http.Client { // retained for tests relying on timeout check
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
