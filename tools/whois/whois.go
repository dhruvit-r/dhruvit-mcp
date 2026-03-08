package whois

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

const rdapBase = "https://rdap.org"

type input struct {
	Query  string `json:"query" jsonschema:"Domain name, IPv4/IPv6 address, or ASN to look up"`
	Pretty bool   `json:"pretty,omitempty" jsonschema:"Pretty-print the JSON response"`
}

// Register adds the RDAP lookup tool to the MCP server.
func Register(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "whois",
		Description: "Look up RDAP (WHOIS) registration data for a domain, IP address, or ASN",
	}, handler)
}

func handler(ctx context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, struct{}, error) {
	result, err := rdapLookup(ctx, rdapBase, in)
	return result, struct{}{}, err
}

func errResult(err error) (*mcp.CallToolResult, error) {
	result := &mcp.CallToolResult{}
	result.SetError(err)
	return result, nil
}

func rdapLookup(ctx context.Context, baseURL string, in input) (*mcp.CallToolResult, error) {
	path, err := queryPath(in.Query)
	if err != nil {
		return errResult(err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		return errResult(err)
	}
	req.Header.Set("Accept", "application/rdap+json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return errResult(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return errResult(fmt.Errorf("no RDAP record found for %q", in.Query))
	}
	if resp.StatusCode != http.StatusOK {
		return errResult(fmt.Errorf("RDAP lookup failed: HTTP %d", resp.StatusCode))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return errResult(err)
	}

	text := string(body)
	if in.Pretty {
		var v any
		if err := json.Unmarshal(body, &v); err != nil {
			return errResult(fmt.Errorf("failed to parse response as JSON for pretty-printing: %w", err))
		}
		pretty, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return errResult(fmt.Errorf("failed to format JSON: %w", err))
		}
		text = string(pretty)
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}, nil
}

// queryPath returns the RDAP URL path for the given query string.
func queryPath(q string) (string, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return "", fmt.Errorf("query must not be empty")
	}

	// ASN: "AS15169" or "15169"
	asn := q
	if strings.HasPrefix(strings.ToUpper(q), "AS") {
		asn = q[2:]
	}
	if isDigits(asn) {
		return "/autnum/" + asn, nil
	}

	// IP address (v4 or v6)
	if net.ParseIP(q) != nil {
		return "/ip/" + q, nil
	}

	// Default: treat as domain
	return "/domain/" + q, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
