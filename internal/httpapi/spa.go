package httpapi

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

var textTypes = map[string]string{
	".css":  "text/css; charset=utf-8",
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".json": "application/json",
	".md":   "text/markdown; charset=utf-8",
	".svg":  "image/svg+xml",
	".txt":  "text/plain; charset=utf-8",
	".xml":  "text/xml; charset=utf-8",
}

type gzipCache struct {
	web   fs.FS
	files sync.Map
}

func (c *gzipCache) get(name string) []byte {
	if cached, ok := c.files.Load(name); ok {
		return cached.([]byte)
	}
	raw, err := fs.ReadFile(c.web, name)
	if err != nil {
		return nil
	}
	var buf bytes.Buffer
	writer, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	_, _ = writer.Write(raw)
	_ = writer.Close()
	var compressed []byte
	if buf.Len() < len(raw) {
		compressed = buf.Bytes()
	}
	c.files.Store(name, compressed)
	return compressed
}

func acceptsGzip(r *http.Request) bool {
	for _, coding := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		name, params, _ := strings.Cut(coding, ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		q, weighted := strings.CutPrefix(strings.TrimSpace(params), "q=")
		if !weighted {
			return true
		}
		weight, err := strconv.ParseFloat(q, 64)
		return err == nil && weight > 0
	}
	return false
}

func spa(web fs.FS) http.Handler {
	files := http.FileServerFS(web)
	cache := &gzipCache{web: web}
	serve := func(w http.ResponseWriter, r *http.Request, name string, raw func()) {
		contentType, text := textTypes[path.Ext(name)]
		if !text {
			raw()
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Add("Vary", "Accept-Encoding")
		if acceptsGzip(r) {
			if compressed := cache.get(name); compressed != nil {
				w.Header().Set("Content-Encoding", "gzip")
				http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(compressed))
				return
			}
		}
		raw()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if info, err := fs.Stat(web, name); err == nil && !info.IsDir() {
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			serve(w, r, name, func() { files.ServeHTTP(w, r) })
			return
		}
		page := name + "/index.html"
		if _, err := fs.Stat(web, page); err != nil {
			page = "index.html"
		}
		w.Header().Set("Cache-Control", "no-cache")
		serve(w, r, page, func() { http.ServeFileFS(w, r, web, page) })
	})
}
