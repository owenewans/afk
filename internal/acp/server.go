package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/owenewans/afk/internal/agent"
	"github.com/owenewans/afk/internal/client"
	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/llm"
	"github.com/owenewans/afk/internal/proto"
	"github.com/owenewans/afk/internal/rpc"
)

const (
	agentVersion   = "0.1.0"
	fileChunkBytes = 512 << 10
)

var defaultLevels = []string{"off", "minimal", "low", "medium", "high", "xhigh"}

var levelLabels = map[string]string{
	"off":     "Off",
	"minimal": "Minimal",
	"low":     "Low",
	"medium":  "Medium",
	"high":    "High",
	"xhigh":   "XHigh",
	"max":     "Max",
}

// Options configures an ACP server.
type Options struct {
	Paths config.Paths
	// Dial overrides how the server opens connections to afkd (for tests).
	Dial func() (*rpc.Client, error)
}

// Server serves the Agent Client Protocol (v1) over a line-delimited JSON-RPC
// 2.0 stream (typically stdin/stdout).
type Server struct {
	opts Options
	dial func() (*rpc.Client, error)

	wmu sync.Mutex
	out io.Writer

	ctx    context.Context
	cancel context.CancelFunc

	mu           sync.Mutex
	initialized  bool
	allowNotices bool
	ctrl         *rpc.Client
	sessions     map[string]*session
	inFlight     map[string]*session // canonical JSON-RPC request ID -> session
}

type session struct {
	id   string
	cl   *rpc.Client
	done chan struct{}

	mu        sync.Mutex
	info      proto.SessionInfo
	lastTitle string
	prompt    *activePrompt
	cmds      map[string]string // toolCallId -> command
}

type activePrompt struct {
	reqID     string
	cancelled atomic.Bool
	errText   string
	done      chan struct{}
}

func New(opts Options) *Server {
	dial := opts.Dial
	if dial == nil {
		dial = func() (*rpc.Client, error) {
			return client.Connect(opts.Paths, true)
		}
	}
	return &Server{
		opts:     opts,
		dial:     dial,
		sessions: map[string]*session{},
		inFlight: map[string]*session{},
	}
}

// Serve reads JSON-RPC 2.0 requests and notifications from r and writes
// responses and session updates to w until r hits EOF or ctx is cancelled.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.out = w
	defer s.shutdown()

	type readItem struct {
		line []byte
		err  error
	}
	lines := make(chan readItem, 16)
	go func() {
		br := bufio.NewReaderSize(r, 1<<20)
		for {
			line, err := br.ReadBytes('\n')
			lines <- readItem{line: line, err: err}
			if err != nil {
				close(lines)
				return
			}
		}
	}()

	var wg sync.WaitGroup
	defer wg.Wait()

	for {
		select {
		case <-s.ctx.Done():
			return nil
		case item, ok := <-lines:
			if !ok {
				return nil
			}
			if len(item.line) > 0 {
				trimmed := bytes.TrimSpace(item.line)
				if len(trimmed) > 0 {
					s.dispatchLine(trimmed, &wg)
				}
			}
			if item.err != nil {
				if errors.Is(item.err, io.EOF) {
					return nil
				}
				return item.err
			}
		}
	}
}

func (s *Server) shutdown() {
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Lock()
	sessions := make([]*session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		sessions = append(sessions, sess)
	}
	s.sessions = map[string]*session{}
	s.inFlight = map[string]*session{}
	ctrl := s.ctrl
	s.ctrl = nil
	s.mu.Unlock()

	for _, sess := range sessions {
		sess.mu.Lock()
		running := sess.prompt != nil
		if running {
			sess.prompt.cancelled.Store(true)
		}
		sess.mu.Unlock()
		if running {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = sess.cl.Call(ctx, proto.MInterrupt, proto.IDParams{ID: sess.id}, nil)
			cancel()
		}
		_ = sess.cl.Close()
		<-sess.done
	}
	if ctrl != nil {
		_ = ctrl.Close()
	}
}

func (s *Server) dispatchLine(raw []byte, wg *sync.WaitGroup) {
	var msg rpcMessage
	if err := json.Unmarshal(raw, &msg); err != nil {
		s.sendError(json.RawMessage("null"), codeParseError, "parse error: "+err.Error())
		return
	}
	if msg.Method == "" {
		// Response to something we didn't send, or malformed message.
		if len(msg.ID) > 0 && string(msg.ID) != "null" {
			s.sendError(msg.ID, codeInvalidRequest, "missing method")
		}
		return
	}

	// Notification (no ID).
	if len(msg.ID) == 0 || string(bytes.TrimSpace(msg.ID)) == "null" {
		s.handleNotification(msg.Method, msg.Params)
		return
	}

	// initialize runs synchronously so capabilities and state are ready
	// before subsequent requests are dispatched.
	if msg.Method == "initialize" {
		res, post, err := s.handleRequest(msg.ID, msg.Method, msg.Params)
		s.respond(msg.ID, res, post, err)
		return
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		res, post, err := s.handleRequest(msg.ID, msg.Method, msg.Params)
		s.respond(msg.ID, res, post, err)
	}()
}

func (s *Server) respond(id json.RawMessage, res any, post func(), err error) {
	if err != nil {
		var re *rpcError
		if errors.As(err, &re) {
			s.sendError(id, re.Code, re.Message)
		} else {
			s.sendError(id, codeInternalError, err.Error())
		}
		return
	}
	s.send(rpcMessage{JSONRPC: "2.0", ID: id, Result: res})
	if post != nil {
		post()
	}
}

func (s *Server) send(m rpcMessage) {
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if s.out != nil {
		_, _ = s.out.Write(append(b, '\n'))
	}
}

func (s *Server) sendError(id json.RawMessage, code int, msg string) {
	s.send(rpcMessage{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &rpcError{Code: code, Message: msg},
	})
}

func (s *Server) notifySession(sessionID string, update any) {
	raw, err := json.Marshal(SessionNotification{
		SessionID: sessionID,
		Update:    update,
	})
	if err != nil {
		return
	}
	s.send(rpcMessage{
		JSONRPC: "2.0",
		Method:  "session/update",
		Params:  raw,
	})
}

// ---- daemon connection helpers ---------------------------------------------

func (s *Server) control() (*rpc.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctrl != nil {
		select {
		case <-s.ctrl.Closed():
			s.ctrl = nil
		default:
			return s.ctrl, nil
		}
	}
	cl, err := s.dial()
	if err != nil {
		return nil, err
	}
	s.ctrl = cl
	return cl, nil
}

func (s *Server) getSession(id string) *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions[id]
}

// ---- request & notification routing ----------------------------------------

func (s *Server) handleNotification(method string, params json.RawMessage) {
	switch method {
	case "session/cancel":
		var req CancelNotification
		if json.Unmarshal(params, &req) != nil || req.SessionID == "" {
			return
		}
		if sess := s.getSession(req.SessionID); sess != nil {
			s.cancelSession(sess)
		}

	case "$/cancel_request":
		var req CancelRequestNotification
		if json.Unmarshal(params, &req) != nil || len(req.RequestID) == 0 {
			return
		}
		key := canonicalID(req.RequestID)
		s.mu.Lock()
		sess := s.inFlight[key]
		s.mu.Unlock()
		if sess != nil {
			s.cancelSession(sess)
		}
	}
}

func (s *Server) cancelSession(sess *session) {
	sess.mu.Lock()
	if sess.prompt != nil {
		sess.prompt.cancelled.Store(true)
	}
	sess.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = sess.cl.Call(ctx, proto.MInterrupt, proto.IDParams{ID: sess.id}, nil)
}

func (s *Server) handleRequest(id json.RawMessage, method string, params json.RawMessage) (any, func(), error) {
	switch method {
	case "initialize":
		res, err := s.handleInitialize(params)
		return res, nil, err
	case "authenticate":
		return map[string]any{}, nil, nil
	case "session/options":
		res, err := s.handleSessionOptions(params)
		return res, nil, err
	case "session/new":
		return s.handleSessionNew(params)
	case "session/load":
		return s.handleSessionLoad(params)
	case "session/resume":
		return s.handleSessionResume(params)
	case "session/list":
		res, err := s.handleSessionList(params)
		return res, nil, err
	case "session/set_config_option":
		res, err := s.handleSetConfigOption(params)
		return res, nil, err
	case "session/set_title":
		res, err := s.handleSetTitle(params)
		return res, nil, err
	case "session/close":
		res, err := s.handleCloseSession(params)
		return res, nil, err
	case "session/prompt":
		res, err := s.handlePrompt(id, params)
		return res, nil, err
	default:
		return nil, nil, &rpcError{Code: codeMethodNotFound, Message: fmt.Sprintf("method not found: %s", method)}
	}
}

// ---- initialize ------------------------------------------------------------

func (s *Server) handleInitialize(params json.RawMessage) (InitializeResponse, error) {
	var req InitializeRequest
	if err := decodeParams(params, &req); err != nil {
		return InitializeResponse{}, err
	}
	if req.ProtocolVersion == 0 {
		return InitializeResponse{}, &rpcError{Code: codeInvalidParams, Message: "protocolVersion must be >= 1"}
	}
	allowNotices := false
	if req.ClientCapabilities.Session != nil {
		b := bytes.TrimSpace(req.ClientCapabilities.Session.Notices)
		if len(b) > 0 && string(b) != "null" && string(b) != "false" {
			allowNotices = true
		}
	}
	s.mu.Lock()
	s.initialized = true
	s.allowNotices = allowNotices
	s.mu.Unlock()

	return InitializeResponse{
		ProtocolVersion: protocolVersion,
		AgentCapabilities: AgentCapabilities{
			LoadSession: true,
			PromptCapabilities: PromptCapabilities{
				Image:           true,
				Audio:           false,
				EmbeddedContext: true,
			},
			McpCapabilities: McpCapabilities{
				HTTP: false,
				SSE:  false,
			},
			SessionCapabilities: SessionCapabilities{
				List:    &EmptyCap{},
				Options: &EmptyCap{},
				Title:   &EmptyCap{},
				Resume:  &EmptyCap{},
				Close:   &EmptyCap{},
			},
		},
		AuthMethods: []any{},
		AgentInfo: &Implementation{
			Name:    "afk",
			Title:   "afk",
			Version: agentVersion,
		},
	}, nil
}

// ---- config options --------------------------------------------------------

func (s *Server) configOptions(ctx context.Context, cl *rpc.Client, provider, model, thinking string) []ConfigOption {
	var providers []proto.ProviderModels
	_ = cl.Call(ctx, proto.MModels, nil, &providers)

	var opts []ConfigOption
	curKey := ""
	if provider != "" && model != "" {
		curKey = provider + "/" + model
	}

	var curInfo *proto.ModelInfo
	var groups []ConfigSelectGroup
	foundCur := false

	for _, pm := range providers {
		if len(pm.Models) == 0 {
			continue
		}
		g := ConfigSelectGroup{Group: pm.ID, Name: pm.Name}
		for i := range pm.Models {
			mi := pm.Models[i]
			val := pm.ID + "/" + mi.ID
			name := mi.Name
			if name == "" {
				name = mi.ID
			}
			g.Options = append(g.Options, ConfigSelectOption{Value: val, Name: name})
			if val == curKey {
				foundCur = true
				mCopy := mi
				curInfo = &mCopy
			}
		}
		groups = append(groups, g)
	}

	if curKey != "" && !foundCur {
		groups = append([]ConfigSelectGroup{{
			Group: provider,
			Name:  provider,
			Options: []ConfigSelectOption{{
				Value: curKey,
				Name:  model,
			}},
		}}, groups...)
	}

	if curKey == "" && len(groups) > 0 && len(groups[0].Options) > 0 {
		curKey = groups[0].Options[0].Value
		if len(providers) > 0 && len(providers[0].Models) > 0 {
			mCopy := providers[0].Models[0]
			curInfo = &mCopy
		}
	}

	if curKey != "" && len(groups) > 0 {
		opts = append(opts, ConfigOption{
			ID:           "model",
			Name:         "Model",
			Description:  "Provider and model for this session",
			Category:     "model",
			Type:         "select",
			CurrentValue: curKey,
			Options:      groups,
		})
	}

	if curInfo == nil || curInfo.Reasoning {
		levels := thinkingLevels(curInfo)
		curThink := thinking
		if !contains(levels, curThink) {
			if contains(levels, "medium") {
				curThink = "medium"
			} else if len(levels) > 0 {
				curThink = levels[0]
			}
		}
		thinkOpts := make([]ConfigSelectOption, 0, len(levels))
		for _, lvl := range levels {
			label := levelLabels[lvl]
			if label == "" {
				label = lvl
			}
			thinkOpts = append(thinkOpts, ConfigSelectOption{Value: lvl, Name: label})
		}
		if len(thinkOpts) > 0 {
			opts = append(opts, ConfigOption{
				ID:           "thinking",
				Name:         "Thinking",
				Description:  "Reasoning effort for this session",
				Category:     "thought_level",
				Type:         "select",
				CurrentValue: curThink,
				Options:      thinkOpts,
			})
		}
	}

	return opts
}

func thinkingLevels(mi *proto.ModelInfo) []string {
	if mi != nil && len(mi.Efforts) > 0 {
		out := make([]string, 0, len(mi.Efforts)+1)
		out = append(out, "off")
		for _, e := range mi.Efforts {
			if e != "off" {
				out = append(out, e)
			}
		}
		return out
	}
	return defaultLevels
}

func parseInitialConfig(entries []InitialConfigOption) (map[string]string, error) {
	seen := map[string]bool{}
	vals := map[string]string{}
	for _, e := range entries {
		if e.ConfigID == "" || len(bytes.TrimSpace(e.Value)) == 0 {
			return nil, &rpcError{Code: codeInvalidParams, Message: "invalid configOptions entry"}
		}
		if seen[e.ConfigID] {
			return nil, &rpcError{Code: codeInvalidParams, Message: fmt.Sprintf("duplicate configId %q", e.ConfigID)}
		}
		seen[e.ConfigID] = true
		switch e.Type {
		case "boolean":
			var b bool
			if err := json.Unmarshal(e.Value, &b); err != nil {
				return nil, &rpcError{Code: codeInvalidParams, Message: "boolean configOption requires boolean value"}
			}
			// We don't expose boolean options; per spec, ignore mismatched type.
		case "", "select":
			var str string
			if err := json.Unmarshal(e.Value, &str); err != nil {
				return nil, &rpcError{Code: codeInvalidParams, Message: "select configOption requires string value"}
			}
			vals[e.ConfigID] = str
		default:
			return nil, &rpcError{Code: codeInvalidParams, Message: fmt.Sprintf("unknown configOption type %q", e.Type)}
		}
	}
	return vals, nil
}

// ---- session/options -------------------------------------------------------

func (s *Server) handleSessionOptions(params json.RawMessage) (SessionOptionsResponse, error) {
	var req SessionOptionsRequest
	if err := decodeParams(params, &req); err != nil {
		return SessionOptionsResponse{}, err
	}
	if req.Cwd == "" || !filepath.IsAbs(req.Cwd) {
		return SessionOptionsResponse{}, &rpcError{Code: codeInvalidParams, Message: "cwd must be an absolute path"}
	}
	cl, err := s.control()
	if err != nil {
		return SessionOptionsResponse{}, err
	}
	var provider, model, thinking string
	if req.SessionID != "" {
		if sess := s.getSession(req.SessionID); sess != nil {
			sess.mu.Lock()
			provider, model, thinking = sess.info.Provider, sess.info.Model, sess.info.Thinking
			sess.mu.Unlock()
		} else {
			var list []proto.SessionInfo
			if err := cl.Call(s.ctx, proto.MSessionList, nil, &list); err == nil {
				for _, info := range list {
					if info.ID == req.SessionID {
						provider, model, thinking = info.Provider, info.Model, info.Thinking
						break
					}
				}
			}
		}
	}
	if provider == "" {
		var cfg config.Config
		if err := cl.Call(s.ctx, proto.MConfig, nil, &cfg); err == nil {
			provider, model, _ = strings.Cut(cfg.Model, "/")
			if thinking == "" {
				thinking = cfg.Thinking
			}
		}
	}
	return SessionOptionsResponse{
		ConfigOptions: s.configOptions(s.ctx, cl, provider, model, thinking),
	}, nil
}

// ---- session/new -----------------------------------------------------------

func (s *Server) handleSessionNew(params json.RawMessage) (NewSessionResponse, func(), error) {
	var req NewSessionRequest
	if err := decodeParams(params, &req); err != nil {
		return NewSessionResponse{}, nil, err
	}
	if req.Cwd == "" || !filepath.IsAbs(req.Cwd) {
		return NewSessionResponse{}, nil, &rpcError{Code: codeInvalidParams, Message: "cwd must be an absolute path"}
	}
	initCfg, err := parseInitialConfig(req.ConfigOptions)
	if err != nil {
		return NewSessionResponse{}, nil, err
	}

	ctrl, err := s.control()
	if err != nil {
		return NewSessionResponse{}, nil, err
	}

	np := proto.NewParams{Workdir: req.Cwd}
	if mv, ok := initCfg["model"]; ok {
		if p, m, ok := strings.Cut(mv, "/"); ok {
			np.Provider, np.Model = p, m
		}
	}

	var info proto.SessionInfo
	if err := ctrl.Call(s.ctx, proto.MSessionNew, np, &info); err != nil {
		// If the user's requested initial model wasn't valid, fall back to
		// default config; if no default model is configured, pick the first
		// authenticated model in the catalog.
		if np.Provider != "" {
			np.Provider, np.Model = "", ""
			err = ctrl.Call(s.ctx, proto.MSessionNew, np, &info)
		}
		if err != nil {
			var providers []proto.ProviderModels
			if ctrl.Call(s.ctx, proto.MModels, nil, &providers) == nil && len(providers) > 0 && len(providers[0].Models) > 0 {
				np.Provider = providers[0].ID
				np.Model = providers[0].Models[0].ID
				err = ctrl.Call(s.ctx, proto.MSessionNew, np, &info)
			}
		}
		if err != nil {
			if strings.Contains(err.Error(), "no model chosen") {
				return NewSessionResponse{}, nil, &rpcError{
					Code:    codeAuthRequired,
					Message: "no model configured or authenticated: run `afk` and sign in with /login",
				}
			}
			return NewSessionResponse{}, nil, err
		}
	}

	sess, _, err := s.attachSession(info.ID, initCfg)
	if err != nil {
		return NewSessionResponse{}, nil, err
	}
	go s.pump(sess)

	sess.mu.Lock()
	si := sess.info
	sess.mu.Unlock()

	opts := s.configOptions(s.ctx, ctrl, si.Provider, si.Model, si.Thinking)
	post := func() {
		s.sendAvailableCommands(info.ID)
	}
	return NewSessionResponse{
		SessionID:     info.ID,
		ConfigOptions: opts,
	}, post, nil
}

// ---- session/load & session/resume -----------------------------------------

func (s *Server) handleSessionLoad(params json.RawMessage) (LoadSessionResponse, func(), error) {
	var req LoadSessionRequest
	if err := decodeParams(params, &req); err != nil {
		return LoadSessionResponse{}, nil, err
	}
	if req.SessionID == "" || req.Cwd == "" || !filepath.IsAbs(req.Cwd) {
		return LoadSessionResponse{}, nil, &rpcError{Code: codeInvalidParams, Message: "sessionId and absolute cwd are required"}
	}
	initCfg, err := parseInitialConfig(req.ConfigOptions)
	if err != nil {
		return LoadSessionResponse{}, nil, err
	}

	sess, msgs, err := s.attachSession(req.SessionID, initCfg)
	if err != nil {
		return LoadSessionResponse{}, nil, err
	}

	// Replay history before starting the live pump and before returning the
	// response, per ACP v1 session/load semantics.
	s.replayHistory(sess, msgs)
	go s.pump(sess)

	ctrl, err := s.control()
	if err != nil {
		return LoadSessionResponse{}, nil, err
	}
	sess.mu.Lock()
	si := sess.info
	sess.mu.Unlock()

	opts := s.configOptions(s.ctx, ctrl, si.Provider, si.Model, si.Thinking)
	post := func() {
		s.sendAvailableCommands(req.SessionID)
	}
	return LoadSessionResponse{ConfigOptions: opts}, post, nil
}

func (s *Server) handleSessionResume(params json.RawMessage) (ResumeSessionResponse, func(), error) {
	var req ResumeSessionRequest
	if err := decodeParams(params, &req); err != nil {
		return ResumeSessionResponse{}, nil, err
	}
	if req.SessionID == "" || req.Cwd == "" || !filepath.IsAbs(req.Cwd) {
		return ResumeSessionResponse{}, nil, &rpcError{Code: codeInvalidParams, Message: "sessionId and absolute cwd are required"}
	}
	initCfg, err := parseInitialConfig(req.ConfigOptions)
	if err != nil {
		return ResumeSessionResponse{}, nil, err
	}

	sess, _, err := s.attachSession(req.SessionID, initCfg)
	if err != nil {
		return ResumeSessionResponse{}, nil, err
	}
	go s.pump(sess)

	ctrl, err := s.control()
	if err != nil {
		return ResumeSessionResponse{}, nil, err
	}
	sess.mu.Lock()
	si := sess.info
	sess.mu.Unlock()

	opts := s.configOptions(s.ctx, ctrl, si.Provider, si.Model, si.Thinking)
	post := func() {
		s.sendAvailableCommands(req.SessionID)
	}
	return ResumeSessionResponse{ConfigOptions: opts}, post, nil
}

func (s *Server) attachSession(id string, initCfg map[string]string) (*session, []llm.Message, error) {
	cl, err := s.dial()
	if err != nil {
		return nil, nil, err
	}
	var res proto.AttachResult
	if err := cl.Call(s.ctx, proto.MSessionAttach, proto.IDParams{ID: id}, &res); err != nil {
		_ = cl.Close()
		if strings.Contains(err.Error(), "no such session") {
			return nil, nil, &rpcError{Code: codeNotFound, Message: err.Error()}
		}
		return nil, nil, err
	}

	// Apply initial config options if requested (ignoring invalid values per spec).
	if mv, ok := initCfg["model"]; ok {
		if p, m, ok := strings.Cut(mv, "/"); ok {
			if cl.Call(s.ctx, proto.MSetModel, proto.ModelParams{ID: id, Provider: p, Model: m}, nil) == nil {
				res.Info.Provider, res.Info.Model = p, m
			}
		}
	}
	if tv, ok := initCfg["thinking"]; ok && isKnownLevel(tv) {
		if cl.Call(s.ctx, proto.MSetThinking, proto.ThinkingParams{ID: id, Level: tv}, nil) == nil {
			res.Info.Thinking = tv
		}
	}

	sess := &session{
		id:        id,
		cl:        cl,
		done:      make(chan struct{}),
		info:      res.Info,
		lastTitle: res.Info.Name,
		cmds:      map[string]string{},
	}

	s.mu.Lock()
	old := s.sessions[id]
	s.sessions[id] = sess
	s.mu.Unlock()

	if old != nil {
		_ = old.cl.Close()
		<-old.done
	}
	return sess, res.Messages, nil
}

func (s *Server) replayHistory(sess *session, msgs []llm.Message) {
	cmds := map[string]string{}
	for _, m := range msgs {
		switch m.Role {
		case llm.User:
			var parts []string
			var files []string
			for _, p := range m.Parts {
				switch p.Kind {
				case llm.Text:
					if p.Text != "" {
						parts = append(parts, p.Text)
					}
				case llm.File:
					if p.Text != "" {
						files = append(files, p.Text)
					}
				}
			}
			text := strings.Join(parts, "\n")
			if len(files) > 0 {
				if text != "" {
					text += "\n\n"
				}
				text += "Attached files:\n" + strings.Join(files, "\n")
			}
			if text != "" {
				s.notifySession(sess.id, ContentChunkUpdate{
					SessionUpdate: "user_message_chunk",
					Content:       ContentBlock{Type: "text", Text: text},
				})
			}

		case llm.Assistant:
			for _, p := range m.Parts {
				switch p.Kind {
				case llm.Thinking:
					if p.Text != "" {
						s.notifySession(sess.id, ContentChunkUpdate{
							SessionUpdate: "agent_thought_chunk",
							Content:       ContentBlock{Type: "text", Text: p.Text},
						})
					}
				case llm.Text:
					if p.Text != "" {
						s.notifySession(sess.id, ContentChunkUpdate{
							SessionUpdate: "agent_message_chunk",
							Content:       ContentBlock{Type: "text", Text: p.Text},
						})
					}
				case llm.ToolCall:
					cmd, rawIn := parseBashArgs(string(p.Args))
					cmds[p.ID] = cmd
					s.notifySession(sess.id, ToolCallUpdate{
						SessionUpdate: "tool_call",
						ToolCallID:    p.ID,
						Title:         toolTitle(p.Name, cmd),
						Name:          p.Name,
						Kind:          "execute",
						Status:        "in_progress",
						RawInput:      rawIn,
					})
				}
			}

		case llm.Tool:
			out := stripMeterLine(m.Text())
			status := "completed"
			if m.IsError || isToolFailure(out) {
				status = "failed"
			}
			s.notifySession(sess.id, ToolCallUpdate{
				SessionUpdate: "tool_call_update",
				ToolCallID:    m.ToolCallID,
				Status:        status,
				Content: []ToolCallContent{{
					Type:    "content",
					Content: ContentBlock{Type: "text", Text: formatBashOutput(cmds[m.ToolCallID], out)},
				}},
				RawOutput: map[string]any{"output": out},
			})
		}
	}

	sess.mu.Lock()
	info := sess.info
	sess.mu.Unlock()
	if info.Name != "" {
		u := SessionInfoUpdate{
			SessionUpdate: "session_info_update",
			Title:         info.Name,
		}
		if info.Updated > 0 {
			u.UpdatedAt = time.Unix(info.Updated, 0).UTC().Format(time.RFC3339)
		}
		s.notifySession(sess.id, u)
	}
	if info.Meter.Window > 0 {
		s.sendUsageUpdate(sess.id, info.Meter)
	}
}

// ---- session/list ----------------------------------------------------------

func (s *Server) handleSessionList(params json.RawMessage) (ListSessionsResponse, error) {
	var req ListSessionsRequest
	if err := decodeParams(params, &req); err != nil {
		return ListSessionsResponse{}, err
	}
	ctrl, err := s.control()
	if err != nil {
		return ListSessionsResponse{}, err
	}
	var raw []proto.SessionInfo
	if err := ctrl.Call(s.ctx, proto.MSessionList, nil, &raw); err != nil {
		return ListSessionsResponse{}, err
	}
	filterCwd := ""
	if req.Cwd != "" {
		filterCwd = filepath.Clean(req.Cwd)
	}
	sessions := make([]SessionInfo, 0, len(raw))
	for _, info := range raw {
		if info.Workdir == "" || !filepath.IsAbs(info.Workdir) {
			continue
		}
		if filterCwd != "" && filepath.Clean(info.Workdir) != filterCwd {
			continue
		}
		si := SessionInfo{
			SessionID: info.ID,
			Cwd:       info.Workdir,
			Title:     info.Name,
		}
		if info.Updated > 0 {
			si.UpdatedAt = time.Unix(info.Updated, 0).UTC().Format(time.RFC3339)
		}
		sessions = append(sessions, si)
	}
	return ListSessionsResponse{Sessions: sessions}, nil
}

// ---- session/set_config_option ---------------------------------------------

func (s *Server) handleSetConfigOption(params json.RawMessage) (SetConfigOptionResponse, error) {
	var req SetConfigOptionRequest
	if err := decodeParams(params, &req); err != nil {
		return SetConfigOptionResponse{}, err
	}
	if req.SessionID == "" || req.ConfigID == "" || len(bytes.TrimSpace(req.Value)) == 0 {
		return SetConfigOptionResponse{}, &rpcError{Code: codeInvalidParams, Message: "sessionId, configId, and value are required"}
	}
	sess := s.getSession(req.SessionID)
	if sess == nil {
		return SetConfigOptionResponse{}, &rpcError{Code: codeNotFound, Message: fmt.Sprintf("unknown session %q", req.SessionID)}
	}
	if req.Type == "boolean" {
		return SetConfigOptionResponse{}, &rpcError{Code: codeInvalidParams, Message: fmt.Sprintf("config option %q is not boolean", req.ConfigID)}
	}
	var val string
	if err := json.Unmarshal(req.Value, &val); err != nil || val == "" {
		return SetConfigOptionResponse{}, &rpcError{Code: codeInvalidParams, Message: "value must be a non-empty string"}
	}

	ctrl, err := s.control()
	if err != nil {
		return SetConfigOptionResponse{}, err
	}

	switch req.ConfigID {
	case "model":
		prov, mod, ok := strings.Cut(val, "/")
		if !ok || prov == "" || mod == "" {
			return SetConfigOptionResponse{}, &rpcError{Code: codeInvalidParams, Message: "model must be provider/model"}
		}
		if err := ctrl.Call(s.ctx, proto.MSetModel, proto.ModelParams{ID: req.SessionID, Provider: prov, Model: mod}, nil); err != nil {
			return SetConfigOptionResponse{}, &rpcError{Code: codeInvalidParams, Message: err.Error()}
		}
		_ = ctrl.Call(s.ctx, proto.MConfigSet, proto.ConfigSetParams{Key: "model", Value: val}, nil)
		sess.mu.Lock()
		sess.info.Provider, sess.info.Model = prov, mod
		si := sess.info
		sess.mu.Unlock()
		opts := s.configOptions(s.ctx, ctrl, si.Provider, si.Model, si.Thinking)
		if opts == nil {
			opts = []ConfigOption{}
		}
		return SetConfigOptionResponse{ConfigOptions: opts}, nil

	case "thinking":
		sess.mu.Lock()
		si := sess.info
		sess.mu.Unlock()
		var providers []proto.ProviderModels
		_ = ctrl.Call(s.ctx, proto.MModels, nil, &providers)
		allowed := thinkingLevels(findModelInfo(providers, si.Provider, si.Model))
		if !contains(allowed, val) {
			return SetConfigOptionResponse{}, &rpcError{Code: codeInvalidParams, Message: fmt.Sprintf("unsupported thinking level %q", val)}
		}
		if err := ctrl.Call(s.ctx, proto.MSetThinking, proto.ThinkingParams{ID: req.SessionID, Level: val}, nil); err != nil {
			return SetConfigOptionResponse{}, err
		}
		_ = ctrl.Call(s.ctx, proto.MConfigSet, proto.ConfigSetParams{Key: "thinking", Value: val}, nil)
		sess.mu.Lock()
		sess.info.Thinking = val
		si = sess.info
		sess.mu.Unlock()
		opts := s.configOptions(s.ctx, ctrl, si.Provider, si.Model, si.Thinking)
		if opts == nil {
			opts = []ConfigOption{}
		}
		return SetConfigOptionResponse{ConfigOptions: opts}, nil

	default:
		return SetConfigOptionResponse{}, &rpcError{Code: codeInvalidParams, Message: fmt.Sprintf("unknown configId %q", req.ConfigID)}
	}
}

// ---- session/set_title -----------------------------------------------------

func (s *Server) handleSetTitle(params json.RawMessage) (SetSessionTitleResponse, error) {
	var req SetSessionTitleRequest
	if err := decodeParams(params, &req); err != nil {
		return SetSessionTitleResponse{}, err
	}
	title := strings.TrimSpace(req.Title)
	if req.SessionID == "" || title == "" {
		return SetSessionTitleResponse{}, &rpcError{Code: codeInvalidParams, Message: "sessionId and non-empty title are required"}
	}
	ctrl, err := s.control()
	if err != nil {
		return SetSessionTitleResponse{}, err
	}

	// Preserve existing icon if we know it.
	icon := ""
	if sess := s.getSession(req.SessionID); sess != nil {
		sess.mu.Lock()
		icon = sess.info.Icon
		sess.mu.Unlock()
	} else {
		var list []proto.SessionInfo
		if ctrl.Call(s.ctx, proto.MSessionList, nil, &list) == nil {
			for _, info := range list {
				if info.ID == req.SessionID {
					icon = info.Icon
					break
				}
			}
		}
	}

	if err := ctrl.Call(s.ctx, proto.MRename, proto.RenameParams{ID: req.SessionID, Name: title, Icon: icon}, nil); err != nil {
		if strings.Contains(err.Error(), "no such session") {
			return SetSessionTitleResponse{}, &rpcError{Code: codeNotFound, Message: err.Error()}
		}
		return SetSessionTitleResponse{}, err
	}
	if sess := s.getSession(req.SessionID); sess != nil {
		sess.mu.Lock()
		sess.info.Name = title
		sess.lastTitle = title
		sess.mu.Unlock()
	}
	return SetSessionTitleResponse{Title: title}, nil
}

// ---- session/close ---------------------------------------------------------

func (s *Server) handleCloseSession(params json.RawMessage) (CloseSessionResponse, error) {
	var req CloseSessionRequest
	if err := decodeParams(params, &req); err != nil {
		return CloseSessionResponse{}, err
	}
	if req.SessionID == "" {
		return CloseSessionResponse{}, &rpcError{Code: codeInvalidParams, Message: "sessionId is required"}
	}
	s.mu.Lock()
	sess := s.sessions[req.SessionID]
	delete(s.sessions, req.SessionID)
	s.mu.Unlock()
	if sess == nil {
		return CloseSessionResponse{}, nil
	}

	sess.mu.Lock()
	running := sess.prompt != nil
	if running {
		sess.prompt.cancelled.Store(true)
	}
	sess.mu.Unlock()
	if running {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = sess.cl.Call(ctx, proto.MInterrupt, proto.IDParams{ID: sess.id}, nil)
		cancel()
	}
	_ = sess.cl.Call(context.Background(), proto.MSessionDetach, nil, nil)
	_ = sess.cl.Close()
	<-sess.done
	return CloseSessionResponse{}, nil
}

// ---- session/prompt --------------------------------------------------------

func (s *Server) handlePrompt(reqID json.RawMessage, params json.RawMessage) (PromptResponse, error) {
	var req PromptRequest
	if err := decodeParams(params, &req); err != nil {
		return PromptResponse{}, err
	}
	if req.SessionID == "" {
		return PromptResponse{}, &rpcError{Code: codeInvalidParams, Message: "sessionId is required"}
	}
	sess := s.getSession(req.SessionID)
	if sess == nil {
		return PromptResponse{}, &rpcError{Code: codeNotFound, Message: fmt.Sprintf("unknown session %q", req.SessionID)}
	}

	text, files, err := s.convertPrompt(s.ctx, sess.cl, req.Prompt)
	if err != nil {
		return PromptResponse{}, err
	}
	if strings.TrimSpace(text) == "" && len(files) == 0 {
		return PromptResponse{}, &rpcError{Code: codeInvalidParams, Message: "prompt must not be empty"}
	}

	// Handle lightweight slash commands directly when no files are attached.
	if len(files) == 0 {
		trimmed := strings.TrimSpace(text)
		if trimmed == "/usage" || strings.HasPrefix(trimmed, "/usage ") {
			return s.runUsageCommand(sess.id)
		}
		if trimmed == "/compact" {
			text = "Compact the conversation now using `afk compact`."
		} else if rest, ok := strings.CutPrefix(trimmed, "/compact "); ok {
			text = "Compact the conversation now using `afk compact`. Focus on: " + strings.TrimSpace(rest)
		}
	}

	key := canonicalID(reqID)
	p := &activePrompt{reqID: key, done: make(chan struct{})}

	sess.mu.Lock()
	if sess.prompt != nil {
		sess.mu.Unlock()
		return PromptResponse{}, &rpcError{Code: codeInternalError, Message: "session is busy"}
	}
	sess.prompt = p
	sess.mu.Unlock()

	s.mu.Lock()
	s.inFlight[key] = sess
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.inFlight, key)
		s.mu.Unlock()
	}()

	if err := sess.cl.Call(s.ctx, proto.MSend, proto.SendParams{ID: sess.id, Text: text, Files: files}, nil); err != nil {
		sess.mu.Lock()
		if sess.prompt == p {
			sess.prompt = nil
		}
		sess.mu.Unlock()
		return PromptResponse{}, &rpcError{Code: codeInternalError, Message: err.Error()}
	}

	select {
	case <-p.done:
	case <-s.ctx.Done():
		return PromptResponse{StopReason: "cancelled"}, nil
	}

	if p.cancelled.Load() {
		return PromptResponse{StopReason: "cancelled"}, nil
	}
	if p.errText != "" {
		return PromptResponse{}, &rpcError{Code: codeInternalError, Message: p.errText}
	}
	return PromptResponse{StopReason: "end_turn"}, nil
}

func (s *Server) runUsageCommand(sessionID string) (PromptResponse, error) {
	ctrl, err := s.control()
	if err != nil {
		return PromptResponse{}, err
	}
	var infos []proto.UsageInfo
	if err := ctrl.Call(s.ctx, proto.MUsage, nil, &infos); err != nil {
		return PromptResponse{}, err
	}
	var b strings.Builder
	if len(infos) == 0 {
		b.WriteString("No provider usage data available.")
	} else {
		for i, u := range infos {
			if i > 0 {
				b.WriteString("\n\n")
			}
			b.WriteString("**")
			b.WriteString(u.Name)
			if u.Plan != "" {
				b.WriteString(" (" + u.Plan + ")")
			}
			b.WriteString("**")
			if u.Error != "" {
				b.WriteString("\n- error: " + u.Error)
				continue
			}
			for _, w := range u.Windows {
				b.WriteString("\n- ")
				b.WriteString(w.Label)
				b.WriteString(": ")
				if w.UsedPct >= 0 {
					fmt.Fprintf(&b, "%.0f%% used", w.UsedPct)
				} else if w.Limit > 0 {
					fmt.Fprintf(&b, "%.2f / %.2f %s", w.Used, w.Limit, w.Unit)
				} else {
					fmt.Fprintf(&b, "%.2f %s", w.Used, w.Unit)
				}
				if w.Resets > 0 {
					fmt.Fprintf(&b, " (resets %s)", time.Unix(w.Resets, 0).Local().Format("15:04 Jan 2"))
				}
			}
		}
	}
	s.notifySession(sessionID, ContentChunkUpdate{
		SessionUpdate: "agent_message_chunk",
		Content:       ContentBlock{Type: "text", Text: b.String()},
	})
	return PromptResponse{StopReason: "end_turn"}, nil
}

func (s *Server) convertPrompt(ctx context.Context, cl *rpc.Client, blocks []ContentBlock) (string, []string, error) {
	var texts []string
	var files []string
	imgIdx := 0

	for _, b := range blocks {
		switch b.Type {
		case "text":
			if b.Text != "" {
				texts = append(texts, b.Text)
			}

		case "image":
			data, err := base64.StdEncoding.DecodeString(b.Data)
			if err != nil {
				return "", nil, &rpcError{Code: codeInvalidParams, Message: "invalid base64 image data"}
			}
			imgIdx++
			name := fmt.Sprintf("image-%d%s", imgIdx, extForMime(b.MimeType))
			stored, err := putFile(ctx, cl, name, data)
			if err != nil {
				return "", nil, err
			}
			files = append(files, stored)

		case "resource_link":
			if p, ok := fileURIToPath(b.URI); ok {
				files = append(files, p)
			} else if b.URI != "" {
				label := b.Name
				if label == "" {
					label = b.URI
				}
				texts = append(texts, fmt.Sprintf("[%s](%s)", label, b.URI))
			}

		case "resource":
			if b.Resource == nil {
				continue
			}
			if b.Resource.Text != nil {
				texts = append(texts, fmt.Sprintf("<resource uri=%q>\n%s\n</resource>", b.Resource.URI, *b.Resource.Text))
			} else if b.Resource.Blob != "" {
				data, err := base64.StdEncoding.DecodeString(b.Resource.Blob)
				if err != nil {
					return "", nil, &rpcError{Code: codeInvalidParams, Message: "invalid base64 resource blob"}
				}
				name := path.Base(b.Resource.URI)
				if name == "" || name == "." || name == "/" {
					name = "resource" + extForMime(b.Resource.MimeType)
				}
				stored, err := putFile(ctx, cl, name, data)
				if err != nil {
					return "", nil, err
				}
				files = append(files, stored)
			}
		}
	}
	return strings.Join(texts, "\n\n"), files, nil
}

func putFile(ctx context.Context, cl *rpc.Client, name string, data []byte) (string, error) {
	var stored string
	for off := 0; off < len(data) || off == 0; off += fileChunkBytes {
		end := min(off+fileChunkBytes, len(data))
		params := proto.FilePutParams{Data: data[off:end]}
		if stored == "" {
			params.Name = name
		} else {
			params.Path = stored
		}
		var res proto.FilePutResult
		if err := cl.Call(ctx, proto.MFilePut, params, &res); err != nil {
			return "", err
		}
		stored = res.Path
		if end == len(data) {
			break
		}
	}
	return stored, nil
}

// ---- event pump ------------------------------------------------------------

func (s *Server) pump(sess *session) {
	defer close(sess.done)
	for {
		select {
		case m := <-sess.cl.Notifications():
			switch m.Method {
			case proto.NChanged:
				var info proto.SessionInfo
				if json.Unmarshal(m.Params, &info) != nil || info.ID != sess.id {
					continue
				}
				sess.mu.Lock()
				sess.info = info
				changed := info.Name != "" && info.Name != sess.lastTitle
				if changed {
					sess.lastTitle = info.Name
				}
				sess.mu.Unlock()
				if changed {
					u := SessionInfoUpdate{
						SessionUpdate: "session_info_update",
						Title:         info.Name,
					}
					if info.Updated > 0 {
						u.UpdatedAt = time.Unix(info.Updated, 0).UTC().Format(time.RFC3339)
					}
					s.notifySession(sess.id, u)
				}

			case proto.NEvent:
				var note proto.EventNote
				if json.Unmarshal(m.Params, &note) != nil || note.Session != sess.id {
					continue
				}
				s.handleEvent(sess, note.Event)
			}

		case <-sess.cl.Closed():
			sess.mu.Lock()
			p := sess.prompt
			sess.prompt = nil
			sess.mu.Unlock()
			if p != nil {
				if p.errText == "" {
					p.errText = "connection to afkd lost"
				}
				close(p.done)
			}
			return
		}
	}
}

func (s *Server) handleEvent(sess *session, ev agent.Event) {
	sess.mu.Lock()
	p := sess.prompt
	sess.mu.Unlock()

	switch ev.Type {
	case "thinking":
		if ev.Text != "" {
			s.notifySession(sess.id, ContentChunkUpdate{
				SessionUpdate: "agent_thought_chunk",
				Content:       ContentBlock{Type: "text", Text: ev.Text},
			})
		}

	case "text":
		if ev.Text != "" {
			s.notifySession(sess.id, ContentChunkUpdate{
				SessionUpdate: "agent_message_chunk",
				Content:       ContentBlock{Type: "text", Text: ev.Text},
			})
		}

	case "tool":
		cmd, rawIn := parseBashArgs(ev.Text)
		id := ev.ID
		if id == "" {
			id = fmt.Sprintf("tool-%d", time.Now().UnixNano())
		}
		sess.mu.Lock()
		sess.cmds[id] = cmd
		sess.mu.Unlock()
		s.notifySession(sess.id, ToolCallUpdate{
			SessionUpdate: "tool_call",
			ToolCallID:    id,
			Title:         toolTitle(ev.Name, cmd),
			Name:          ev.Name,
			Kind:          "execute",
			Status:        "in_progress",
			RawInput:      rawIn,
		})

	case "tool_result":
		sess.mu.Lock()
		cmd := sess.cmds[ev.ID]
		sess.mu.Unlock()
		out := stripMeterLine(ev.Text)
		status := "completed"
		if isToolFailure(out) {
			status = "failed"
		}
		s.notifySession(sess.id, ToolCallUpdate{
			SessionUpdate: "tool_call_update",
			ToolCallID:    ev.ID,
			Status:        status,
			Content: []ToolCallContent{{
				Type:    "content",
				Content: ContentBlock{Type: "text", Text: formatBashOutput(cmd, out)},
			}},
			RawOutput: map[string]any{"output": out},
		})

	case "meter":
		if ev.Meter != nil && ev.Meter.Window > 0 {
			s.sendUsageUpdate(sess.id, *ev.Meter)
		}

	case "notice":
		if ev.Text == "interrupted" {
			if p != nil {
				p.cancelled.Store(true)
			}
			return
		}
		if ev.Text != "" {
			s.mu.Lock()
			notices := s.allowNotices
			s.mu.Unlock()
			if notices {
				s.notifySession(sess.id, NoticeUpdate{
					SessionUpdate: "notice",
					Severity:      "info",
					Title:         ev.Text,
				})
			} else {
				s.notifySession(sess.id, ContentChunkUpdate{
					SessionUpdate: "agent_thought_chunk",
					Content:       ContentBlock{Type: "text", Text: "[" + ev.Text + "]\n"},
				})
			}
		}

	case "error":
		if p != nil && ev.Text != "" {
			p.errText = ev.Text
		}

	case "idle":
		if ev.Meter != nil && ev.Meter.Window > 0 {
			s.sendUsageUpdate(sess.id, *ev.Meter)
		}
		sess.mu.Lock()
		if sess.prompt != nil {
			done := sess.prompt.done
			sess.prompt = nil
			sess.mu.Unlock()
			close(done)
			return
		}
		sess.mu.Unlock()
	}
}

func (s *Server) sendUsageUpdate(sessionID string, m agent.Meter) {
	u := UsageUpdate{
		SessionUpdate: "usage_update",
		Used:          int64(m.Ctx),
		Size:          int64(m.Window),
	}
	if m.Cost > 0 {
		u.Cost = &Cost{Amount: m.Cost, Currency: "USD"}
	}
	s.notifySession(sessionID, u)
}

func (s *Server) sendAvailableCommands(sessionID string) {
	s.notifySession(sessionID, AvailableCommandsUpdate{
		SessionUpdate: "available_commands_update",
		AvailableCommands: []AvailableCommand{
			{
				Name:        "compact",
				Description: "Ask the model to compact older turns in this session",
				Input:       &AvailableCommandHint{Hint: "optional focus or instructions"},
			},
			{
				Name:        "usage",
				Description: "Show provider subscription and rate-limit usage",
			},
		},
	})
}

// ---- helpers ---------------------------------------------------------------

func decodeParams[T any](raw json.RawMessage, out *T) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &rpcError{Code: codeInvalidParams, Message: "invalid params: " + err.Error()}
	}
	return nil
}

func canonicalID(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) == nil {
		if b, err := json.Marshal(v); err == nil {
			return string(b)
		}
	}
	return string(bytes.TrimSpace(raw))
}

func parseBashArgs(raw string) (string, any) {
	var obj map[string]any
	if json.Unmarshal([]byte(raw), &obj) == nil {
		cmd, _ := obj["command"].(string)
		return cmd, obj
	}
	return "", raw
}

func toolTitle(name, cmd string) string {
	if cmd == "" {
		if name != "" {
			return name
		}
		return "bash"
	}
	first := ""
	multi := false
	for _, line := range strings.Split(cmd, "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if first == "" {
			first = t
		} else {
			multi = true
			break
		}
	}
	if first == "" {
		return "bash"
	}
	runes := []rune(first)
	if len(runes) > 80 {
		first = string(runes[:79]) + "…"
		multi = false
	}
	if multi {
		first += " …"
	}
	return first
}

func stripMeterLine(out string) string {
	const marker = "\n\n[afk] turn "
	if i := strings.LastIndex(out, marker); i >= 0 {
		if !strings.Contains(out[i+len(marker):], "\n") {
			return out[:i]
		}
	}
	return out
}

func isToolFailure(out string) bool {
	if strings.HasPrefix(out, "bash: ") ||
		strings.HasPrefix(out, "unknown tool ") ||
		strings.HasPrefix(out, "your reply hit the output limit") {
		return true
	}
	return strings.Contains(out, "\n[interrupted]\n[exit ") || strings.HasPrefix(out, "[interrupted]\n[exit ")
}

func formatBashOutput(cmd, out string) string {
	var b strings.Builder
	if cmd != "" {
		f := fenceFor(cmd)
		b.WriteString(f + "sh\n")
		b.WriteString(cmd)
		if !strings.HasSuffix(cmd, "\n") {
			b.WriteByte('\n')
		}
		b.WriteString(f)
	}
	if out != "" {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		f := fenceFor(out)
		b.WriteString(f + "text\n")
		b.WriteString(out)
		if !strings.HasSuffix(out, "\n") {
			b.WriteByte('\n')
		}
		b.WriteString(f)
	}
	return b.String()
}

func fenceFor(s string) string {
	n := 3
	run := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '`' {
			run++
			if run >= n {
				n = run + 1
			}
		} else {
			run = 0
		}
	}
	return strings.Repeat("`", n)
}

func fileURIToPath(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || u.Fragment != "" {
		return "", false
	}
	if u.Host != "" && u.Host != "localhost" {
		return "", false
	}
	if u.Path == "" || !filepath.IsAbs(u.Path) {
		return "", false
	}
	return u.Path, true
}

func extForMime(mime string) string {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/svg+xml":
		return ".svg"
	case "text/plain":
		return ".txt"
	case "application/json":
		return ".json"
	case "application/pdf":
		return ".pdf"
	default:
		return ".bin"
	}
}

func findModelInfo(providers []proto.ProviderModels, provider, model string) *proto.ModelInfo {
	for _, pm := range providers {
		if pm.ID != provider {
			continue
		}
		for i := range pm.Models {
			if pm.Models[i].ID == model {
				return &pm.Models[i]
			}
		}
	}
	return nil
}

func isKnownLevel(lvl string) bool {
	_, ok := levelLabels[lvl]
	return ok
}

func contains(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
