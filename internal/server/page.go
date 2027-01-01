package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

const (
	pageFile       = "index.html"
	assetsFolder   = "assets"
	assetsAddress  = "/assets"
	nonceInThePage = "JAMJAR_STYLE_NONCE"

	keepForAYear = "public, max-age=31536000, immutable"
	neverKeep    = "no-store"
)

var assetTypes = map[string]string{
	".js":    "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".woff2": "font/woff2",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".webp":  "image/webp",
}

type nonceKey struct{}

type page struct {
	html   []byte
	assets map[string][]byte
}

func readPage(files fs.FS) (*page, error) {
	if files == nil {
		return nil, fmt.Errorf("the page is missing: no %s was built in", pageFile)
	}
	html, err := fs.ReadFile(files, pageFile)
	if err != nil {
		return nil, fmt.Errorf("the page is missing: %w", err)
	}
	read := &page{html: html, assets: map[string][]byte{}}
	entries, err := fs.ReadDir(files, assetsFolder)
	if err != nil {
		return read, nil
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return nil, fmt.Errorf("the page's %s folder holds a folder, %s, and only files are served", assetsFolder, entry.Name())
		}
		if _, known := assetTypes[path.Ext(entry.Name())]; !known {
			return nil, fmt.Errorf("the page's file %s is of a kind JamJar does not serve", entry.Name())
		}
		content, err := fs.ReadFile(files, path.Join(assetsFolder, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read the page's file %s: %w", entry.Name(), err)
		}
		read.assets[entry.Name()] = content
	}
	return read, nil
}

func (p *page) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path == assetsAddress {
		http.NotFound(w, r)
		return
	}
	if name, underAssets := strings.CutPrefix(r.URL.Path, assetsAddress+"/"); underAssets {
		content, found := p.assets[name]
		if !found {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", assetTypes[path.Ext(name)])
		w.Header().Set("Cache-Control", keepForAYear)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
		return
	}
	nonce, _ := r.Context().Value(nonceKey{}).(string)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", neverKeep)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(bytes.ReplaceAll(p.html, []byte(nonceInThePage), []byte(nonce))))
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nonce := rand.Text()
		headers := w.Header()
		headers.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'nonce-"+nonce+"'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		headers.Set("X-Content-Type-Options", "nosniff")
		headers.Set("Referrer-Policy", "no-referrer")
		headers.Set("Cross-Origin-Opener-Policy", "same-origin")
		headers.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), nonceKey{}, nonce)))
	})
}
