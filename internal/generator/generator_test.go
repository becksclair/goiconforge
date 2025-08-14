package generator

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// --- Helpers for test HTTP servers ---

func mockImageServer(t *testing.T, img image.Image) *httptest.Server {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	b64 := encodeToB64(buf.Bytes())
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/v1/images/generations") {
			w.WriteHeader(200)
			_, _ = w.Write([]byte(`{"data":[{"b64_json":"` + b64 + `"}]}`))
			return
		}
		if strings.Contains(r.URL.Path, "/v1/chat/completions") {
			w.WriteHeader(200)
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"<svg viewBox='0 0 1024 1024' width='1024' height='1024'></svg>"}}]}`))
			return
		}
		w.WriteHeader(404)
	}))
}

func encodeToB64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// --- Tests ---

func TestScaleToSquare(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	out := scaleToSquare(img, 64)
	if out.Bounds().Dx() != 64 || out.Bounds().Dy() != 64 {
		t.Fatalf("expected 64x64 got %dx%d", out.Bounds().Dx(), out.Bounds().Dy())
	}
}

func TestCompositeBackground(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	bg := color.NRGBA{R: 10, G: 20, B: 30, A: 255}
	out := compositeBackground(img, bg)
	if out.NRGBAAt(0, 0) != bg {
		t.Fatalf("expected bg pixel %v got %v", bg, out.NRGBAAt(0, 0))
	}
}

func TestParseHexColor(t *testing.T) {
	c, err := parseHexColor("#112233")
	if err != nil || c.R != 0x11 || c.G != 0x22 || c.B != 0x33 || c.A != 0xFF {
		t.Fatalf("unexpected color %#v err %v", c, err)
	}
	if _, err := parseHexColor("#xyz"); err == nil {
		t.Fatal("expected error")
	}
}

func TestHelpers(t *testing.T) {
	if !oneOf(2, []int{1, 2, 3}) {
		t.Fatal("oneOf failed")
	}
	if oneOf(5, []int{1, 2, 3}) {
		t.Fatal("oneOf unexpected true")
	}
	if optSeed(-1) != nil {
		t.Fatal("optSeed should be nil")
	}
	if v := optSeed(3); v == nil || *v != 3 {
		t.Fatal("optSeed value incorrect")
	}
	if tern(true, 1, 2) != 1 || tern(false, 1, 2) != 2 {
		t.Fatal("tern incorrect")
	}
}

func TestGenerateMasterPNGAndSVG(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	srv := mockImageServer(t, img)
	defer srv.Close()
	ctx := context.Background()
	out, err := generateMasterPNG(ctx, srv.URL, "k", "m", "prompt", 8, true, "high", nil)
	if err != nil {
		t.Fatalf("generateMasterPNG error: %v", err)
	}
	if out.Bounds().Dx() != 8 {
		t.Fatalf("unexpected width")
	}
	svg, err := generateSVG(ctx, srv.URL, "k", "m2", buildSVGPrompt("p", ""))
	if err != nil {
		t.Fatalf("generateSVG error: %v", err)
	}
	if !strings.Contains(svg, "<svg") {
		t.Fatal("svg tag missing")
	}
}

func TestSavePNGSetAndContainers(t *testing.T) {
	// Use 1024 base to satisfy ICNS library which expects large source for downscaling
	img := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	dir := t.TempDir()
	// PNG set
	if err := savePNGSet(img, filepath.Join(dir, "png"), []int{8, 16}); err != nil {
		t.Fatalf("savePNGSet: %v", err)
	}
	for _, s := range []int{8, 16} {
		if _, err := os.Stat(filepath.Join(dir, "png", fmt.Sprintf("%d.png", s))); err != nil {
			t.Fatalf("missing size %d: %v", s, err)
		}
	}
	// ICO
	icoPath := filepath.Join(dir, "App.ico")
	if err := saveICO(img, icoPath, []int{16}); err != nil {
		t.Fatalf("saveICO: %v", err)
	}
	if fi, err := os.Stat(icoPath); err != nil || fi.Size() == 0 {
		t.Fatalf("ico not written")
	}
	// ICNS
	icnsPath := filepath.Join(dir, "App.icns")
	if err := saveICNS(img, icnsPath); err != nil {
		t.Fatalf("saveICNS: %v", err)
	}
	if fi, err := os.Stat(icnsPath); err != nil || fi.Size() == 0 {
		t.Fatalf("icns not written")
	}
}

func TestRename(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(src, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "b.txt")
	if err := rename(src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatal("rename failed")
	}
}

func TestFailAndMust(t *testing.T) {
	old := osExit
	defer func() { osExit = old }()
	var code int
	osExit = func(c int) { code = c }
	fail("err")
	if code != 1 {
		t.Fatalf("expected exit code 1 got %d", code)
	}
	// must path
	code = 0
	must(errors.New("boom"))
	if code != 1 {
		t.Fatalf("must should exit with 1")
	}
}

func TestRunValidation(t *testing.T) {
	old := osExit
	defer func() { osExit = old }()
	type exitPanic struct{ code int }
	var code int
	const promptFlag = "--prompt"
	exec := func(args []string) {
		defer func() {
			if r := recover(); r != nil {
				if ep, ok := r.(exitPanic); ok {
					code = ep.code
				} else {
					panic(r)
				}
			}
		}()
		osExit = func(c int) { panic(exitPanic{c}) }
		Run(args)
	}
	// Missing prompt
	exec([]string{promptFlag, ""})
	if code != 1 {
		t.Fatalf("expected exit for missing prompt")
	}
	// Invalid master size
	exec([]string{promptFlag, "x", "--master-size", "999"})
	if code != 1 {
		t.Fatalf("expected exit for invalid master size")
	}
	// Missing API key (set prompt ok)
	os.Unsetenv("OPENAI_API_KEY")
	exec([]string{promptFlag, "ok"})
	if code != 1 {
		t.Fatalf("expected exit for missing api key")
	}
	runtime.KeepAlive(code)
}

func TestBuildSVGPrompt(t *testing.T) {
	p := buildSVGPrompt("A cat", "#ff00aa, pastel")
	if !strings.Contains(p, "A cat") || !strings.Contains(p, "Palette hint") {
		t.Fatalf("prompt missing expected content: %s", p)
	}
}

func TestParseHexColorAlpha(t *testing.T) {
	c, err := parseHexColor("11223344")
	if err != nil || c.A != 0x44 {
		t.Fatalf("expected alpha parse, got %#v err %v", c, err)
	}
}

func TestRenameNoop(t *testing.T) {
	if err := rename("nonexistent_src_dont_create", "dest"); err != nil {
		t.Fatalf("rename should ignore missing src: %v", err)
	}
}

func TestHTTPClient(t *testing.T) {
	if httpClient().Timeout == 0 {
		t.Fatal("expected timeout set")
	}
}

func TestGenerateMasterPNGErs(t *testing.T) {
	// 500 error path
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500); _, _ = w.Write([]byte("fail")) }))
	defer srv.Close()
	_, err := generateMasterPNG(context.Background(), srv.URL, "k", "m", "p", 8, true, "high", nil)
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("expected 500 error got %v", err)
	}
	// Invalid base64 path
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"***notb64***"}]}`))
	}))
	defer srv2.Close()
	_, err = generateMasterPNG(context.Background(), srv2.URL, "k", "m", "p", 8, true, "high", nil)
	if err == nil {
		t.Fatalf("expected base64 decode error")
	}
}

func TestGenerateSVGErs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"no tag here"}}]}`))
	}))
	defer srv.Close()
	_, err := generateSVG(context.Background(), srv.URL, "k", "m", buildSVGPrompt("p", ""))
	if err == nil {
		t.Fatalf("expected missing <svg> tag error")
	}
}
