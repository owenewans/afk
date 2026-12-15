package catalog

import (
	"encoding/json"
	"sort"

	"github.com/owenewans/afk/internal/llm"
)

// Raw shapes of the models.dev v2 schema. Only what afk needs is decoded;
// unknown fields are ignored, so schema growth does not break parsing.
type rawProvider struct {
	ID     string              `json:"id"`
	Name   string              `json:"name"`
	Doc    string              `json:"doc"`
	Env    []string            `json:"env"`
	Models map[string]rawModel `json:"models"`
}

type rawPrice struct {
	Price float64 `json:"price"`
	Cache struct {
		Read  float64 `json:"read"`
		Write cacheW  `json:"write"`
	} `json:"cache"`
	Overrides []struct {
		When  map[string]json.RawMessage `json:"when"`
		Price float64                    `json:"price"`
		Cache struct {
			Read  float64 `json:"read"`
			Write cacheW  `json:"write"`
		} `json:"cache"`
	} `json:"overrides"`
}

type rawModel struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	RecommendedAPI string `json:"recommended_api"`
	Modalities     struct {
		Input []string `json:"input"`
	} `json:"modalities"`
	Capabilities struct {
		Tools     struct{ Supported bool } `json:"tools"`
		Reasoning struct {
			Supported bool     `json:"supported"`
			Effort    []string `json:"effort"`
		} `json:"reasoning"`
	} `json:"capabilities"`
	Limit struct {
		Context int `json:"context"`
		Output  int `json:"output"`
	} `json:"limit"`
	Cost struct {
		Text struct {
			Input  rawPrice `json:"input"`
			Output rawPrice `json:"output"`
		} `json:"text"`
	} `json:"cost"`
	API map[string]struct {
		BaseURL       string `json:"base_url"`
		Compatibility struct {
			ReasoningField string `json:"reasoning_field"`
			MaxTokensField string `json:"max_tokens_field"`
		} `json:"compatibility"`
	} `json:"api"`
}

// protocols maps models.dev protocol names to afk driver names.
var protocols = map[string]string{
	"messages":         "anthropic-messages",
	"chat-completions": "openai-completions",
	"responses":        "openai-responses",
	"generate-content": "google-generate-content",
}

// Convert turns one raw v2 provider object into a Provider. Only chat models
// that can call tools are kept.
func Convert(raw []byte) (Provider, error) {
	var rp rawProvider
	if err := json.Unmarshal(raw, &rp); err != nil {
		return Provider{}, err
	}
	p := Provider{ID: rp.ID, Name: rp.Name, Doc: rp.Doc, Env: rp.Env}

	ids := make([]string, 0, len(rp.Models))
	for id := range rp.Models {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		m := rp.Models[id]
		if m.Type != "chat" || !m.Capabilities.Tools.Supported {
			continue
		}
		e := Entry{
			ID: m.ID, Name: m.Name, Window: m.Limit.Context, MaxOutput: m.Limit.Output,
			Reasoning: m.Capabilities.Reasoning.Supported, Efforts: m.Capabilities.Reasoning.Effort,
			Rec: protocols[m.RecommendedAPI],
		}
		for _, in := range m.Modalities.Input {
			if len(in) >= 5 && in[:5] == "image" {
				e.Image = true
			}
		}
		e.Price = price(m)
		for proto, drv := range protocols {
			a, ok := m.API[proto]
			if !ok || a.BaseURL == "" {
				continue
			}
			e.Endpoints = append(e.Endpoints, Endpoint{API: drv, BaseURL: a.BaseURL, Compat: llm.Compat{
				MaxTokensField: a.Compatibility.MaxTokensField, ReasoningField: a.Compatibility.ReasoningField,
			}})
		}
		if len(e.Endpoints) == 0 {
			continue
		}
		sort.Slice(e.Endpoints, func(i, j int) bool { return e.Endpoints[i].API < e.Endpoints[j].API })
		p.Models = append(p.Models, e)
	}
	return p, nil
}

// cacheW is a cache-write price: a plain number, or one number per TTL.
type cacheW map[string]float64

func (w *cacheW) UnmarshalJSON(b []byte) error {
	var n float64
	if err := json.Unmarshal(b, &n); err == nil {
		*w = cacheW{"": n}
		return nil
	}
	var m map[string]float64
	if err := json.Unmarshal(b, &m); err != nil {
		*w = nil // an unknown shape costs us the cache-write price, nothing else
		return nil
	}
	*w = m
	return nil
}

func cacheWrite(w cacheW) float64 {
	if v, ok := w["5m"]; ok {
		return v
	}
	first := true
	var lo float64
	for _, v := range w {
		if first || v < lo {
			lo, first = v, false
		}
	}
	return lo
}

func price(m rawModel) llm.Price {
	in, out := m.Cost.Text.Input, m.Cost.Text.Output
	p := llm.Price{Input: in.Price, Output: out.Price, CacheRead: in.Cache.Read, CacheWrite: cacheWrite(in.Cache.Write)}
	// context tiers: only overrides conditioned purely on context size
	for _, o := range in.Overrides {
		var gt struct{ Gt int }
		if len(o.When) != 1 || json.Unmarshal(o.When["context"], &gt) != nil || gt.Gt == 0 {
			continue
		}
		t := llm.Tier{Above: gt.Gt, Input: o.Price, Output: out.Price, CacheRead: o.Cache.Read, CacheWrite: cacheWrite(o.Cache.Write)}
		for _, oo := range out.Overrides {
			var g2 struct{ Gt int }
			if len(oo.When) == 1 && json.Unmarshal(oo.When["context"], &g2) == nil && g2.Gt == gt.Gt {
				t.Output = oo.Price
			}
		}
		p.Tiers = append(p.Tiers, t)
	}
	return p
}
