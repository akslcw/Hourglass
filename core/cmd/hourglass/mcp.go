package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// cmdMCP runs a lightweight stdio JSON-RPC 2.0 MCP bridge forwarding directly
// to an Hourglass cloud/local /agent/v1/mcp endpoint.
func cmdMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	endpoint := fs.String("url", os.Getenv("HOURGLASS_AGENT_URL"), "Hourglass base URL (e.g. http://host:7468)")
	key := fs.String("key", os.Getenv("HOURGLASS_AGENT_KEY"), "Hourglass Agent API key")
	if err := fs.Parse(args); err != nil {
		return err
	}
	base := strings.TrimRight(strings.TrimSpace(*endpoint), "/")
	if base == "" {
		base = "http://127.0.0.1:7468"
	}
	mcpURL := base
	if !strings.HasSuffix(mcpURL, "/agent/v1/mcp") {
		mcpURL += "/agent/v1/mcp"
	}

	client := &http.Client{Timeout: 30 * time.Second}
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		req, err := http.NewRequest(http.MethodPost, mcpURL, bytes.NewReader([]byte(line)))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		if strings.TrimSpace(*key) != "" {
			req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(*key))
		}
		resp, err := client.Do(req)
		if err != nil {
			fmt.Fprintf(os.Stderr, "hourglass mcp: %v\n", err)
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		resp.Body.Close()
		trimmed := strings.TrimSpace(string(body))
		if trimmed != "" {
			fmt.Println(trimmed)
		}
	}
	return scanner.Err()
}
