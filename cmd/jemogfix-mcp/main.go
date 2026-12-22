package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jesenko/jemogfix-mcp/internal/config"
	"github.com/jesenko/jemogfix-mcp/internal/prompts"
	"github.com/jesenko/jemogfix-mcp/internal/resources"
	"github.com/jesenko/jemogfix-mcp/internal/service"
	"github.com/jesenko/jemogfix-mcp/internal/tools"
)

const version = "0.1.0"

func main() {
	cfg := config.Load()

	defaultStore := flag.Int("default-store", cfg.DefaultStore, "Default store number (aspect4Number), e.g. 25 for Vejle (env JEMOGFIX_DEFAULT_STORE)")
	userAgent := flag.String("user-agent", cfg.UserAgent, "User-Agent header for outbound requests (env JEMOGFIX_USER_AGENT)")
	rateLimit := flag.Float64("rate-limit", cfg.RateLimit, "Max outbound requests per second (env JEMOGFIX_RATE_LIMIT)")
	flag.Parse()

	cfg.DefaultStore = *defaultStore
	cfg.UserAgent = *userAgent
	if *rateLimit > 0 {
		cfg.RateLimit = *rateLimit
	}

	log.SetOutput(os.Stderr)
	log.SetPrefix("jemogfix-mcp: ")

	svc := service.New(cfg)
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "jemogfix-mcp",
		Title:   "jem & fix MCP server",
		Version: version,
	}, nil)

	tools.Register(server, svc)
	resources.Register(server, svc)
	prompts.Register(server)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("starting (base=%s default_store=%d rate=%.2f/s)", cfg.BaseURL, cfg.DefaultStore, cfg.RateLimit)
	if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
