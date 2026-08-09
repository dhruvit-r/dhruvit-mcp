package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"

	"github.com/dhruvit-r/dhruvit-mcp/internal/logrotate"
	"github.com/dhruvit-r/dhruvit-mcp/tools/concept2"
	"github.com/dhruvit-r/dhruvit-mcp/tools/domain"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	setupLogging()

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "dhruvit-mcp",
		Version: "0.1.0",
	}, nil)

	concept2.Register(server)
	domain.Register(server)

	transport := os.Getenv("MCP_TRANSPORT")
	if transport == "stdio" {
		slog.Info("starting dhruvit-mcp via stdio")
		if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
			slog.Error("server stopped", "error", err)
			os.Exit(1)
		}
		return
	}

	addr := os.Getenv("MCP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	handler := mcp.NewStreamableHTTPHandler(
		func(r *http.Request) *mcp.Server { return server },
		nil,
	)

	http.Handle("/mcp", handler)

	slog.Info("starting dhruvit-mcp", "transport", "http", "addr", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func setupLogging() {
	var w io.Writer = os.Stderr

	if logFile := os.Getenv("MCP_LOG_FILE"); logFile != "" {
		maxSize := 100
		if v, err := strconv.Atoi(os.Getenv("MCP_LOG_MAX_SIZE_MB")); err == nil && v > 0 {
			maxSize = v
		}
		maxBackups := 3
		if v, err := strconv.Atoi(os.Getenv("MCP_LOG_MAX_BACKUPS")); err == nil && v >= 0 {
			maxBackups = v
		}
		maxAge := 28
		if v, err := strconv.Atoi(os.Getenv("MCP_LOG_MAX_AGE_DAYS")); err == nil && v > 0 {
			maxAge = v
		}
		w = &logrotate.Writer{
			Filename:   logFile,
			MaxSize:    maxSize,
			MaxBackups: maxBackups,
			MaxAge:     maxAge,
		}
	}

	level := slog.LevelInfo
	if v := os.Getenv("MCP_LOG_LEVEL"); v != "" {
		_ = level.UnmarshalText([]byte(v))
	}

	slog.SetDefault(slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})))
}
