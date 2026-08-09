package concept2

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func setupTestServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return ts
}

func withTestAPI(t *testing.T, handler http.HandlerFunc, fn func()) {
	t.Helper()
	ts := setupTestServer(t, handler)
	origBase := baseURL
	baseURL = ts.URL
	t.Setenv("CONCEPT2_TOKEN", "test-token-123")
	t.Cleanup(func() { baseURL = origBase })
	fn()
}

func TestHandleGetProfile(t *testing.T) {
	profile := map[string]any{
		"data": map[string]any{
			"id":         1,
			"username":   "testuser",
			"first_name": "Test",
			"last_name":  "User",
			"gender":     "M",
		},
	}

	withTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/users/me" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-token-123" {
			t.Errorf("missing or wrong Authorization header: %s", r.Header.Get("Authorization"))
		}
		if r.Header.Get("Accept") != "application/vnd.c2logbook.v1+json" {
			t.Errorf("missing Accept header")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(profile)
	}, func() {
		result, _, err := handleGetProfile(context.Background(), nil, emptyInput{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Fatalf("expected success, got error")
		}
		text := result.Content[0].(*mcp.TextContent).Text
		if text == "" {
			t.Fatal("expected non-empty response")
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(text), &parsed); err != nil {
			t.Fatalf("response is not valid JSON: %v", err)
		}
		data := parsed["data"].(map[string]any)
		if data["username"] != "testuser" {
			t.Errorf("expected username testuser, got %v", data["username"])
		}
	})
}

func TestHandleListWorkouts(t *testing.T) {
	workouts := map[string]any{
		"data": []any{
			map[string]any{"id": 1, "distance": 5000, "type": "rower"},
			map[string]any{"id": 2, "distance": 10000, "type": "skierg"},
		},
		"meta": map[string]any{
			"pagination": map[string]any{"total": 2, "count": 2, "per_page": 50},
		},
	}

	withTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/users/me/results" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("from") != "2024-01-01" {
			t.Errorf("expected from=2024-01-01, got %s", q.Get("from"))
		}
		if q.Get("type") != "rower" {
			t.Errorf("expected type=rower, got %s", q.Get("type"))
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(workouts)
	}, func() {
		result, _, err := handleListWorkouts(context.Background(), nil, listWorkoutsInput{
			From: "2024-01-01",
			Type: "rower",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Fatalf("expected success, got error")
		}
		var parsed map[string]any
		text := result.Content[0].(*mcp.TextContent).Text
		if err := json.Unmarshal([]byte(text), &parsed); err != nil {
			t.Fatalf("response is not valid JSON: %v", err)
		}
		data := parsed["data"].([]any)
		if len(data) != 2 {
			t.Errorf("expected 2 workouts, got %d", len(data))
		}
	})
}

func TestHandleGetWorkout(t *testing.T) {
	workout := map[string]any{
		"data": map[string]any{
			"id": 339, "distance": 5649, "type": "rower", "time": 8649,
		},
	}

	withTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/users/me/results/339" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("include") != "strokes,metadata" {
			t.Errorf("expected include=strokes,metadata, got %s", r.URL.Query().Get("include"))
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(workout)
	}, func() {
		result, _, err := handleGetWorkout(context.Background(), nil, getWorkoutInput{
			ID:      339,
			Include: "strokes,metadata",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Fatalf("expected success, got error")
		}
		var parsed map[string]any
		text := result.Content[0].(*mcp.TextContent).Text
		if err := json.Unmarshal([]byte(text), &parsed); err != nil {
			t.Fatalf("response is not valid JSON: %v", err)
		}
		data := parsed["data"].(map[string]any)
		if int(data["id"].(float64)) != 339 {
			t.Errorf("expected id 339, got %v", data["id"])
		}
	})
}

func TestHandleGetWorkoutStrokes(t *testing.T) {
	strokes := map[string]any{
		"data": []any{
			map[string]any{"t": 23, "d": 155, "p": 971, "spm": 35, "hr": 156},
			map[string]any{"t": 24, "d": 160, "p": 965, "spm": 34, "hr": 158},
		},
	}

	withTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/users/me/results/339/strokes" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(strokes)
	}, func() {
		result, _, err := handleGetWorkoutStrokes(context.Background(), nil, getWorkoutStrokesInput{ID: 339})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.IsError {
			t.Fatalf("expected success, got error")
		}
		var parsed map[string]any
		text := result.Content[0].(*mcp.TextContent).Text
		if err := json.Unmarshal([]byte(text), &parsed); err != nil {
			t.Fatalf("response is not valid JSON: %v", err)
		}
		data := parsed["data"].([]any)
		if len(data) != 2 {
			t.Errorf("expected 2 strokes, got %d", len(data))
		}
	})
}

func TestMissingToken(t *testing.T) {
	t.Setenv("CONCEPT2_TOKEN", "")
	result, _, err := handleGetProfile(context.Background(), nil, emptyInput{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("expected error result when token is missing")
	}
}

func TestUnauthorized(t *testing.T) {
	withTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "invalid token"}`))
	}, func() {
		result, _, err := handleGetProfile(context.Background(), nil, emptyInput{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Fatal("expected error result on 401")
		}
	})
}

func TestServerError(t *testing.T) {
	withTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "something went wrong"}`))
	}, func() {
		result, _, err := handleGetProfile(context.Background(), nil, emptyInput{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Fatal("expected error result on 500")
		}
	})
}
