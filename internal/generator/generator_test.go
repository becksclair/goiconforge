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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
)

const (
	expectedErrStr = "expected error"
	promptFlag     = "--prompt"
)

// mockAPIServer creates a minimal fake OpenAI server for images + chat endpoints.
func mockAPIServer(t *testing.T, img image.Image, svg string) *httptest.Server {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/images/generations" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(200)
			_, _ = w.Write([]byte(fmt.Sprintf(`{"data":[{"b64_json":"%s"}]}`, b64)))
			return
		}
		if r.URL.Path == "/v1/chat/completions" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(200)
			_, _ = w.Write([]byte(fmt.Sprintf(`{"choices":[{"message":{"role":"assistant","content":%q}}]}`, svg)))
			return
		}
		w.WriteHeader(404)
	}))
}

func TestScaleToSquare(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	out := scaleToSquare(img, 64)
	if out.Bounds().Dx() != 64 || out.Bounds().Dy() != 64 {
		t.Fatalf("expected 64x64")
	}
}

func TestCompositeBackground(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	bg := color.NRGBA{10, 20, 30, 255}
	out := compositeBackground(img, bg)
	if out.NRGBAAt(0, 0) != bg {
		t.Fatalf("bg mismatch")
	}
}

func TestParseHexColor(t *testing.T) {
	c, err := parseHexColor("#112233")
	if err != nil || c.R != 0x11 || c.G != 0x22 || c.B != 0x33 || c.A != 0xFF {
		t.Fatalf("bad parse")
	}
	if _, err := parseHexColor("#xyz"); err == nil {
		t.Fatalf(expectedErrStr)
	}
}

func TestGenerateMasterPNGAndSVG(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	srv := mockAPIServer(t, img, "<svg width='1024' height='1024'></svg>")
	defer srv.Close()
	client := openai.NewClient(option.WithBaseURL(srv.URL+"/v1"), option.WithAPIKey("k"))
	ctx := context.Background()
	out, err := generateMasterPNG(ctx, client, "model-img", "prompt", 8, true, nil)
	if err != nil {
		t.Fatalf("master: %v", err)
	}
	if out.Bounds().Dx() != 8 {
		t.Fatalf("width mismatch")
	}
	svg, err := generateSVG(ctx, client, "model-chat", buildSVGPrompt("p", ""))
	if err != nil {
		t.Fatalf("svg: %v", err)
	}
	if !strings.Contains(svg, "<svg") {
		t.Fatalf("missing svg tag")
	}
}

func TestGenerateSVGErs(t *testing.T) {
	srv := mockAPIServer(t, image.NewNRGBA(image.Rect(0, 0, 8, 8)), "no tag here")
	defer srv.Close()
	client := openai.NewClient(option.WithBaseURL(srv.URL+"/v1"), option.WithAPIKey("k"))
	_, err := generateSVG(context.Background(), client, "m", buildSVGPrompt("p", ""))
	if err == nil {
		t.Fatalf(expectedErrStr)
	}
}

func TestGenerateMasterPNGErs(t *testing.T) {
	// 500 error
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500); _, _ = w.Write([]byte("fail")) }))
	defer srv.Close()
	client := openai.NewClient(option.WithBaseURL(srv.URL+"/v1"), option.WithAPIKey("k"))
	_, err := generateMasterPNG(context.Background(), client, "m", "p", 8, true, nil)
	if err == nil {
		t.Fatalf(expectedErrStr)
	}
	// invalid base64
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"***bad***"}]}`))
	}))
	defer srv2.Close()
	client2 := openai.NewClient(option.WithBaseURL(srv2.URL+"/v1"), option.WithAPIKey("k"))
	_, err = generateMasterPNG(context.Background(), client2, "m", "p", 8, true, nil)
	if err == nil {
		t.Fatalf("expected decode error")
	}
}

// Ensure we no longer send deprecated/unsupported response_format parameter.
func TestGenerateMasterPNGNoResponseFormat(t *testing.T) {
	var bodyCapture string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/images/generations" {
			b, _ := io.ReadAll(r.Body)
			bodyCapture = string(b)
			// minimal valid-ish PNG header bytes (not a full PNG but unused by decoder due to early fail being acceptable in this test)
			pngBytes := []byte{137, 80, 78, 71, 13, 10, 26, 10}
			_, _ = w.Write([]byte(`{"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString(pngBytes) + `"}]}`))
			return
		}
		w.WriteHeader(404)
	}))
	defer srv.Close()
	client := openai.NewClient(option.WithBaseURL(srv.URL+"/v1"), option.WithAPIKey("k"))
	_, _ = generateMasterPNG(context.Background(), client, "m", "p", 8, true, nil)
	if strings.Contains(bodyCapture, "response_format") {
		t.Fatalf("unexpected response_format field in request body: %s", bodyCapture)
	}
}

func TestHelpers(t *testing.T) {
	if !oneOf(2, []int{1, 2, 3}) || oneOf(5, []int{1, 2, 3}) {
		t.Fatalf("oneOf logic")
	}
	if optSeed(-1) != nil {
		t.Fatalf("optSeed nil expected")
	}
	if v := optSeed(3); v == nil || *v != 3 {
		t.Fatalf("optSeed value")
	}
	if tern(true, 1, 2) != 1 || tern(false, 1, 2) != 2 {
		t.Fatalf("tern failed")
	}
}

func TestFailAndMust(t *testing.T) {
	old := osExit
	defer func() { osExit = old }()
	var code int
	osExit = func(c int) { code = c }
	fail("x")
	if code != 1 {
		t.Fatalf("fail exit")
	}
	code = 0
	must(errors.New("boom"))
	if code != 1 {
		t.Fatalf("must exit")
	}
}

func TestRunValidation(t *testing.T) {
	old := osExit
	defer func() { osExit = old }()
	type exitPanic struct{ code int }
	var code int
	wrap := func(args []string) {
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
	wrap([]string{promptFlag, ""})
	if code != 1 {
		t.Fatalf("missing prompt")
	}
	wrap([]string{promptFlag, "x", "--master-size", "999"})
	if code != 1 {
		t.Fatalf("bad size")
	}
	os.Unsetenv("OPENAI_API_KEY")
	wrap([]string{promptFlag, "ok"})
	if code != 1 {
		t.Fatalf("missing key")
	}
	runtime.KeepAlive(code)
}

func TestBuildSVGPrompt(t *testing.T) {
	p := buildSVGPrompt("A cat", "#ff00aa")
	if !strings.Contains(p, "A cat") || !strings.Contains(p, "Palette hint") {
		t.Fatalf("missing content")
	}
}

func TestParseHexColorAlpha(t *testing.T) {
	c, err := parseHexColor("11223344")
	if err != nil || c.A != 0x44 {
		t.Fatalf("alpha parse")
	}
}

func TestRenameNoop(t *testing.T) {
	if err := rename("does_not_exist", "x"); err != nil {
		t.Fatalf("rename noop")
	}
}

func TestHTTPClient(t *testing.T) {
	if httpClient().Timeout == 0 {
		t.Fatalf("timeout")
	}
}
