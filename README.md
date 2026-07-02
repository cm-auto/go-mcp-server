# go-mcp-server

A small, dependency-free [Model Context Protocol](https://modelcontextprotocol.io) server library for Go.
It implements the JSON-RPC core of MCP (`initialize`, `ping`, `tools/list`,
`tools/call`) and exposes it over two transports: **stdio** and **HTTP**.

- Protocol version: `2025-06-18`
- No third-party dependencies — standard library only
- Register tools with plain Go handlers and return text, image, audio, or resource content

## Install

```bash
go get github.com/cm-auto/go-mcp-server@latest
```

```go
import mcp "github.com/cm-auto/go-mcp-server"
```

## Quick start (stdio)

Stdio is the transport most MCP clients (editors, desktop apps) launch directly.

```go
package main

import (
	"encoding/json"
	"os"

	mcp "github.com/cm-auto/go-mcp-server"
)

func main() {
	s := mcp.NewServer("greeter", "0.1.0")

	s.RegisterTool(mcp.Tool{
		Name:        "greet",
		Description: "Greet someone by name.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name": map[string]any{
					"type":        "string",
					"description": "The name of the person to greet.",
				},
				"greeting": map[string]any{
					"type":        "string",
					"description": "Greeting word to use.",
					"enum":        []string{"Hello", "Hi", "Hey"},
					"default":     "Hello",
				},
			},
			"required": []string{"name"},
		},
		Handler: func(args json.RawMessage) (any, error) {
			var in struct {
				Name     string `json:"name"`
				Greeting string `json:"greeting"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return nil, err
			}
			if in.Greeting == "" {
				in.Greeting = "Hello" // enum/default are hints; enforce server-side
			}
			return mcp.TextResult(in.Greeting + ", " + in.Name + "!"), nil
		},
	})

	// Reads newline-delimited JSON-RPC from stdin, writes responses to stdout.
	// Keep logs/diagnostics on stderr — stdout carries protocol messages only.
	if err := s.ServeStdio(os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
}
```

## HTTP transport

`*Server` implements `http.Handler`, so mount it on any route. It handles
`POST` (a single JSON-RPC message per request) and `DELETE` (session teardown).

```go
s := mcp.NewServer("greeter", "0.1.0")
// ... RegisterTool(...) as above ...

http.Handle("/mcp", s)
http.ListenAndServe(":8080", nil)
```

## Returning content

Handlers return an MCP `tools/call` result. Helpers cover the common cases:

```go
mcp.TextResult("plain text")
mcp.ImageResult(pngBytes, "image/png")           // base64-encoded for you
mcp.AudioResult(wavBytes, "audio/wav")
mcp.BlobResourceResult("file:///x.bin", "application/octet-stream", data)
mcp.TextResourceResult("file:///notes.md", "text/markdown", "# Notes")
mcp.ErrorResult("something went wrong")          // sets isError: true

// Multiple blocks in one result:
mcp.Result(
	mcp.TextContent("see image below:"),
	mcp.ImageContent(pngBytes, "image/png"),
)
```

Returning a non-nil `error` from a handler is turned into an error result for
the client automatically.

> Note: image/audio blocks are delivered to the model as multimodal input — the
> model *sees*/*hears* them but the raw base64 is not placed in its text
> context. To give the model programmatic access to bytes, return them as text
> or an embedded resource instead.

## Testing a running server

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | go run .
```

## License

[MIT](LICENSE)
