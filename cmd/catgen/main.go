// catgen refreshes the embedded catalog snapshot from models.dev:
//
//	go tool mage -d build catalog
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"time"

	"github.com/owenewans/afk/internal/catalog"
)

func main() {
	url := flag.String("url", "https://models.dev/experimental/v2.0/api.json", "v2 catalog URL")
	out := flag.String("o", "internal/catalog/data/catalog.json.gz", "output file")
	flag.Parse()

	c := &http.Client{Timeout: 3 * time.Minute}
	resp, err := c.Get(*url)
	if err != nil {
		fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		fatal(fmt.Errorf("%s: %s", *url, resp.Status))
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fatal(err)
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(body, &all); err != nil {
		fatal(err)
	}

	var ps []catalog.Provider
	models := 0
	for _, raw := range all {
		p, err := catalog.Convert(raw)
		if err != nil {
			fatal(err)
		}
		if len(p.Models) > 0 {
			ps = append(ps, p)
			models += len(p.Models)
		}
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].ID < ps[j].ID })

	var buf bytes.Buffer
	if err := catalog.EncodeSnapshot(&buf, ps); err != nil {
		fatal(err)
	}
	if err := os.WriteFile(*out, buf.Bytes(), 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("%d providers, %d models, %d bytes -> %s\n", len(ps), models, buf.Len(), *out)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "catgen:", err)
	os.Exit(1)
}
