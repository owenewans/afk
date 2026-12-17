// Package acp implements an Agent Client Protocol (ACP v1) server over stdio
// so editors such as Zed can talk to afkd sessions directly.
package acp

import "encoding/json"

const protocolVersion = 1

// JSON-RPC 2.0 and ACP v1 error codes.
const (
	codeParseError       = -32700
	codeInvalidRequest   = -32600
	codeMethodNotFound   = -32601
	codeInvalidParams    = -32602
	codeInternalError    = -32603
	codeRequestCancelled = -32800
	codeAuthRequired     = -32000
	codeNotFound         = -32002
)

// ---- JSON-RPC 2.0 envelope -------------------------------------------------

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *rpcError) Error() string { return e.Message }

// ---- initialize ------------------------------------------------------------

type InitializeRequest struct {
	ProtocolVersion    uint16             `json:"protocolVersion"`
	ClientCapabilities ClientCapabilities `json:"clientCapabilities"`
	ClientInfo         *Implementation    `json:"clientInfo,omitempty"`
}

type ClientCapabilities struct {
	Session *ClientSessionCapabilities `json:"session,omitempty"`
}

type ClientSessionCapabilities struct {
	Notices json.RawMessage `json:"notices,omitempty"`
}

type InitializeResponse struct {
	ProtocolVersion   uint16            `json:"protocolVersion"`
	AgentCapabilities AgentCapabilities `json:"agentCapabilities"`
	AuthMethods       []any             `json:"authMethods"`
	AgentInfo         *Implementation   `json:"agentInfo,omitempty"`
}

type Implementation struct {
	Name    string `json:"name"`
	Title   string `json:"title,omitempty"`
	Version string `json:"version"`
}

type AgentCapabilities struct {
	LoadSession         bool                `json:"loadSession"`
	PromptCapabilities  PromptCapabilities  `json:"promptCapabilities"`
	McpCapabilities     McpCapabilities     `json:"mcpCapabilities"`
	SessionCapabilities SessionCapabilities `json:"sessionCapabilities"`
}

type PromptCapabilities struct {
	Image           bool `json:"image"`
	Audio           bool `json:"audio"`
	EmbeddedContext bool `json:"embeddedContext"`
}

type McpCapabilities struct {
	HTTP bool `json:"http"`
	SSE  bool `json:"sse"`
}

type EmptyCap struct{}

type SessionCapabilities struct {
	List    *EmptyCap `json:"list,omitempty"`
	Options *EmptyCap `json:"options,omitempty"`
	Title   *EmptyCap `json:"title,omitempty"`
	Resume  *EmptyCap `json:"resume,omitempty"`
	Close   *EmptyCap `json:"close,omitempty"`
}

// ---- config options --------------------------------------------------------

type InitialConfigOption struct {
	ConfigID string          `json:"configId"`
	Type     string          `json:"type,omitempty"`
	Value    json.RawMessage `json:"value"`
}

type ConfigOption struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	Category     string `json:"category,omitempty"`
	Type         string `json:"type"` // "select" | "boolean"
	CurrentValue any    `json:"currentValue"`
	Options      any    `json:"options,omitempty"` // []ConfigSelectOption | []ConfigSelectGroup
}

type ConfigSelectOption struct {
	Value       string `json:"value"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type ConfigSelectGroup struct {
	Group   string               `json:"group"`
	Name    string               `json:"name"`
	Options []ConfigSelectOption `json:"options"`
}

// ---- sessions --------------------------------------------------------------

type SessionOptionsRequest struct {
	Cwd       string `json:"cwd"`
	SessionID string `json:"sessionId,omitempty"`
}

type SessionOptionsResponse struct {
	ConfigOptions []ConfigOption `json:"configOptions,omitempty"`
}

type NewSessionRequest struct {
	Cwd           string                `json:"cwd"`
	McpServers    []json.RawMessage     `json:"mcpServers"`
	ConfigOptions []InitialConfigOption `json:"configOptions,omitempty"`
}

type NewSessionResponse struct {
	SessionID     string         `json:"sessionId"`
	ConfigOptions []ConfigOption `json:"configOptions,omitempty"`
}

type LoadSessionRequest struct {
	SessionID     string                `json:"sessionId"`
	Cwd           string                `json:"cwd"`
	McpServers    []json.RawMessage     `json:"mcpServers"`
	ConfigOptions []InitialConfigOption `json:"configOptions,omitempty"`
}

type LoadSessionResponse struct {
	ConfigOptions []ConfigOption `json:"configOptions,omitempty"`
}

type ResumeSessionRequest struct {
	SessionID     string                `json:"sessionId"`
	Cwd           string                `json:"cwd"`
	McpServers    []json.RawMessage     `json:"mcpServers,omitempty"`
	ConfigOptions []InitialConfigOption `json:"configOptions,omitempty"`
}

type ResumeSessionResponse struct {
	ConfigOptions []ConfigOption `json:"configOptions,omitempty"`
}

type ListSessionsRequest struct {
	Cwd    string `json:"cwd,omitempty"`
	Cursor string `json:"cursor,omitempty"`
}

type ListSessionsResponse struct {
	Sessions   []SessionInfo `json:"sessions"`
	NextCursor *string       `json:"nextCursor,omitempty"`
}

type SessionInfo struct {
	SessionID string `json:"sessionId"`
	Cwd       string `json:"cwd"`
	Title     string `json:"title,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

type SetConfigOptionRequest struct {
	SessionID string          `json:"sessionId"`
	ConfigID  string          `json:"configId"`
	Type      string          `json:"type,omitempty"`
	Value     json.RawMessage `json:"value"`
}

type SetConfigOptionResponse struct {
	ConfigOptions []ConfigOption `json:"configOptions"`
}

type SetSessionTitleRequest struct {
	SessionID string `json:"sessionId"`
	Title     string `json:"title"`
}

type SetSessionTitleResponse struct {
	Title string `json:"title"`
}

type CloseSessionRequest struct {
	SessionID string `json:"sessionId"`
}

type CloseSessionResponse struct{}

// ---- prompt & cancel -------------------------------------------------------

type PromptRequest struct {
	SessionID string         `json:"sessionId"`
	Prompt    []ContentBlock `json:"prompt"`
}

type PromptResponse struct {
	StopReason string `json:"stopReason"`
}

type CancelNotification struct {
	SessionID string `json:"sessionId"`
}

type CancelRequestNotification struct {
	RequestID json.RawMessage `json:"requestId"`
}

// ---- content blocks --------------------------------------------------------

type ContentBlock struct {
	Type     string            `json:"type"`
	Text     string            `json:"text,omitempty"`
	Data     string            `json:"data,omitempty"`
	MimeType string            `json:"mimeType,omitempty"`
	URI      string            `json:"uri,omitempty"`
	Name     string            `json:"name,omitempty"`
	Title    string            `json:"title,omitempty"`
	Resource *EmbeddedResource `json:"resource,omitempty"`
}

type EmbeddedResource struct {
	URI      string  `json:"uri"`
	MimeType string  `json:"mimeType,omitempty"`
	Text     *string `json:"text,omitempty"`
	Blob     string  `json:"blob,omitempty"`
}

// ---- session/update notifications ------------------------------------------

type SessionNotification struct {
	SessionID string `json:"sessionId"`
	Update    any    `json:"update"`
}

type ContentChunkUpdate struct {
	SessionUpdate string       `json:"sessionUpdate"`
	Content       ContentBlock `json:"content"`
}

type ToolCallContent struct {
	Type    string       `json:"type"`
	Content ContentBlock `json:"content"`
}

type ToolCallUpdate struct {
	SessionUpdate string            `json:"sessionUpdate"`
	ToolCallID    string            `json:"toolCallId"`
	Title         string            `json:"title,omitempty"`
	Name          string            `json:"name,omitempty"`
	Kind          string            `json:"kind,omitempty"`
	Status        string            `json:"status,omitempty"`
	Content       []ToolCallContent `json:"content,omitempty"`
	RawInput      any               `json:"rawInput,omitempty"`
	RawOutput     any               `json:"rawOutput,omitempty"`
}

type Cost struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

type UsageUpdate struct {
	SessionUpdate string `json:"sessionUpdate"`
	Used          int64  `json:"used"`
	Size          int64  `json:"size"`
	Cost          *Cost  `json:"cost,omitempty"`
}

type SessionInfoUpdate struct {
	SessionUpdate string `json:"sessionUpdate"`
	Title         string `json:"title,omitempty"`
	UpdatedAt     string `json:"updatedAt,omitempty"`
}

type AvailableCommand struct {
	Name        string                `json:"name"`
	Description string                `json:"description"`
	Input       *AvailableCommandHint `json:"input,omitempty"`
}

type AvailableCommandHint struct {
	Hint string `json:"hint"`
}

type AvailableCommandsUpdate struct {
	SessionUpdate     string             `json:"sessionUpdate"`
	AvailableCommands []AvailableCommand `json:"availableCommands"`
}

type NoticeUpdate struct {
	SessionUpdate string `json:"sessionUpdate"`
	Severity      string `json:"severity"`
	Title         string `json:"title"`
}
