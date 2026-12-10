package shell

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"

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

// staticHandler is the asset file server shared by StaticHandler.
func staticHandler() http.Handler {
	sub, err := fs.Sub(assets.StaticFS, "static")
	if err != nil {
		panic("shell: failed to sub static FS: " + err.Error())
	}
	fsHandler := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", cacheControlFor(r.URL.Path, r.URL.Query().Get("v")))
		fsHandler.ServeHTTP(w, r)
	})
}
