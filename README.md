# dhruvit-mcp

A pluggable Go MCP (Model Context Protocol) server built on the official [go-sdk](https://github.com/modelcontextprotocol/go-sdk). Tools are added incrementally with minimal boilerplate.

## Adding a Tool

1. Create `tools/<name>/<name>.go` with a `Register` function:

```go
package mytool

import (
    "context"

    "github.com/modelcontextprotocol/go-sdk/mcp"
)

type Args struct {
    Input string `json:"input" jsonschema:"description of input"`
}

func Register(server *mcp.Server) {
    mcp.AddTool(server, &mcp.Tool{
        Name:        "my-tool",
        Description: "What this tool does",
    }, func(ctx context.Context, req *mcp.CallToolRequest, args Args) (*mcp.CallToolResult, any, error) {
        return &mcp.CallToolResult{
            Content: []mcp.Content{
                &mcp.TextContent{Text: "result"},
            },
        }, nil, nil
    })
}
```

2. Import and register in `main.go`:

```go
import "github.com/dhruvit-r/dhruvit-mcp/tools/mytool"

// inside main():
mytool.Register(server)
```

## Build & Run

```sh
go build -o dhruvit-mcp .
./dhruvit-mcp
```

The server starts on `:8080` by default (Streamable HTTP on `/mcp`).

## Docker

```sh
docker build -t dhruvit-mcp .
docker run -p 8080:8080 dhruvit-mcp
```

## Claude Code (stdio mode)

Add to your Claude Code MCP config:

```json
{
  "mcpServers": {
    "dhruvit-mcp": {
      "command": "/path/to/dhruvit-mcp",
      "env": {
        "MCP_TRANSPORT": "stdio"
      }
    }
  }
}
```

## Environment Variables

| Variable | Default | Description |
|---|---|---|
| `MCP_ADDR` | `:8080` | Listen address for HTTP transport |
| `MCP_TRANSPORT` | `http` | Set to `stdio` for stdio transport |
