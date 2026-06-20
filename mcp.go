package mcp

import (
	"encoding/base64"
	"encoding/json"
	"sync"
)

const protocolVersion = "2025-06-18"

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

const (
	errParseError     = -32700
	errInvalidRequest = -32600
	errMethodNotFound = -32601
	errInvalidParams  = -32602
	// currently not used, as the error code is hard coded in the response as string
	// errInternalError  = -32603
)

type ToolHandler func(args json.RawMessage) (any, error)

type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Handler     ToolHandler    `json:"-"`
}

// Content is a single content block in a tools/call result. The MCP protocol
// defines four block types (text, image, audio, resource), discriminated by
// Type. Field presence depends on Type:
//   - "text":     Text
//   - "image":    Data (base64), MimeType
//   - "audio":    Data (base64), MimeType
//   - "resource": Resource (uri + either text or blob)
type Content struct {
	Type     string            `json:"type"`
	Text     string            `json:"text,omitempty"`
	Data     string            `json:"data,omitempty"`
	MimeType string            `json:"mimeType,omitempty"`
	Resource *ResourceContents `json:"resource,omitempty"`
}

// ResourceContents is the body of an embedded "resource" content block. A
// resource carries either Text (for text resources) or Blob (base64-encoded
// binary), never both.
type ResourceContents struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text,omitempty"`
	Blob     string `json:"blob,omitempty"`
}

// Result wraps one or more content blocks in a tools/call result envelope.
func Result(content ...Content) any {
	return map[string]any{"content": content}
}

// TextContent builds a "text" content block.
func TextContent(text string) Content {
	return Content{Type: "text", Text: text}
}

// ImageContent builds an "image" content block. Raw bytes are base64-encoded
// per the MCP spec.
//
// Note on visibility: MCP clients route image blocks to the model as visual
// (multimodal) input — the model "sees" the picture, the same way a user
// pasting a screenshot would. The base64 string itself is NOT placed into the
// model's text context, so the model cannot read, quote, hash, or otherwise
// manipulate the raw bytes. If the caller needs programmatic access to the
// data (e.g. to save it to disk or pass it to another tool), return it
// differently: as a text block containing the base64, as an embedded resource
// with a blob, or write it to a file server-side and return the path.
func ImageContent(data []byte, mimeType string) Content {
	return Content{
		Type:     "image",
		Data:     base64.StdEncoding.EncodeToString(data),
		MimeType: mimeType,
	}
}

// AudioContent builds an "audio" content block. Raw bytes are base64-encoded
// per the MCP spec.
//
// Note on visibility: MCP clients route audio blocks to the model as audio
// (multimodal) input on models that support it — the model "hears" the clip.
// The base64 string itself is NOT placed into the model's text context, so
// the model cannot read or manipulate the raw bytes. If the caller needs
// programmatic access to the data, return it as a text block containing the
// base64, as an embedded resource with a blob, or write it to a file
// server-side and return the path.
func AudioContent(data []byte, mimeType string) Content {
	return Content{
		Type:     "audio",
		Data:     base64.StdEncoding.EncodeToString(data),
		MimeType: mimeType,
	}
}

// BlobResourceContent builds an embedded "resource" content block carrying
// arbitrary binary data. Use this for binary payloads that are not images or
// audio (e.g. application/octet-stream, application/pdf). The uri is required
// by the protocol; a synthetic uri (e.g. "data:..." or "mcp://...") is fine.
func BlobResourceContent(uri, mimeType string, data []byte) Content {
	return Content{
		Type: "resource",
		Resource: &ResourceContents{
			URI:      uri,
			MimeType: mimeType,
			Blob:     base64.StdEncoding.EncodeToString(data),
		},
	}
}

// TextResourceContent builds an embedded "resource" content block carrying a
// text payload — for when the caller wants the client to treat the text as a
// named resource (uri + mime type) rather than inline text.
func TextResourceContent(uri, mimeType, text string) Content {
	return Content{
		Type: "resource",
		Resource: &ResourceContents{
			URI:      uri,
			MimeType: mimeType,
			Text:     text,
		},
	}
}

func TextResult(text string) any                   { return Result(TextContent(text)) }
func ImageResult(data []byte, mimeType string) any { return Result(ImageContent(data, mimeType)) }
func AudioResult(data []byte, mimeType string) any { return Result(AudioContent(data, mimeType)) }

func BlobResourceResult(uri, mimeType string, data []byte) any {
	return Result(BlobResourceContent(uri, mimeType, data))
}

func TextResourceResult(uri, mimeType, text string) any {
	return Result(TextResourceContent(uri, mimeType, text))
}

func ErrorResult(text string) any {
	return map[string]any{
		"content": []Content{TextContent(text)},
		"isError": true,
	}
}

type Server struct {
	name    string
	version string

	mu    sync.RWMutex
	tools map[string]Tool
}

func NewServer(name, version string) *Server {
	return &Server{
		name:    name,
		version: version,
		tools:   make(map[string]Tool),
	}
}

func (s *Server) RegisterTool(t Tool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tools[t.Name] = t
}

// HandleMessage parses a single JSON-RPC message, dispatches it, and returns
// the JSON-encoded response. Returns nil when no response should be sent
// (notifications, or unparseable input lacking an id to address).
func (s *Server) HandleMessage(body []byte) []byte {
	var req jsonRPCRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return encode(jsonRPCResponse{
			JSONRPC: "2.0",
			Error:   &jsonRPCError{Code: errParseError, Message: "invalid JSON"},
		})
	}

	isNotification := len(req.ID) == 0

	if req.JSONRPC != "2.0" {
		if isNotification {
			return nil
		}
		return encode(jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &jsonRPCError{Code: errInvalidRequest, Message: "jsonrpc must be 2.0"},
		})
	}

	result, rpcErr := s.dispatch(req.Method, req.Params)
	if isNotification {
		return nil
	}

	resp := jsonRPCResponse{JSONRPC: "2.0", ID: req.ID}
	if rpcErr != nil {
		resp.Error = rpcErr
	} else {
		resp.Result = result
	}
	return encode(resp)
}

func (s *Server) dispatch(method string, params json.RawMessage) (any, *jsonRPCError) {
	switch method {
	case "initialize":
		return s.handleInitialize(), nil
	case "notifications/initialized":
		return nil, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return s.handleToolsList(), nil
	case "tools/call":
		return s.handleToolsCall(params)
	default:
		return nil, &jsonRPCError{Code: errMethodNotFound, Message: "method not found: " + method}
	}
}

func (s *Server) handleInitialize() any {
	return map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities": map[string]any{
			"tools": map[string]any{"listChanged": false},
		},
		"serverInfo": map[string]any{
			"name":    s.name,
			"version": s.version,
		},
	}
}

func (s *Server) handleToolsList() any {
	s.mu.RLock()
	defer s.mu.RUnlock()

	list := make([]Tool, 0, len(s.tools))
	for _, t := range s.tools {
		list = append(list, t)
	}
	return map[string]any{"tools": list}
}

func (s *Server) handleToolsCall(params json.RawMessage) (any, *jsonRPCError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, &jsonRPCError{Code: errInvalidParams, Message: "invalid params: " + err.Error()}
	}

	s.mu.RLock()
	tool, ok := s.tools[p.Name]
	s.mu.RUnlock()
	if !ok {
		return nil, &jsonRPCError{Code: errInvalidParams, Message: "unknown tool: " + p.Name}
	}

	result, err := tool.Handler(p.Arguments)
	if err != nil {
		return ErrorResult(err.Error()), nil
	}
	return result, nil
}

func encode(resp jsonRPCResponse) []byte {
	b, err := json.Marshal(resp)
	if err != nil {
		return []byte(`{"jsonrpc":"2.0","error":{"code":-32603,"message":"internal encode error"}}`)
	}
	return b
}
