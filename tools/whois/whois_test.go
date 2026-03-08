package whois

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestQueryPath(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		want    string
		wantErr bool
	}{
		{"domain", "example.com", "/domain/example.com", false},
		{"ipv4", "8.8.8.8", "/ip/8.8.8.8", false},
		{"ipv6", "2001:db8::1", "/ip/2001:db8::1", false},
		{"bare ASN", "15169", "/autnum/15169", false},
		{"prefixed ASN uppercase", "AS15169", "/autnum/15169", false},
		{"prefixed ASN lowercase", "as15169", "/autnum/15169", false},
		{"empty string", "", "", true},
		{"whitespace only", "   ", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := queryPath(tt.query)
			if (err != nil) != tt.wantErr {
				t.Fatalf("queryPath(%q) error = %v, wantErr %v", tt.query, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("queryPath(%q) = %q, want %q", tt.query, got, tt.want)
			}
		})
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

func TestRdapLookup(t *testing.T) {
	sampleObj := map[string]any{"handle": "EX-1", "name": "example"}
	sampleJSON, _ := json.Marshal(sampleObj)

	t.Run("200 compact", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/rdap+json")
			w.Write(sampleJSON)
		}))
		defer srv.Close()

		result, err := rdapLookup(context.Background(), srv.URL, input{Query: "example.com"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Fatalf("expected success, got IsError with: %s", textContent(t, result))
		}
		got := textContent(t, result)
		if got != string(sampleJSON) {
			t.Errorf("got %q, want %q", got, string(sampleJSON))
		}
	})

	t.Run("200 pretty", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/rdap+json")
			w.Write(sampleJSON)
		}))
		defer srv.Close()

		result, err := rdapLookup(context.Background(), srv.URL, input{Query: "example.com", Pretty: true})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Fatalf("expected success, got IsError with: %s", textContent(t, result))
		}
		want, _ := json.MarshalIndent(sampleObj, "", "  ")
		got := textContent(t, result)
		if got != string(want) {
			t.Errorf("got:\n%s\nwant:\n%s", got, string(want))
		}
	})

	t.Run("404", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()

		result, err := rdapLookup(context.Background(), srv.URL, input{Query: "example.com"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Fatal("expected IsError to be true")
		}
		got := textContent(t, result)
		if want := "no RDAP record found"; !strings.Contains(got, want) {
			t.Errorf("error text %q should contain %q", got, want)
		}
	})

	t.Run("500", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		result, err := rdapLookup(context.Background(), srv.URL, input{Query: "example.com"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Fatal("expected IsError to be true")
		}
		got := textContent(t, result)
		if want := "HTTP 500"; !strings.Contains(got, want) {
			t.Errorf("error text %q should contain %q", got, want)
		}
	})

	t.Run("empty query", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("server should not be called for empty query")
		}))
		defer srv.Close()

		result, err := rdapLookup(context.Background(), srv.URL, input{Query: ""})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Fatal("expected IsError to be true")
		}
	})

	t.Run("context cancelled", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/rdap+json")
			w.Write(sampleJSON)
		}))
		defer srv.Close()

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		result, err := rdapLookup(ctx, srv.URL, input{Query: "example.com"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Fatal("expected IsError to be true for cancelled context")
		}
	})

	t.Run("pretty with invalid JSON", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/rdap+json")
			w.Write([]byte("not valid json"))
		}))
		defer srv.Close()

		result, err := rdapLookup(context.Background(), srv.URL, input{Query: "example.com", Pretty: true})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Fatal("expected IsError to be true for invalid JSON with pretty-print")
		}
		got := textContent(t, result)
		if !strings.Contains(got, "pretty-printing") {
			t.Errorf("error text %q should mention pretty-printing", got)
		}
	})
}
