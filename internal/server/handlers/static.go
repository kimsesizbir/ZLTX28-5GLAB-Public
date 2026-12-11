package handlers

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server"
)

type embeddedAsset struct {
	raw         []byte
	gzipped     []byte
	etag        string
	contentType string
}

// Static serves runtime JSON files from disk and UI assets using either
// disk-override-first (default) or embedded-UI-first (-embed-ui) strategy,
// with ETag / If-None-Match (304 Not Modified) and pre-compressed gzip bytes.
type Static struct {
	docRoot string
	embedUI bool
	assets  map[string]*embeddedAsset
}

// NewStatic returns a disk-only static file handler rooted at docRoot.
func NewStatic(docRoot string) *Static {
	return NewStaticWithEmbed(docRoot, nil, false)
}

// NewStaticWithEmbed returns a static file handler backed by docRoot and an optional
// embedded fs.FS (e.g. web.FS). Every file in embedFS has its SHA-256 ETag and
// gzip-compressed bytes pre-computed once at startup.
func NewStaticWithEmbed(docRoot string, embedFS fs.FS, embedUI bool) *Static {
	s := &Static{
		docRoot: docRoot,
		embedUI: embedUI,
		assets:  make(map[string]*embeddedAsset),
	}
	if embedFS != nil {
		s.preloadEmbedFS(embedFS)
	}
	return s
}

func (h *Static) preloadEmbedFS(embedFS fs.FS) {
	_ = fs.WalkDir(embedFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(p), ".go") {
			return nil
		}
		raw, err := fs.ReadFile(embedFS, p)
		if err != nil {
			return nil
		}
		sum := sha256.Sum256(raw)
		etag := fmt.Sprintf(`"%x"`, sum[:8])

		var gzBuf bytes.Buffer
		gz, err := gzip.NewWriterLevel(&gzBuf, gzip.BestCompression)
		var gzBytes []byte
		if err == nil {
			if _, werr := gz.Write(raw); werr == nil {
				if cerr := gz.Close(); cerr == nil {
					gzBytes = gzBuf.Bytes()
				}
			}
		}

		urlPath := "/" + strings.TrimPrefix(path.Clean(p), "/")
		h.assets[urlPath] = &embeddedAsset{
			raw:         raw,
			gzipped:     gzBytes,
			etag:        etag,
			contentType: detectContentType(urlPath, raw),
		}
		return nil
	})
}

func (h *Static) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	cleaned := path.Clean("/" + r.URL.Path)
	if cleaned == "/" {
		cleaned = "/index.html"
	}

	server.AddVary(w.Header(), "Accept-Encoding")

	// Runtime mutable JSON data (/config.json, /profiles.json, *.json) MUST always come from disk.
	if isRuntimeJSON(cleaned) {
		if !h.serveDiskFile(w, r, cleaned) {
			http.NotFound(w, r)
		}
		return
	}

	// Embed-only UI mode (-embed-ui): serve UI assets directly from RAM (web.FS).
	if h.embedUI {
		if asset, ok := h.assets[cleaned]; ok {
			h.serveEmbedded(w, r, cleaned, asset)
			return
		}
		http.NotFound(w, r)
		return
	}

	// Default mode: disk-override first, then fall back to embedded web.FS in RAM.
	if h.serveDiskFile(w, r, cleaned) {
		return
	}
	if asset, ok := h.assets[cleaned]; ok {
		h.serveEmbedded(w, r, cleaned, asset)
		return
	}
	http.NotFound(w, r)
}

func (h *Static) serveEmbedded(w http.ResponseWriter, r *http.Request, urlPath string, asset *embeddedAsset) {
	hdr := w.Header()
	hdr.Set("ETag", asset.etag)
	hdr.Set("Cache-Control", cacheControlFor(urlPath))
	server.AddVary(hdr, "Accept-Encoding")

	if etagMatch(r.Header.Get("If-None-Match"), asset.etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	hdr.Set("Content-Type", asset.contentType)
	if server.AcceptsGzip(r.Header.Get("Accept-Encoding")) && len(asset.gzipped) > 0 {
		hdr.Set("Content-Encoding", "gzip")
		hdr.Set("Content-Length", strconv.Itoa(len(asset.gzipped)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(asset.gzipped)
		}
		return
	}

	hdr.Set("Content-Length", strconv.Itoa(len(asset.raw)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(asset.raw)
	}
}

func (h *Static) serveDiskFile(w http.ResponseWriter, r *http.Request, urlPath string) bool {
	if h.docRoot == "" {
		return false
	}
	rel := strings.TrimPrefix(urlPath, "/")
	if rel == "" || !fs.ValidPath(rel) {
		return false
	}
	diskPath := filepath.Join(h.docRoot, filepath.FromSlash(rel))

	f, err := os.Open(diskPath)
	if err != nil {
		return false
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return false
	}

	etag := diskETag(info)
	hdr := w.Header()
	hdr.Set("ETag", etag)
	hdr.Set("Cache-Control", cacheControlFor(urlPath))
	server.AddVary(hdr, "Accept-Encoding")

	if etagMatch(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return true
	}

	if ct := contentTypeByExt(urlPath); ct != "" {
		hdr.Set("Content-Type", ct)
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
	return true
}

func isRuntimeJSON(urlPath string) bool {
	return strings.HasSuffix(strings.ToLower(urlPath), ".json")
}

func cacheControlFor(urlPath string) string {
	lower := strings.ToLower(urlPath)
	if lower == "/index.html" || strings.HasSuffix(lower, ".json") {
		return "no-cache"
	}
	if strings.HasPrefix(lower, "/css/") || strings.HasPrefix(lower, "/js/") {
		return "public, max-age=300"
	}
	return "no-cache"
}

func diskETag(info os.FileInfo) string {
	return fmt.Sprintf(`"%x-%x"`, info.Size(), info.ModTime().UnixNano())
}

func etagMatch(ifNoneMatch, etag string) bool {
	if ifNoneMatch == "" || etag == "" {
		return false
	}
	target := stripWeakPrefix(strings.TrimSpace(etag))
	for _, part := range strings.Split(ifNoneMatch, ",") {
		cand := strings.TrimSpace(part)
		if cand == "*" {
			return true
		}
		if stripWeakPrefix(cand) == target {
			return true
		}
	}
	return false
}

func stripWeakPrefix(s string) string {
	if strings.HasPrefix(s, "W/") || strings.HasPrefix(s, "w/") {
		return s[2:]
	}
	return s
}

func contentTypeByExt(urlPath string) string {
	switch strings.ToLower(path.Ext(urlPath)) {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".ico":
		return "image/x-icon"
	case ".png":
		return "image/png"
	case ".txt":
		return "text/plain; charset=utf-8"
	default:
		return mime.TypeByExtension(path.Ext(urlPath))
	}
}

func detectContentType(urlPath string, raw []byte) string {
	if ct := contentTypeByExt(urlPath); ct != "" {
		return ct
	}
	return http.DetectContentType(raw)
}
