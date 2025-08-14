package generator

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
)

// Unit tests that use mocked OpenAI API responses.
// For real API integration tests, see generator_integration_test.go

// TestRunSuccessWithMocks exercises the full happy path of Run ensuring generated assets exist.
func TestRunSuccessWithMocks(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), 200, 255})
		}
	}
	srv := mockAPIServer(t, img, "<svg width='1024' height='1024'></svg>")
	defer srv.Close()

	dir := t.TempDir()
	old := osExit
	defer func() { osExit = old }()
	osExit = func(code int) { t.Fatalf("unexpected exit %d", code) }

	t.Setenv("OPENAI_API_KEY", "dummy")

	Run([]string{"--prompt", "test icon", "--openai-base", srv.URL + "/v1", "--out", dir, "--master-size", "1024"})

	expectFiles := []string{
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
	for _, rel := range expectFiles {
		p := filepath.Join(dir, rel)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected generated file missing: %s", p)
		}
	}
}

// TestRunNoSVGWithMocks ensures --no-svg flag omits SVG file.
func TestRunNoSVGWithMocks(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	srv := mockAPIServer(t, img, "<svg width='1024' height='1024'></svg>")
	defer srv.Close()

	dir := t.TempDir()
	old := osExit
	defer func() { osExit = old }()
	osExit = func(code int) { t.Fatalf("unexpected exit %d", code) }
	t.Setenv("OPENAI_API_KEY", "dummy")
	Run([]string{"--prompt", "test icon", "--openai-base", srv.URL + "/v1", "--out", dir, "--master-size", "1024", "--no-svg"})
	if _, err := os.Stat(filepath.Join(dir, "App.svg")); err == nil {
		t.Fatalf("App.svg should not exist when --no-svg is used")
	}
}

// TestSaveFunctionsWithMocks covers savePNGSet, saveICO, saveICNS directly.
func TestSaveFunctionsWithMocks(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1024; x++ {
			img.SetNRGBA(x, y, color.NRGBA{10, 20, 30, 255})
		}
	}
	t.Run("png set", func(t *testing.T) {
		dir := t.TempDir()
		if err := savePNGSet(img, filepath.Join(dir, "set"), []int{16, 32, 64}); err != nil {
			t.Fatalf("savePNGSet: %v", err)
		}
		for _, s := range []int{16, 32, 64} {
			p := filepath.Join(dir, "set", fmt.Sprintf("%d.png", s))
			fi, err := os.Stat(p)
			if err != nil || fi.Size() == 0 {
				t.Fatalf("expected resized png %s", p)
			}
		}
	})
	t.Run("ico", func(t *testing.T) {
		dir := t.TempDir()
		icoPath := filepath.Join(dir, "icon.ico")
		if err := saveICO(img, icoPath, []int{16, 32}); err != nil {
			t.Fatalf("saveICO: %v", err)
		}
		if fi, err := os.Stat(icoPath); err != nil || fi.Size() == 0 {
			t.Fatalf("ico file missing or empty")
		}
	})
	t.Run("icns", func(t *testing.T) {
		dir := t.TempDir()
		icnsPath := filepath.Join(dir, "icon.icns")
		if err := saveICNS(img, icnsPath); err != nil {
			t.Fatalf("saveICNS: %v", err)
		}
		if fi, err := os.Stat(icnsPath); err != nil || fi.Size() == 0 {
			t.Fatalf("icns file missing or empty")
		}
	})
	t.Run("scale and master", func(t *testing.T) {
		small := image.NewNRGBA(image.Rect(0, 0, 40, 20))
		sq := scaleToSquare(small, 64)
		if sq.Bounds().Dx() != 64 || sq.Bounds().Dy() != 64 {
			t.Fatalf("scaleToSquare dimension mismatch")
		}
		srv := mockAPIServer(t, image.NewNRGBA(image.Rect(0, 0, 8, 8)), "<svg></svg>")
		defer srv.Close()
		client := openai.NewClient(option.WithBaseURL(srv.URL+"/v1"), option.WithAPIKey("k"))
		if _, err := GenerateMasterPNG(context.Background(), client, "m", "p", 1024, true, nil); err != nil {
			t.Fatalf("generateMasterPNG: %v", err)
		}
	})
}
