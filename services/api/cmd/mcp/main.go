// Command mcp is a read-only Model Context Protocol server for CyberDitto.
// An MCP client (Claude Desktop, Claude Code, or any other) starts it
// over stdio; it answers with data from the control-plane API using a
// read-scoped API token. See docs/copilot.md.
//
//	CD_MCP_API_URL  control-plane base URL (default http://localhost:8080)
//	CD_MCP_TOKEN    a cdt_… token created under Settings → API tokens
//
// stdout carries the protocol; logs go to stderr.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain"
	"github.com/sshreyx1/cyberditto/services/api/internal/transport/mcp"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	apiURL := os.Getenv("CD_MCP_API_URL")
	if apiURL == "" {
		apiURL = "http://localhost:8080"
	}
	client, err := mcp.NewClient(apiURL, os.Getenv("CD_MCP_TOKEN"), nil)
	if err != nil {
		logger.Error("cannot start", "error", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	srv := mcp.NewServer("cyberditto", domain.Version, mcp.Tools(client))
	if err := srv.Serve(ctx, os.Stdin, os.Stdout); err != nil && ctx.Err() == nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
