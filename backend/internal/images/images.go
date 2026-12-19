// @file images.go
// @description GET /images/{size}/{file}: TMDB posters, backdrops, stills and logos, fetched once from image.tmdb.org and served from DATA_DIR/images afterwards. Clients never call TMDB themselves, so nothing about what the household browses reaches it from their devices.
// Used by: internal/server (route), internal/library (prefetch after adding a title).
//
// The route is public: an <img> cannot send a Bearer token, and the pictures are TMDB's public artwork. It cannot be
// used to fetch anything else: the size is one of TMDB's, the file name is TMDB's shape, the host is fixed.
package images

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// Sizes TMDB serves that Reel uses.
var Sizes = map[string]bool{"w92": true, "w154": true, "w185": true, "w300": true, "w342": true, "w500": true, "w780": true, "w1280": true, "original": true}

var fileName = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}\.(jpg|jpeg|png|svg|webp)$`)

// maxImage caps one picture (an "original" backdrop is a few MB).
const maxImage = 12 << 20

// Cache fetches and keeps TMDB pictures.
type Cache struct {
	Dir  string // DATA_DIR/images
	Base string // default https://image.tmdb.org/t/p
	HTTP *http.Client

	mu       sync.Mutex
	inflight map[string]*sync.WaitGroup
}

// New returns a cache in dir.
func New(dir string) *Cache {
	return &Cache{Dir: dir, Base: "https://image.tmdb.org/t/p", HTTP: &http.Client{Timeout: 30 * time.Second}, inflight: map[string]*sync.WaitGroup{}}
}

// Valid reports whether size and file are a picture this cache serves.
func Valid(size, file string) bool { return Sizes[size] && fileName.MatchString(file) }

// Path is where a picture lives on disk.
func (c *Cache) Path(size, file string) string { return filepath.Join(c.Dir, size, file) }

// Ensure fetches a picture unless it is on disk already, and returns its path. Concurrent calls for the same picture
// share one fetch.
func (c *Cache) Ensure(ctx context.Context, size, file string) (string, error) {
	if !Valid(size, file) {
		return "", fmt.Errorf("not a TMDB picture: %s/%s", size, file)
	}
	path := c.Path(size, file)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	key := size + "/" + file
	c.mu.Lock()
	if wg, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		wg.Wait()
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
		return "", fmt.Errorf("fetch %s failed", key)
	}
	wg := &sync.WaitGroup{}
	wg.Add(1)
	c.inflight[key] = wg
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.inflight, key)
		c.mu.Unlock()
		wg.Done()
	}()
	if err := c.fetch(ctx, size, file, path); err != nil {
		return "", err
	}
	return path, nil
}

func (c *Cache) fetch(ctx context.Context, size, file, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.Base, "/")+"/"+size+"/"+file, nil)
	if err != nil {
		return err
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("fetch picture: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch picture: TMDB answered %d", res.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".dl-*")
	if err != nil {
		return err
	}
	n, err := io.Copy(tmp, io.LimitReader(res.Body, maxImage+1))
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil && n > maxImage {
		err = fmt.Errorf("picture larger than %d bytes", maxImage)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("save picture: %w", err)
	}
	return os.Rename(tmp.Name(), path)
}

// Prefetch fetches pictures in the background, ignoring failures (the route fetches again on demand).
func (c *Cache) Prefetch(pairs ...[2]string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		for _, p := range pairs {
			if p[1] == "" {
				continue
			}
			_, _ = c.Ensure(ctx, p[0], strings.TrimPrefix(p[1], "/"))
		}
	}()
}

// Register adds GET /images/{size}/{file}.
func (c *Cache) Register(r *router.Router[*core.RequestEvent]) {
	r.GET("/images/{size}/{file}", func(e *core.RequestEvent) error {
		size, file := e.Request.PathValue("size"), e.Request.PathValue("file")
		if !Valid(size, file) {
			return e.NotFoundError("", nil)
		}
		path, err := c.Ensure(e.Request.Context(), size, file)
		if err != nil {
			e.App.Logger().Debug("picture unavailable", "size", size, "file", file, "error", err)
			return e.NotFoundError("", nil)
		}
		e.Response.Header().Set("Cache-Control", "public, max-age=2592000, immutable")
		e.Response.Header().Set("Access-Control-Allow-Origin", "*")
		http.ServeFile(e.Response, e.Request, path)
		return nil
	})
}

// Size returns the bytes the cache holds and the number of pictures.
func (c *Cache) Size() (bytes int64, count int) {
	_ = filepath.WalkDir(c.Dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			bytes += info.Size()
			count++
		}
		return nil
	})
	return bytes, count
}
