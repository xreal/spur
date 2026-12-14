package ingest

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
)

// script serves the built tracker with a precompressed gzip body and an
// ETag, so repeat visits cost a 304.
type script struct {
	raw, gzipped []byte
	etag         string
}

func newScript(raw []byte) *script {
	if len(raw) == 0 {
		return &script{}
	}

	var gz bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	_, _ = zw.Write(raw)
	_ = zw.Close()

	sum := sha256.Sum256(raw)

	return &script{raw: raw, gzipped: gz.Bytes(), etag: `"` + hex.EncodeToString(sum[:8]) + `"`}
}

func (sc *script) serve(w http.ResponseWriter, r *http.Request) {
	if len(sc.raw) == 0 {
		http.NotFound(w, r)
		return
	}

	h := w.Header()
	h.Set("Content-Type", "text/javascript; charset=utf-8")
	h.Set("Cache-Control", "public, max-age=3600, stale-while-revalidate=86400")
	h.Set("ETag", sc.etag)
	h.Set("Vary", "Accept-Encoding")
	h.Set("X-Content-Type-Options", "nosniff")
	// Shops that isolate their pages (COEP require-corp) may still load it.
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")

	if r.Header.Get("If-None-Match") == sc.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	body := sc.raw
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		body = sc.gzipped
	}
	_, _ = io.Copy(w, bytes.NewReader(body))
}
