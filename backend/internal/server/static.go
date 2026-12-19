// @file static.go
// @description Serves the built app (FRONTEND_DIR) with an index.html fallback for app routes: unknown /v1/, /api/, /stream/, /images/ and /health paths are a JSON 404 and never the app.
// Used by: server.Setup (the /{path...} catch-all) and isPagePath. The serving itself is Frameer's go/static: kitstatic.Fallback over kitstatic.BuildFS. PocketBase's own routes (/api/..., /_/...) and the app's are more specific and win; the catch-all takes any method (the /v1 group is Any, so a GET-only catch-all would conflict with it) and gives only reads the app.
//
// Cache policy: Vite's content-hashed /assets/ are immutable; everything else (index.html, sw.js, manifest.json, icons)
// is revalidated on every load so a release reaches the service worker at once. A missing file with an extension is a
// 404, not index.html, so a stale script URL fails loudly. With no build present only the API is served.
package server

// apiPrefixes are the paths that answer JSON 404 instead of falling back to the app. The
// catch-all in server.go and isPagePath in middleware.go use them.
var apiPrefixes = []string{"/v1/", "/api/", "/stream/", "/images/"}
