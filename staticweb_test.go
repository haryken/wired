package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaticHandlerGzipAndCache(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "style.css"), []byte(strings.Repeat("body{color:#fff}", 200)), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html><body>ok</body></html>"), 0644); err != nil {
		t.Fatal(err)
	}
	h := newStaticHandler(dir)

	css := httptest.NewRequest(http.MethodGet, "/style.css", nil)
	css.Header.Set("Accept-Encoding", "gzip")
	cssRec := httptest.NewRecorder()
	h.ServeHTTP(cssRec, css)
	if cssRec.Code != 200 {
		t.Fatalf("css status %d", cssRec.Code)
	}
	if got := cssRec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("css encoding %q", got)
	}
	if got := cssRec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("css cache %q", got)
	}
	zr, err := gzip.NewReader(cssRec.Body)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(plain), "body{color:#fff}") {
		t.Fatalf("css body %q", plain)
	}
	if cssRec.Body.Len() >= len(plain) {
		t.Fatalf("gzip did not shrink css: %d >= %d", cssRec.Body.Len(), len(plain))
	}

	page := httptest.NewRequest(http.MethodGet, "/", nil)
	pageRec := httptest.NewRecorder()
	h.ServeHTTP(pageRec, page)
	if pageRec.Code != 200 {
		t.Fatalf("index status %d", pageRec.Code)
	}
	if got := pageRec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("index cache %q", got)
	}
	if pageRec.Header().Get("Content-Encoding") != "" {
		t.Fatal("index should stay uncompressed when the client did not ask for gzip")
	}
}
