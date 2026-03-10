package domain

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func testServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		domain := strings.TrimPrefix(r.URL.Path, "/domain/")
		switch domain {
		case "available.com":
			w.WriteHeader(http.StatusNotFound)
		case "taken.com":
			w.Header().Set("Content-Type", "application/rdap+json")
			w.Write([]byte(`{"handle":"TAKEN"}`))
		case "error.com":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func testResolver(srv *httptest.Server) func(string) string {
	return func(domain string) string {
		return srv.URL + "/domain/" + domain
	}
}

func textContent(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if len(result.Content) == 0 {
		t.Fatal("result has no content")
	}
	tc, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] is %T, want *mcp.TextContent", result.Content[0])
	}
	return tc.Text
}

func TestRdapURL(t *testing.T) {
	tests := []struct {
		domain string
		want   string
	}{
		{"example.com", verisignBase + "/com/v1/domain/example.com"},
		{"example.net", verisignBase + "/net/v1/domain/example.net"},
		{"example.org", rdapOrgBase + "/domain/example.org"},
		{"example.io", rdapOrgBase + "/domain/example.io"},
		{"sub.example.com", verisignBase + "/com/v1/domain/sub.example.com"},
		{"example.COM", verisignBase + "/com/v1/domain/example.COM"},
	}
	for _, tt := range tests {
		t.Run(tt.domain, func(t *testing.T) {
			got := rdapURL(tt.domain)
			if got != tt.want {
				t.Errorf("rdapURL(%q) = %q, want %q", tt.domain, got, tt.want)
			}
		})
	}
}

func TestQueryRDAP(t *testing.T) {
	srv := testServer()
	defer srv.Close()

	t.Run("404 means available", func(t *testing.T) {
		available, err := queryRDAP(context.Background(), srv.URL+"/domain/available.com")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !available {
			t.Error("expected available=true for 404 response")
		}
	})

	t.Run("200 means taken", func(t *testing.T) {
		available, err := queryRDAP(context.Background(), srv.URL+"/domain/taken.com")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if available {
			t.Error("expected available=false for 200 response")
		}
	})

	t.Run("500 returns error", func(t *testing.T) {
		_, err := queryRDAP(context.Background(), srv.URL+"/domain/error.com")
		if err == nil {
			t.Fatal("expected error for 500 response")
		}
		if !strings.Contains(err.Error(), "HTTP 500") {
			t.Errorf("error %q should contain 'HTTP 500'", err.Error())
		}
	})

	t.Run("cancelled context returns error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := queryRDAP(ctx, srv.URL+"/domain/available.com")
		if err == nil {
			t.Fatal("expected error for cancelled context")
		}
	})
}

// stubDNS replaces dnsLookupNS with fn and restores the original on cleanup.
func stubDNS(t *testing.T, fn func(ctx context.Context, host string) ([]*net.NS, error)) {
	t.Helper()
	orig := dnsLookupNS
	dnsLookupNS = fn
	t.Cleanup(func() { dnsLookupNS = orig })
}

// stubDNSHost replaces dnsLookupHost with fn and restores the original on cleanup.
func stubDNSHost(t *testing.T, fn func(ctx context.Context, host string) ([]string, error)) {
	t.Helper()
	orig := dnsLookupHost
	dnsLookupHost = fn
	t.Cleanup(func() { dnsLookupHost = orig })
}

// dnsInconclusive stubs both DNS lookups to always return inconclusive
// (generic error), forcing fallback to RDAP.
func dnsInconclusive(t *testing.T) {
	t.Helper()
	stubDNS(t, func(context.Context, string) ([]*net.NS, error) {
		return nil, fmt.Errorf("dns timeout")
	})
	stubDNSHost(t, func(context.Context, string) ([]string, error) {
		return nil, fmt.Errorf("dns timeout")
	})
}

func TestCheckDNS(t *testing.T) {
	t.Run("NS records found means taken", func(t *testing.T) {
		stubDNS(t, func(context.Context, string) ([]*net.NS, error) {
			return []*net.NS{{Host: "ns1.example.com."}}, nil
		})
		stubDNSHost(t, func(context.Context, string) ([]string, error) {
			return nil, fmt.Errorf("not called")
		})
		taken, conclusive := checkDNS(context.Background(), "example.com")
		if !taken || !conclusive {
			t.Errorf("got taken=%v conclusive=%v, want true/true", taken, conclusive)
		}
	})

	t.Run("A records found without NS means taken", func(t *testing.T) {
		stubDNS(t, func(context.Context, string) ([]*net.NS, error) {
			return nil, &net.DNSError{Err: "no such host", IsNotFound: true}
		})
		stubDNSHost(t, func(context.Context, string) ([]string, error) {
			return []string{"159.89.244.183"}, nil
		})
		taken, conclusive := checkDNS(context.Background(), "stillway.com")
		if !taken || !conclusive {
			t.Errorf("got taken=%v conclusive=%v, want true/true", taken, conclusive)
		}
	})

	t.Run("both lookups fail is inconclusive", func(t *testing.T) {
		stubDNS(t, func(context.Context, string) ([]*net.NS, error) {
			return nil, fmt.Errorf("timeout")
		})
		stubDNSHost(t, func(context.Context, string) ([]string, error) {
			return nil, fmt.Errorf("timeout")
		})
		taken, conclusive := checkDNS(context.Background(), "example.com")
		if taken || conclusive {
			t.Errorf("got taken=%v conclusive=%v, want false/false", taken, conclusive)
		}
	})

	t.Run("no NS and no A records is inconclusive", func(t *testing.T) {
		stubDNS(t, func(context.Context, string) ([]*net.NS, error) {
			return []*net.NS{}, nil
		})
		stubDNSHost(t, func(context.Context, string) ([]string, error) {
			return []string{}, nil
		})
		taken, conclusive := checkDNS(context.Background(), "example.com")
		if taken || conclusive {
			t.Errorf("got taken=%v conclusive=%v, want false/false", taken, conclusive)
		}
	})
}

func TestCheckDomain(t *testing.T) {
	srv := testServer()
	defer srv.Close()
	resolve := testResolver(srv)

	t.Run("DNS conclusive taken skips RDAP", func(t *testing.T) {
		stubDNS(t, func(context.Context, string) ([]*net.NS, error) {
			return []*net.NS{{Host: "ns1.example.com."}}, nil
		})
		stubDNSHost(t, func(context.Context, string) ([]string, error) {
			return nil, fmt.Errorf("not called")
		})
		available, err := checkDomain(context.Background(), resolve, "taken.com")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if available {
			t.Error("expected available=false when DNS says taken")
		}
	})

	t.Run("DNS inconclusive falls through to RDAP", func(t *testing.T) {
		dnsInconclusive(t)
		available, err := checkDomain(context.Background(), resolve, "available.com")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !available {
			t.Error("expected available=true from RDAP fallback")
		}
	})

	t.Run("empty domain returns error", func(t *testing.T) {
		dnsInconclusive(t)
		_, err := checkDomain(context.Background(), resolve, "")
		if err == nil {
			t.Fatal("expected error for empty domain")
		}
	})
}

func TestCheck(t *testing.T) {
	dnsInconclusive(t)
	srv := testServer()
	defer srv.Close()
	resolve := testResolver(srv)

	t.Run("available domain returns true", func(t *testing.T) {
		result, err := check(context.Background(), resolve, checkInput{Domain: "available.com"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Fatal("expected success")
		}
		if got := textContent(t, result); got != "true" {
			t.Errorf("got %q, want %q", got, "true")
		}
	})

	t.Run("taken domain returns false", func(t *testing.T) {
		result, err := check(context.Background(), resolve, checkInput{Domain: "taken.com"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Fatal("expected success")
		}
		if got := textContent(t, result); got != "false" {
			t.Errorf("got %q, want %q", got, "false")
		}
	})

	t.Run("error domain sets IsError", func(t *testing.T) {
		result, err := check(context.Background(), resolve, checkInput{Domain: "error.com"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Fatal("expected IsError to be true")
		}
	})

	t.Run("empty domain sets IsError", func(t *testing.T) {
		result, err := check(context.Background(), resolve, checkInput{Domain: ""})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Fatal("expected IsError to be true")
		}
	})
}

func TestCheckBulk(t *testing.T) {
	dnsInconclusive(t)
	srv := testServer()
	defer srv.Close()
	resolve := testResolver(srv)

	t.Run("mixed results", func(t *testing.T) {
		result, err := checkBulk(context.Background(), resolve, checkBulkInput{
			Domains: []string{"available.com", "taken.com", "error.com"},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Fatal("expected success for bulk call")
		}

		var results map[string]domainResult
		if err := json.Unmarshal([]byte(textContent(t, result)), &results); err != nil {
			t.Fatalf("failed to unmarshal results: %v", err)
		}

		if r := results["available.com"]; !r.Available || r.Error != "" {
			t.Errorf("available.com: got %+v, want available=true", r)
		}
		if r := results["taken.com"]; r.Available || r.Error != "" {
			t.Errorf("taken.com: got %+v, want available=false", r)
		}
		if r := results["error.com"]; r.Error == "" {
			t.Errorf("error.com: expected error, got %+v", r)
		}
	})

	t.Run("empty list returns error", func(t *testing.T) {
		result, err := checkBulk(context.Background(), resolve, checkBulkInput{
			Domains: []string{},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Fatal("expected IsError for empty list")
		}
	})

	t.Run("all available", func(t *testing.T) {
		result, err := checkBulk(context.Background(), resolve, checkBulkInput{
			Domains: []string{"available.com", "another-free.com"},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Fatal("expected success")
		}

		var results map[string]domainResult
		if err := json.Unmarshal([]byte(textContent(t, result)), &results); err != nil {
			t.Fatalf("failed to unmarshal results: %v", err)
		}
		for domain, r := range results {
			if !r.Available {
				t.Errorf("%s: expected available=true", domain)
			}
		}
	})
}
