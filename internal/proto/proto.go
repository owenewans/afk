// Package proto holds the types the client and afkd exchange.
package proto

import (
	"sort"

	"github.com/owenewans/afk/internal/agent"
	"github.com/owenewans/afk/internal/llm"
)

// Methods
const (
	MPing          = "ping"
	MSessionList   = "session.list"
	MSessionNew    = "session.new"
	MSessionAttach = "session.attach"
	MSessionDetach = "session.detach"
	MSend          = "session.send"
	MInterrupt     = "session.interrupt"
	MCompact       = "session.compact"
	MRename        = "session.rename"
	MRegen         = "session.regen"
	MPin           = "session.pin"
	MSeen          = "session.seen"
	MSetModel      = "session.model"
	MSetThinking   = "session.thinking"
	MImage         = "session.image" // ImageParams -> ImageResult: a picture an answer shows
	MFilePut       = "file.put"      // FilePutParams -> FilePutResult: store a file to attach
	MModels        = "catalog.models"
	MAuthList      = "auth.list"
	MUsage         = "usage" // []UsageInfo: limits of every signed-in provider that reports them
	MAuthSet       = "auth.set"
	MAuthDelete    = "auth.delete"
	MConfig        = "config.get"
	MConfigSet     = "config.set"        // ConfigSetParams: remember theme, model or thinking
	MOAuthStart    = "auth.oauth.start"  // begin a subscription sign-in
	MOAuthCancel   = "auth.oauth.cancel" // abandon it
	MPhoneGet      = "phone.get"         // phone.State: is pairing on, and its code
	MPhoneSet      = "phone.set"         // PhoneSetParams: open or close the pairing port
)

// Notifications from the daemon
const (
	NEvent   = "event"           // EventNote
	NChanged = "session.changed" // SessionInfo
	NOAuth   = "auth.oauth.done" // OAuthDone: a sign-in finished or failed
)

// PinParams pins a session to the top of the list, or lets it go.
type PinParams struct {
	ID     string `json:"id"`
	Pinned bool   `json:"pinned"`
}

type SessionInfo struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Icon     string      `json:"icon"` // an icon key, see the client
	Workdir  string      `json:"workdir,omitempty"`
	Running  bool        `json:"running"`
	Naming   bool        `json:"naming"` // a name is being generated
	Pinned   bool        `json:"pinned,omitempty"`
	Unseen   bool        `json:"unseen,omitempty"`
	Updated  int64       `json:"updated"` // unix seconds
	Provider string      `json:"provider"`
	Model    string      `json:"model"`
	Thinking string      `json:"thinking"`
	Meter    agent.Meter `json:"meter"`
}

// PingResult tells a client which build is serving and whether any session
// is running, so an outdated idle daemon can be replaced.
type PingResult struct {
	Build string `json:"build"`
	Busy  bool   `json:"busy"`
}

type NewParams struct {
	Workdir  string `json:"workdir,omitempty"`
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	// Plain: a one-off question with no tools (nothing runs on the machine), kept out of the session list
	Plain bool `json:"plain,omitempty"`
}

type IDParams struct {
	ID string `json:"id"`
}

type ImageParams struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

type ImageResult struct {
	Mime string `json:"mime"`
	Data []byte `json:"data"`
}

type SendParams struct {
	ID    string   `json:"id"`
	Text  string   `json:"text"`
	Files []string `json:"files,omitempty"` // paths, as file.put returned them
}

type FilePutParams struct {
	Name string `json:"name,omitempty"` // first chunk
	Path string `json:"path,omitempty"` // following chunks
	Data []byte `json:"data"`
}

type FilePutResult struct {
	Path string `json:"path"`
}

type CompactParams struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
	Keep    int    `json:"keep"`
}

type RenameParams struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
}

type ModelParams struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type ThinkingParams struct {
	ID    string `json:"id"`
	Level string `json:"level"`
}

type AttachResult struct {
	Info     SessionInfo   `json:"info"`
	Messages []llm.Message `json:"messages"`
}

type EventNote struct {
	Session string      `json:"session"`
	Event   agent.Event `json:"event"`
}

type ModelInfo struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Window    int       `json:"window"`
	Reasoning bool      `json:"reasoning"`
	Efforts   []string  `json:"efforts,omitempty"`
	Price     llm.Price `json:"price"`
}

type ProviderModels struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Models []ModelInfo `json:"models"`
}

type AuthProvider struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Env     []string `json:"env"`
	Has     bool     `json:"has"`    // a usable credential exists
	Stored  bool     `json:"stored"` // ...saved by afk (not just an env var)
	Popular bool     `json:"popular"`
	Account bool     `json:"account"` // a subscription sign-in (ID is the login id)
}

// UsageWindow is one limit of a provider: how much of it is used and when it
// resets. UsedPct is -1 when only absolute numbers are known.
type UsageWindow struct {
	Label   string  `json:"label"` // "5h", "week", "month", "credits", a model...
	UsedPct float64 `json:"used_pct"`
	Used    float64 `json:"used,omitempty"`
	Limit   float64 `json:"limit,omitempty"`
	Unit    string  `json:"unit,omitempty"`   // "$", "requests", ...
	Resets  int64   `json:"resets,omitempty"` // unix seconds, 0 = unknown
}

type UsageInfo struct {
	Provider string        `json:"provider"` // credential id in auth.json
	Name     string        `json:"name"`
	Plan     string        `json:"plan,omitempty"`
	Windows  []UsageWindow `json:"windows,omitempty"`
	Error    string        `json:"error,omitempty"`
}

type ConfigSetParams struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type PhoneSetParams struct {
	On bool `json:"on"`
}

type AuthSetParams struct {
	Provider string `json:"provider"`
	Key      string `json:"key"`
}

type ProviderParams struct {
	Provider string `json:"provider"`
}

// OAuthStartResult tells the client what to show: open URL (and enter Code
// for device flows). The daemon finishes the login by itself and sends NOAuth.
type OAuthStartResult struct {
	URL  string `json:"url"`
	Code string `json:"code,omitempty"`
}

type OAuthDone struct {
	Provider string `json:"provider"` // login id
	Error    string `json:"error,omitempty"`
}

// SortSessions puts the list in the order every client shows: sessions at
// work first, then the pinned ones, then the rest; the latest first in each.
func SortSessions(s []SessionInfo) {
	rank := func(i SessionInfo) int {
		switch {
		case i.Running:
			return 0
		case i.Pinned:
			return 1
		}
		return 2
	}
	sort.SliceStable(s, func(i, j int) bool {
		if a, b := rank(s[i]), rank(s[j]); a != b {
			return a < b
		}
		return s[i].Updated > s[j].Updated
	})
}
