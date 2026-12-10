package shell

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anatolykoptev/go-panel/shell/internal/assets"
)

// hashLen is the number of hex digits of the content fingerprint in ?v=.
const hashLen = 12

var (
	hashOnce sync.Once
	hashes   map[string]string // embedded name -> first hashLen hex of sha256(bytes)
)

// assetHashes fingerprints every embedded static file once.
func assetHashes() map[string]string {
	hashOnce.Do(func() {
		hashes = map[string]string{}
		sub, err := fs.Sub(assets.StaticFS, "static")
		if err != nil {
			panic("shell: failed to sub static FS: " + err.Error())
		}
		err = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := fs.ReadFile(sub, p)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(b)
			hashes[p] = hex.EncodeToString(sum[:])[:hashLen]
			return nil
		})
		if err != nil {
			panic("shell: failed to hash static assets: " + err.Error())
		}
	})
	return hashes
}

// AssetURL returns base+"/"+name+"?v="+the first 12 hex digits of sha256 of the
// embedded bytes, so a changed asset gets a new URL and StaticHandler can serve
// the hashed URL as immutable. An unknown name returns base+"/"+name with no
// version; an empty base means the default mount "/admin/static". The bare path
// stays routable, so a consumer that hard-codes the old URL keeps working.
func AssetURL(base, name string) string {
	if base == "" || !safeStaticBase.MatchString(base) {
		base = defaultStaticBase // same fallback as the skin fonts (skin_fonts.go)
	}
	u := base + "/" + name
	if h, ok := assetHashes()[name]; ok {
		u += "?v=" + h
	}
	return u
}

// immutableCache is the Cache-Control of a content-hashed asset URL.
const immutableCache = "public, max-age=31536000, immutable"

// shortCache is the Cache-Control of an unversioned asset URL.
const shortCache = "public, max-age=86400"

// cacheControlFor picks the Cache-Control for a request path and its ?v= value:
// immutable only when v equals the current hash of that exact file, so a stale
// or forged version never pins old bytes in a cache for a year.
func cacheControlFor(urlPath, v string) string {
	name := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	if h, ok := assetHashes()[name]; ok && v != "" && v == h {
		return immutableCache
	}
	return shortCache
}

// compressible reports whether an embedded file is text worth gzipping. Fonts and
// images are already compressed: gzip would spend CPU and could grow them.
func compressible(name string) bool {
	switch path.Ext(name) {
	case ".css", ".js", ".mjs", ".svg", ".json", ".html", ".txt", ".md", ".map", ".xml":
		return true
	}
	return false
}

// gzipped holds, per embedded name, the gzip bytes of a compressible file. It is
// built once, at first use: the assets are immutable for the life of the binary.
var (
	gzipOnce sync.Once
	gzipped  map[string][]byte
)

func gzippedAssets() map[string][]byte {
	gzipOnce.Do(func() {
		gzipped = map[string][]byte{}
		sub, err := fs.Sub(assets.StaticFS, "static")
		if err != nil {
			panic("shell: failed to sub static FS: " + err.Error())
		}
		err = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !compressible(p) {
				return err
			}
			raw, err := fs.ReadFile(sub, p)
			if err != nil {
				return err
			}
			var buf bytes.Buffer
			zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			if _, err := zw.Write(raw); err != nil {
				return err
			}
			if err := zw.Close(); err != nil {
				return err
			}
			gzipped[p] = buf.Bytes()
			return nil
		})
		if err != nil {
			panic("shell: failed to gzip static assets: " + err.Error())
		}
	})
	return gzipped
}

// acceptsGzip reports whether the Accept-Encoding header allows gzip (q > 0).
func acceptsGzip(h string) bool {
	for _, part := range strings.Split(h, ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			continue
		}
		if _, q, ok := strings.Cut(strings.ReplaceAll(params, " ", ""), "q="); ok {
			if f, err := strconv.ParseFloat(q, 64); err == nil && f <= 0 {
				return false
			}
		}
		return true
	}
	return false
}

// staticHandler serves the embedded assets with Cache-Control, a strong ETag per
// representation (If-None-Match gets a 304), and a precomputed gzip body for text
// files when the client accepts it. Anything that is not a known file (a missing
// name, a directory, a traversal) falls through to http.FileServer, which keeps
// the answers it always gave.
func staticHandler() http.Handler {
	sub, err := fs.Sub(assets.StaticFS, "static")
	if err != nil {
		panic("shell: failed to sub static FS: " + err.Error())
	}
	fsHandler := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", cacheControlFor(r.URL.Path, r.URL.Query().Get("v")))
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			fsHandler.ServeHTTP(w, r)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		hash, known := assetHashes()[name]
		if !known {
			fsHandler.ServeHTTP(w, r)
			return
		}
		ctype := mime.TypeByExtension(path.Ext(name))
		if ctype != "" {
			w.Header().Set("Content-Type", ctype)
		}
		if compressible(name) {
			w.Header().Add("Vary", "Accept-Encoding")
			if gz, ok := gzippedAssets()[name]; ok && acceptsGzip(r.Header.Get("Accept-Encoding")) {
				w.Header().Set("Content-Encoding", "gzip")
				w.Header().Set("ETag", `"`+hash+`-gzip"`)
				http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(gz))
				return
			}
		}
		f, err := sub.Open(name)
		if err != nil {
			fsHandler.ServeHTTP(w, r)
			return
		}
		defer f.Close()
		rs, ok := f.(io.ReadSeeker)
		if !ok {
			fsHandler.ServeHTTP(w, r)
			return
		}
		w.Header().Set("ETag", `"`+hash+`"`)
		http.ServeContent(w, r, name, time.Time{}, rs)
	})
}
