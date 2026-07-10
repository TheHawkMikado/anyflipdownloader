package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func TestSanitizeURL(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "mobile index url", in: "https://online.anyflip.com/crvdx/anrd/mobile/index.html", want: "/crvdx/anrd"},
		{name: "bare book url", in: "https://anyflip.com/crvdx/anrd", want: "/crvdx/anrd"},
		{name: "trailing slash", in: "https://anyflip.com/crvdx/anrd/", want: "/crvdx/anrd"},
		{name: "too short", in: "https://anyflip.com/crvdx", wantErr: true},
		{name: "no path", in: "https://anyflip.com/", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := url.Parse(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			err = sanitizeURL(u)
			if (err != nil) != tt.wantErr {
				t.Fatalf("sanitizeURL(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if !tt.wantErr && u.Path != tt.want {
				t.Errorf("sanitizeURL(%q) path = %q, want %q", tt.in, u.Path, tt.want)
			}
		})
	}
}

func TestDownloadBaseURL(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "https://anyflip.com/crvdx/anrd", want: "https://online.anyflip.com/"},
		{in: "https://online.anyflip.com/crvdx/anrd", want: "https://online.anyflip.com/"},
		{in: "http://127.0.0.1:8080/crvdx/anrd", want: "http://127.0.0.1:8080"},
	}
	for _, tt := range tests {
		u, err := url.Parse(tt.in)
		if err != nil {
			t.Fatal(err)
		}
		if got := downloadBaseURL(u).String(); got != tt.want {
			t.Errorf("downloadBaseURL(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestCleanDownloadURL(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{
			in:   "https://online.anyflip.com/crvdx/anrd/files/files/large/page1.jpg",
			want: "https://online.anyflip.com/crvdx/anrd/files/large/page1.jpg",
		},
		{
			in:   "https://online.anyflip.com/crvdx/anrd/files/large/../mobile/1.jpg",
			want: "https://online.anyflip.com/crvdx/anrd/files/mobile/1.jpg",
		},
		{
			in:   "https://online.anyflip.com/crvdx/anrd/files/mobile/1.jpg",
			want: "https://online.anyflip.com/crvdx/anrd/files/mobile/1.jpg",
		},
	}
	for _, tt := range tests {
		if got := cleanDownloadURL(tt.in); got != tt.want {
			t.Errorf("cleanDownloadURL(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// makeTestJPEG returns a small valid JPEG image.
func makeTestJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for x := 0; x < 16; x++ {
		for y := 0; y < 16; y++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 16), G: uint8(y * 16), B: 128, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// newMockAnyflipServer serves a config.js and page images with the same URL
// layout as a real anyflip book (e.g. /crvdx/anrd/mobile/index.html).
func newMockAnyflipServer(t *testing.T, configjs string, pagePaths []string) *httptest.Server {
	t.Helper()
	jpegData := makeTestJPEG(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/crvdx/anrd/mobile/javascript/config.js", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, configjs)
	})
	for _, p := range pagePaths {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write(jpegData)
		})
	}
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

// TestEndToEndLargePages exercises the full pipeline against a mock anyflip
// server: config.js discovery, page name parsing ("n" entries with "../"
// traversal like real books), parallel download, and PDF conversion.
func TestEndToEndLargePages(t *testing.T) {
	configjs := `var bookConfig={"title":"Test Flipbook","pageCount":"3",` +
		`"fliphtml5_pages":[{"n":["../files/large/page1.jpg"]},{"n":["../files/large/page2.jpg"]},{"n":["../files/large/page3.jpg"]}]};`
	pagePaths := []string{
		"/crvdx/anrd/files/large/page1.jpg",
		"/crvdx/anrd/files/large/page2.jpg",
		"/crvdx/anrd/files/large/page3.jpg",
	}
	server := newMockAnyflipServer(t, configjs, pagePaths)

	oldTitle := title
	title = ""
	t.Cleanup(func() { title = oldTitle })

	bookURL, err := url.Parse(server.URL + "/crvdx/anrd/mobile/index.html")
	if err != nil {
		t.Fatal(err)
	}

	fb, err := prepareDownload(bookURL)
	if err != nil {
		t.Fatalf("prepareDownload() error = %v", err)
	}
	// govalidator.SafeFileName lowercases and dash-separates the book title
	if fb.title != "test-flipbook" {
		t.Errorf("title = %q, want %q", fb.title, "test-flipbook")
	}
	if fb.pageCount != 3 {
		t.Fatalf("pageCount = %d, want 3", fb.pageCount)
	}
	if len(fb.pageURLs) != 3 {
		t.Fatalf("got %d page URLs, want 3", len(fb.pageURLs))
	}

	downloadDir := filepath.Join(t.TempDir(), "pages")
	err = fb.downloadImages(downloadDir, downloadOptions{threads: 2, retries: 1, retryDelay: 10 * time.Millisecond})
	if err != nil {
		t.Fatalf("downloadImages() error = %v", err)
	}

	entries, err := os.ReadDir(downloadDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("downloaded %d files, want 3", len(entries))
	}

	outputFile := filepath.Join(t.TempDir(), "output.pdf")
	if err := createPDF(outputFile, downloadDir, 2); err != nil {
		t.Fatalf("createPDF() error = %v", err)
	}
	pages, err := api.PageCountFile(outputFile)
	if err != nil {
		t.Fatalf("generated PDF is not readable: %v", err)
	}
	if pages != 3 {
		t.Errorf("PDF has %d pages, want 3", pages)
	}
}

// TestEndToEndMobileFallback covers books whose config.js has no "n" page
// entries; page URLs must fall back to files/mobile/<n>.jpg.
func TestEndToEndMobileFallback(t *testing.T) {
	configjs := `var bookConfig={"title":"Fallback Book","pageCount":"2"};`
	server := newMockAnyflipServer(t, configjs, nil)

	oldTitle := title
	title = ""
	t.Cleanup(func() { title = oldTitle })

	bookURL, err := url.Parse(server.URL + "/crvdx/anrd/mobile/index.html")
	if err != nil {
		t.Fatal(err)
	}

	fb, err := prepareDownload(bookURL)
	if err != nil {
		t.Fatalf("prepareDownload() error = %v", err)
	}
	if len(fb.pageURLs) != 2 {
		t.Fatalf("got %d page URLs, want 2", len(fb.pageURLs))
	}
	for i, pageURL := range fb.pageURLs {
		wantSuffix := fmt.Sprintf("/crvdx/anrd/files/mobile/%d.jpg", i+1)
		if !strings.HasSuffix(pageURL, wantSuffix) {
			t.Errorf("pageURLs[%d] = %q, want suffix %q", i, pageURL, wantSuffix)
		}
	}
}
