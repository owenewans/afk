package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const fakeAPI = `{"acme":{"id":"acme","name":"Acme","models":{}}}`

func TestRefreshFlow(t *testing.T) {
	// use a real provider payload built from the embedded snapshot's converter input shape
	snap, _ := Snapshot()
	if len(snap) == 0 {
		t.Fatal("no snapshot")
	}
	hits, inm := 0, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		inm = r.Header.Get("If-None-Match")
		if inm == `"v1"` {
			w.WriteHeader(304)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		w.Write([]byte(fakeAPI))
	}))
	defer srv.Close()
	cache := filepath.Join(t.TempDir(), "cache", "catalog.json")

	// the fake payload has no models -> nothing usable -> error, no cache written
	if _, err := Refresh(context.Background(), srv.URL, cache, false); err == nil {
		t.Fatal("empty catalog must be an error")
	}
	if _, err := os.Stat(cache); err == nil {
		t.Fatal("failed refresh must not write a cache")
	}

	// seed a cache by hand, then check 304 handling and staleness
	p := snap[0]
	if err := writeCache(cache, cacheFile{ETag: `"v1"`, FetchedAt: time.Now().Add(-48 * time.Hour), Providers: []Provider{p}}); err != nil {
		t.Fatal(err)
	}
	if !Stale(cache, time.Now()) {
		t.Fatal("48h old cache is stale")
	}
	changed, err := Refresh(context.Background(), srv.URL, cache, false)
	if err != nil || changed || inm != `"v1"` {
		t.Fatalf("304: changed=%v err=%v inm=%q", changed, err, inm)
	}
	if Stale(cache, time.Now()) {
		t.Fatal("304 must refresh the timestamp")
	}
	before := hits
	if _, err := Refresh(context.Background(), srv.URL, cache, false); err != nil || hits != before {
		t.Fatal("fresh cache must not hit the network")
	}
}

func TestRefreshOKAndOrder(t *testing.T) {
	snap, _ := Snapshot()
	// a v2 provider body we can convert: take a known good shape via a tiny handwritten one
	body := `{"acme":{"id":"acme","name":"Acme","env":["ACME_KEY"],"models":{"m1":{"id":"m1","name":"M1","type":"chat","capabilities":{"tools":{"Supported":true}},"limit":{"context":1000,"output":100},"api":{"chat-completions":{"base_url":"https://x/v1"}}}}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"e"`)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache", "catalog.json")
	changed, err := Refresh(context.Background(), srv.URL, cache, true)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("200 must report changed")
	}
	c, err := LoadWith(filepath.Join(dir, "none.json"), cache)
	if err != nil || c.Provider("acme") == nil {
		t.Fatalf("cache not used: %v", err)
	}
	// user file wins over cache
	user := filepath.Join(dir, "models.json")
	os.WriteFile(user, []byte(`[{"id":"acme","name":"Mine","models":[]}]`), 0o600)
	if err := c.Reload(user, cache); err != nil || c.Provider("acme").Name != "Mine" {
		t.Fatalf("user override lost: %v", err)
	}
	_ = snap
}

func TestFailureFallsBackToEmbedded(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, "catalog.json")
	os.WriteFile(cache, []byte("{garbage"), 0o600)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	if _, err := Refresh(context.Background(), srv.URL, cache, true); err == nil {
		t.Fatal("500 must error")
	}
	c, err := LoadWith("", cache)
	if err != nil || len(c.Providers()) < 50 {
		t.Fatalf("fallback failed: %v", err)
	}
}
