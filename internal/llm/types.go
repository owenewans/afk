// Package llm is afk's provider layer: one message model, one streaming
// protocol, and a few wire-protocol drivers over plain net/http.
package llm

import (
	"context"
	"encoding/json"
	"iter"
	"time"
)

type Role string

const (
	User      Role = "user"
	Assistant Role = "assistant"
	Tool      Role = "tool" // a tool result
)

type PartKind string

const (
	Text     PartKind = "text"
	Thinking PartKind = "thinking"
	ToolCall PartKind = "tool_call"
	File     PartKind = "file"  // an attachment of a user message; Text is its path
	Image    PartKind = "image" // only in requests: a picture loaded for the model
)

// Part is one block of a message.
type Part struct {
	Kind PartKind `json:"kind"`
	Text string   `json:"text,omitempty"`

	// Thinking: Signature is opaque, replayed byte for byte and only to the
	// model that produced it.
	Signature string `json:"signature,omitempty"`
	Redacted  bool   `json:"redacted,omitempty"`

	// ToolCall
	ID   string          `json:"id,omitempty"`
	Name string          `json:"name,omitempty"`
	Args json.RawMessage `json:"args,omitempty"`

	// Image
	Mime string `json:"-"`
	Data string `json:"-"` // base64
}

type Stop string

const (
	StopEnd     Stop = "end"
	StopTool    Stop = "tool"
	StopLength  Stop = "length"
	StopError   Stop = "error"
	StopAborted Stop = "aborted"
)

// Origin says which model wrote an assistant message; needed to decide what
// may be replayed to another model.
type Origin struct {
	API      string `json:"api,omitempty"`
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
}

type Message struct {
	Role  Role   `json:"role"`
	Parts []Part `json:"parts,omitempty"`

	// Tool results
	ToolCallID string `json:"tool_call_id,omitempty"`
	IsError    bool   `json:"is_error,omitempty"`

	// Assistant only
	Origin Origin  `json:"origin,omitempty"`
	Usage  Usage   `json:"usage,omitempty"`
	Cost   float64 `json:"cost,omitempty"` // USD, priced when the message arrived
	Stop   Stop    `json:"stop,omitempty"`
	Err    string  `json:"err,omitempty"`

	At time.Time `json:"at,omitempty"`
}

func UserText(s string) Message {
	return Message{Role: User, Parts: []Part{{Kind: Text, Text: s}}, At: time.Now()}
}

func ToolResult(id, text string, isErr bool) Message {
	return Message{Role: Tool, ToolCallID: id, IsError: isErr, Parts: []Part{{Kind: Text, Text: text}}, At: time.Now()}
}

// Text joins the text parts.
func (m Message) Text() string {
	var s string
	for _, p := range m.Parts {
		if p.Kind == Text {
			s += p.Text
		}
	}
	return s
}

func (m Message) ToolCalls() []Part {
	var out []Part
	for _, p := range m.Parts {
		if p.Kind == ToolCall {
			out = append(out, p)
		}
	}
	return out
}

// Usage counts tokens. Reasoning is a subset of Output.
type Usage struct {
	Input      int `json:"input,omitempty"`
	Output     int `json:"output,omitempty"`
	CacheRead  int `json:"cache_read,omitempty"`
	CacheWrite int `json:"cache_write,omitempty"`
	Reasoning  int `json:"reasoning,omitempty"`
}

// Context is everything the model reads for this call.
func (u Usage) Context() int { return u.Input + u.CacheRead + u.CacheWrite }

func (u *Usage) Add(o Usage) {
	u.Input += o.Input
	u.Output += o.Output
	u.CacheRead += o.CacheRead
	u.CacheWrite += o.CacheWrite
	u.Reasoning += o.Reasoning
}

// Price is USD per million tokens. Tiers raise the price once the context a
// call reads passes a threshold; the highest matching tier applies.
type Price struct {
	Input      float64 `json:"in,omitempty"`
	Output     float64 `json:"out,omitempty"`
	CacheRead  float64 `json:"cr,omitempty"`
	CacheWrite float64 `json:"cw,omitempty"`
	Tiers      []Tier  `json:"tiers,omitempty"`
}

type Tier struct {
	Above      int     `json:"above"`
	Input      float64 `json:"in,omitempty"`
	Output     float64 `json:"out,omitempty"`
	CacheRead  float64 `json:"cr,omitempty"`
	CacheWrite float64 `json:"cw,omitempty"`
}

func (p Price) Cost(u Usage) float64 {
	q := p
	best := -1
	for _, t := range p.Tiers {
		if u.Context() > t.Above && t.Above > best {
			best = t.Above
			q = Price{Input: t.Input, Output: t.Output, CacheRead: t.CacheRead, CacheWrite: t.CacheWrite}
		}
	}
	return (float64(u.Input)*q.Input + float64(u.Output)*q.Output +
		float64(u.CacheRead)*q.CacheRead + float64(u.CacheWrite)*q.CacheWrite) / 1e6
}

type Level string

const (
	LevelOff     Level = "off"
	LevelMinimal Level = "minimal"
	LevelLow     Level = "low"
	LevelMedium  Level = "medium"
	LevelHigh    Level = "high"
	LevelXHigh   Level = "xhigh"
	LevelMax     Level = "max" // CLIProxyAPI models.json thinking levels reach "max"
)

// Compat holds the per-model quirks of an otherwise standard wire protocol.
type Compat struct {
	MaxTokensField string `json:"max_tokens_field,omitempty"` // "max_tokens" | "max_completion_tokens"
	ReasoningField string `json:"reasoning_field,omitempty"`  // "reasoning_content" | "reasoning"
	DeveloperRole  bool   `json:"developer_role,omitempty"`
	NoStreamUsage  bool   `json:"no_stream_usage,omitempty"`
	// LevelSuffix: the upstream id is "<id>-<thinking level>" (Antigravity
	// groups such as gemini-4-neon-low/-high/-xhigh), so one model is shown
	// and the thinking level picks the variant.
	LevelSuffix bool `json:"level_suffix,omitempty"`
}

// Model is one callable model on one endpoint.
type Model struct {
	ID        string            `json:"id"`
	Provider  string            `json:"provider"`
	API       string            `json:"api"` // driver name, see Drivers
	BaseURL   string            `json:"base_url"`
	Window    int               `json:"window"`
	MaxOutput int               `json:"max_output"`
	Reasoning bool              `json:"reasoning"`
	Image     bool              `json:"image,omitempty"`   // takes pictures as input
	Efforts   []string          `json:"efforts,omitempty"` // thinking levels the model takes; empty = budget
	Price     Price             `json:"price"`
	Compat    Compat            `json:"compat,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
}

func (m Model) Origin() Origin { return Origin{API: m.API, Provider: m.Provider, Model: m.ID} }

type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
}

type Request struct {
	System    string
	Messages  []Message
	Tools     []ToolSpec
	MaxTokens int // 0 = model default
	Thinking  Level
	SessionID string
}

// Auth is how a request is authenticated; the driver decides where it goes.
type Auth struct {
	APIKey  string // x-api-key / Bearer API key
	Bearer  string // OAuth access token
	BaseURL string // endpoint the login says to use (e.g. Copilot's), overrides the model's
	Header  map[string]string
	Extra   map[string]string // credential extras, e.g. the Cloud Code project
}

type EventType string

const (
	EvStart         EventType = "start"
	EvTextDelta     EventType = "text_delta"
	EvThinkingDelta EventType = "thinking_delta"
	EvToolStart     EventType = "tool_start" // Part.Name is known
	EvDone          EventType = "done"       // Message is final
	EvError         EventType = "error"      // Message is final (Stop=error|aborted)
)

// Event is one step of a response stream. The stream always ends with
// exactly one EvDone or EvError carrying the complete assistant message,
// so a failure never loses what already arrived.
type Event struct {
	Type    EventType
	Delta   string
	Part    Part
	Message *Message
}

// Driver speaks one wire protocol.
type Driver interface {
	Stream(ctx context.Context, m Model, auth Auth, r Request) iter.Seq[Event]
}
