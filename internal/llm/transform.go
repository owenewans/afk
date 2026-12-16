package llm

import (
	"regexp"
	"strings"
)

var badIDChars = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

func normalizeID(id string, max int) string {
	id = badIDChars.ReplaceAllString(id, "_")
	if id == "" {
		id = "call"
	}
	if len(id) > max {
		id = id[:max]
	}
	return id
}

func sameModel(o Origin, m Model) bool {
	return o.API == m.API && o.Provider == m.Provider && o.Model == m.ID
}

// Transform prepares a history for a model that may differ from the one
// that wrote it:
//   - failed or aborted assistant turns are dropped;
//   - thinking is replayed only to the model that produced it;
//   - tool call ids are rewritten to what the target accepts (maxID chars);
//   - tool calls left without a result get a synthetic error result, and
//     results without a call are dropped.
func Transform(msgs []Message, target Model, maxID int) []Message {
	ids := map[string]string{}
	remap := func(id string) string {
		if v, ok := ids[id]; ok {
			return v
		}
		n := normalizeID(id, maxID)
		for used(ids, n) {
			n = normalizeID(n+"x", maxID)
		}
		ids[id] = n
		return n
	}

	var out []Message
	pending := map[string]bool{} // calls awaiting a result, in order
	var order []string
	flush := func() {
		for _, id := range order {
			if pending[id] {
				out = append(out, ToolResult(id, "No result provided", true))
			}
		}
		pending, order = map[string]bool{}, nil
	}

	for _, m := range msgs {
		switch m.Role {
		case User:
			flush()
			out = append(out, withFiles(m, target.Image))
		case Assistant:
			flush()
			if m.Stop == StopError || m.Stop == StopAborted {
				continue
			}
			same := sameModel(m.Origin, target)
			nm := m
			nm.Parts = nil
			for _, p := range m.Parts {
				switch p.Kind {
				case Thinking:
					if same && (p.Signature != "" || p.Redacted) {
						nm.Parts = append(nm.Parts, p)
					}
				case ToolCall:
					p.ID = remap(p.ID)
					pending[p.ID] = true
					order = append(order, p.ID)
					nm.Parts = append(nm.Parts, p)
				default:
					if strings.TrimSpace(p.Text) != "" {
						nm.Parts = append(nm.Parts, p)
					}
				}
			}
			if len(nm.Parts) > 0 {
				out = append(out, nm)
			}
		case Tool:
			id := remap(m.ToolCallID)
			if !pending[id] {
				continue
			}
			delete(pending, id)
			m.ToolCallID = id
			out = append(out, m)
		}
	}
	flush()
	return out
}

func used(m map[string]string, v string) bool {
	for _, x := range m {
		if x == v {
			return true
		}
	}
	return false
}
