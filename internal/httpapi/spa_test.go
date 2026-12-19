package httpapi

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSPA(t *testing.T) {
	web := fstest.MapFS{
		"index.html":         {Data: []byte("shell")},
		"docs/index.html":    {Data: []byte("docs")},
		"docs/quickstart.md": {Data: []byte("# Quickstart")},
		"assets/app.js":      {Data: []byte("js")},
		"favicon.svg":        {Data: []byte("icon")},
		"llms.txt":           {Data: []byte("# EmailAuthn")},
	}
	tests := map[string]struct {
		path        string
		body        string
		cache       string
		contentType string
	}{
		"root":           {path: "/", body: "shell", cache: "no-cache"},
		"deep link":      {path: "/dashboard/x/y", body: "shell", cache: "no-cache"},
		"asset":          {path: "/assets/app.js", body: "js", cache: "public, max-age=31536000, immutable"},
		"root file":      {path: "/favicon.svg", body: "icon", cache: "no-cache"},
		"missing file":   {path: "/assets/gone.js", body: "shell", cache: "no-cache"},
		"prerendered":    {path: "/docs", body: "docs", cache: "no-cache"},
		"trailing slash": {path: "/docs/", body: "docs", cache: "no-cache"},
		"twin":           {path: "/docs/quickstart.md", body: "# Quickstart", cache: "no-cache", contentType: "text/markdown; charset=utf-8"},
		"llms.txt":       {path: "/llms.txt", body: "# EmailAuthn", cache: "no-cache", contentType: "text/plain; charset=utf-8"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			spa(web).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, test.path, nil))
			if recorder.Code != http.StatusOK {
				t.Fatalf("status %d, want 200", recorder.Code)
			}
			if got := strings.TrimSpace(recorder.Body.String()); got != test.body {
				t.Errorf("body %q, want %q", got, test.body)
			}
			if got := recorder.Header().Get("Cache-Control"); got != test.cache {
				t.Errorf("Cache-Control %q, want %q", got, test.cache)
			}
			if got := recorder.Header().Get("Content-Type"); test.contentType != "" && got != test.contentType {
				t.Errorf("Content-Type %q, want %q", got, test.contentType)
			}
		})
	}
}

func TestSPAGzip(t *testing.T) {
	page := strings.Repeat("<p>shell</p>", 200)
	web := fstest.MapFS{
		"index.html":  {Data: []byte(page)},
		"favicon.png": {Data: []byte(strings.Repeat("png", 200))},
		"tiny.txt":    {Data: []byte("a")},
	}
	tests := map[string]struct {
		path           string
		acceptEncoding string
		gzipped        bool
		body           string
	}{
		"gzip accepted":        {path: "/", acceptEncoding: "br, gzip", gzipped: true, body: page},
		"gzip refused by q":    {path: "/", acceptEncoding: "gzip;q=0", body: page},
		"no accept-encoding":   {path: "/", body: page},
		"fallback gzipped":     {path: "/dashboard", acceptEncoding: "gzip", gzipped: true, body: page},
		"binary never gzipped": {path: "/favicon.png", acceptEncoding: "gzip", body: strings.Repeat("png", 200)},
		"larger when gzipped":  {path: "/tiny.txt", acceptEncoding: "gzip", body: "a"},
	}
	handler := spa(web)
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			if test.acceptEncoding != "" {
				request.Header.Set("Accept-Encoding", test.acceptEncoding)
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status %d, want 200", recorder.Code)
			}
			if vary := recorder.Header().Get("Vary") == "Accept-Encoding"; vary == strings.HasSuffix(test.path, ".png") {
				t.Errorf("Vary %q on %s", recorder.Header().Get("Vary"), test.path)
			}
			var body io.Reader = recorder.Body
			if got := recorder.Header().Get("Content-Encoding") == "gzip"; got != test.gzipped {
				t.Fatalf("gzipped %t, want %t", got, test.gzipped)
			}
			if test.gzipped {
				reader, err := gzip.NewReader(recorder.Body)
				if err != nil {
					t.Fatalf("gzip: %v", err)
				}
				body = reader
				if got := recorder.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
					t.Errorf("Content-Type %q, want text/html", got)
				}
			}
			got, err := io.ReadAll(body)
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			if string(got) != test.body {
				t.Errorf("body %d bytes, want %d", len(got), len(test.body))
			}
		})
	}
}
