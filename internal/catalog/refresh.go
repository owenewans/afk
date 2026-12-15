package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// DefaultURL is the models.dev experimental v2 catalog.
const DefaultURL = "https://models.dev/experimental/v2.0/api.json"

// MaxAge is how old the cache may get before the next fetch.
const MaxAge = 24 * time.Hour

type cacheFile struct {
	ETag      string     `json:"etag,omitempty"`
	FetchedAt time.Time  `json:"fetched_at"`
	Providers []Provider `json:"providers"`
}

func readCache(path string) ([]Provider, cacheFile, error) {
	var cf cacheFile
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, cf, err
	}
	if err := json.Unmarshal(b, &cf); err != nil {
		return nil, cf, err
	}
	return cf.Providers, cf, nil
}

func writeCache(path string, cf cacheFile) error {
	b, err := json.Marshal(cf)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".catalog-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Stale reports whether the cache is missing, unreadable or older than MaxAge.
func Stale(cachePath string, now time.Time) bool {
	_, cf, err := readCache(cachePath)
	return err != nil || now.Sub(cf.FetchedAt) >= MaxAge
}

// Refresh fetches the catalog and stores it in cachePath. changed is false on
// 304 or when the cache is fresh enough (unless force). On any error the old
// cache is left untouched.
func Refresh(ctx context.Context, url, cachePath string, force bool) (changed bool, err error) {
	_, old, rerr := readCache(cachePath)
	if !force && rerr == nil && time.Since(old.FetchedAt) < MaxAge {
		return false, nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return false, err
	}
	if rerr == nil && old.ETag != "" && len(old.Providers) > 0 {
		req.Header.Set("If-None-Match", old.ETag)
	}
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotModified:
		old.FetchedAt = time.Now().UTC()
		return false, writeCache(cachePath, old)
	case http.StatusOK:
	default:
		return false, fmt.Errorf("%s: %s", url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return false, err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(body, &all); err != nil {
		return false, err
	}
	var ps []Provider
	for _, raw := range all {
		p, err := Convert(raw)
		if err != nil {
			continue // tolerant: skip what we cannot read
		}
		if len(p.Models) > 0 {
			ps = append(ps, p)
		}
	}
	if len(ps) == 0 {
		return false, fmt.Errorf("%s: no usable providers", url)
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].ID < ps[j].ID })
	err = writeCache(cachePath, cacheFile{ETag: resp.Header.Get("ETag"), FetchedAt: time.Now().UTC(), Providers: ps})
	return err == nil, err
}

// RefreshLoop refreshes when the cache is stale (checked at start and then
// hourly) and calls onChange after new data landed. It returns when ctx ends.
func RefreshLoop(ctx context.Context, url, cachePath string, onChange func(), logf func(string, ...any)) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if Stale(cachePath, time.Now()) {
			changed, err := Refresh(ctx, url, cachePath, false)
			if err != nil && logf != nil {
				logf("catalog refresh: %v", err)
			}
			if changed && onChange != nil {
				onChange()
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
