package domain

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var (
	httpClient    = &http.Client{Timeout: 30 * time.Second}
	dnsLookupNS   = net.DefaultResolver.LookupNS
	dnsLookupHost = net.DefaultResolver.LookupHost
)

const (
	verisignBase = "https://rdap.verisign.com"
	rdapOrgBase  = "https://rdap.org"
)

type checkInput struct {
	Domain string `json:"domain" jsonschema:"Domain name to check (e.g. example.com)"`
}

type checkBulkInput struct {
	Domains []string `json:"domains" jsonschema:"List of domain names to check"`
}

type domainResult struct {
	Available bool   `json:"available"`
	Error     string `json:"error,omitempty"`
}

// Register adds the domain availability tools to the MCP server.
func Register(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "check_domain_availability",
		Description: "Check whether a domain name is available for registration",
	}, handleCheck)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "check_domain_availability_bulk",
		Description: "Check whether multiple domain names are available for registration",
	}, handleCheckBulk)
}

func handleCheck(ctx context.Context, _ *mcp.CallToolRequest, in checkInput) (*mcp.CallToolResult, struct{}, error) {
	result, err := check(ctx, rdapURL, in)
	return result, struct{}{}, err
}

func handleCheckBulk(ctx context.Context, _ *mcp.CallToolRequest, in checkBulkInput) (*mcp.CallToolResult, struct{}, error) {
	result, err := checkBulk(ctx, rdapURL, in)
	return result, struct{}{}, err
}

// rdapURL returns the RDAP query URL for the given domain.
// Uses Verisign for .com and .net, falls back to rdap.org for other TLDs.
func rdapURL(domain string) string {
	if i := strings.LastIndex(domain, "."); i >= 0 {
		tld := strings.ToLower(domain[i+1:])
		switch tld {
		case "com", "net":
			return verisignBase + "/" + tld + "/v1/domain/" + domain
		}
	}
	return rdapOrgBase + "/domain/" + domain
}

// checkDNS checks NS and A/AAAA records for the domain.
// Returns (taken, conclusive). Only record-found is treated as conclusive
// (taken). All other outcomes fall through to RDAP.
func checkDNS(ctx context.Context, domain string) (taken, conclusive bool) {
	nsRecords, err := dnsLookupNS(ctx, domain)
	if err == nil && len(nsRecords) > 0 {
		return true, true
	}
	hosts, err := dnsLookupHost(ctx, domain)
	if err == nil && len(hosts) > 0 {
		return true, true
	}
	return false, false
}

// checkDomain validates the domain, tries a DNS NS lookup first, and falls
// back to RDAP when DNS is inconclusive.
func checkDomain(ctx context.Context, resolve func(string) string, domain string) (bool, error) {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return false, fmt.Errorf("domain must not be empty")
	}
	taken, conclusive := checkDNS(ctx, domain)
	if conclusive {
		return !taken, nil
	}
	return queryRDAP(ctx, resolve(domain))
}

func check(ctx context.Context, resolve func(string) string, in checkInput) (*mcp.CallToolResult, error) {
	available, err := checkDomain(ctx, resolve, in.Domain)
	if err != nil {
		return errResult(err)
	}
	text := "false"
	if available {
		text = "true"
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}, nil
}

func checkBulk(ctx context.Context, resolve func(string) string, in checkBulkInput) (*mcp.CallToolResult, error) {
	if len(in.Domains) == 0 {
		return errResult(fmt.Errorf("domains list must not be empty"))
	}

	results := make(map[string]domainResult, len(in.Domains))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 5)

	for _, d := range in.Domains {
		wg.Add(1)
		go func(raw string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			domain := strings.TrimSpace(raw)
			available, err := checkDomain(ctx, resolve, raw)
			mu.Lock()
			defer mu.Unlock()
			key := domain
			if key == "" {
				key = raw
			}
			if err != nil {
				results[key] = domainResult{Error: err.Error()}
			} else {
				results[key] = domainResult{Available: available}
			}
		}(d)
	}
	wg.Wait()

	data, err := json.Marshal(results)
	if err != nil {
		return errResult(fmt.Errorf("failed to marshal results: %w", err))
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(data)}},
	}, nil
}

// queryRDAP performs an RDAP lookup at the given URL and interprets the response.
// 404 → available (true), 200 → taken (false), other → error.
func queryRDAP(ctx context.Context, url string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "application/rdap+json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusNotFound:
		return true, nil
	case http.StatusOK:
		return false, nil
	default:
		return false, fmt.Errorf("RDAP lookup failed: HTTP %d", resp.StatusCode)
	}
}

func errResult(err error) (*mcp.CallToolResult, error) {
	result := &mcp.CallToolResult{}
	result.SetError(err)
	return result, nil
}
