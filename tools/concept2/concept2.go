package concept2

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var baseURL = "https://log.concept2.com"

var httpClient = &http.Client{Timeout: 30 * time.Second}

func Register(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_concept2_profile",
		Description: "Get the authenticated user's Concept2 logbook profile (name, gender, age, weight, country)",
	}, handleGetProfile)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_concept2_workouts",
		Description: "List workout results from the Concept2 logbook. Supports filtering by date range, machine type, and pagination. Returns distance (meters), time (tenths of a second), stroke rate, heart rate, calories, and more.",
	}, handleListWorkouts)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_concept2_workout",
		Description: "Get details of a specific Concept2 workout by its ID. Can optionally include stroke data and metadata.",
	}, handleGetWorkout)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_concept2_workout_strokes",
		Description: "Get stroke-by-stroke data for a specific Concept2 workout. Returns time, distance, pace, stroke rate, and heart rate per stroke.",
	}, handleGetWorkoutStrokes)
}

type emptyInput struct{}

type listWorkoutsInput struct {
	From   string `json:"from,omitempty" jsonschema:"Start date filter (YYYY-MM-DD)"`
	To     string `json:"to,omitempty" jsonschema:"End date filter (YYYY-MM-DD)"`
	Type   string `json:"type,omitempty" jsonschema:"Machine type filter: rower, skierg, bike, dynamic, slides, paddle, water, snow, rollerski, multierg"`
	Page   int    `json:"page,omitempty" jsonschema:"Page number (1-based)"`
	Number int    `json:"number,omitempty" jsonschema:"Results per page (max 250)"`
}

type getWorkoutInput struct {
	ID      int    `json:"id" jsonschema:"Workout result ID"`
	Include string `json:"include,omitempty" jsonschema:"Comma-separated list of extra data to include: strokes, metadata, user"`
}

type getWorkoutStrokesInput struct {
	ID int `json:"id" jsonschema:"Workout result ID"`
}

func handleGetProfile(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, struct{}, error) {
	body, err := apiGet(ctx, "/api/users/me", nil)
	if err != nil {
		return errResult(err), struct{}{}, nil
	}
	return textResult(body), struct{}{}, nil
}

func handleListWorkouts(ctx context.Context, _ *mcp.CallToolRequest, in listWorkoutsInput) (*mcp.CallToolResult, struct{}, error) {
	params := url.Values{}
	if in.From != "" {
		params.Set("from", in.From)
	}
	if in.To != "" {
		params.Set("to", in.To)
	}
	if in.Type != "" {
		params.Set("type", in.Type)
	}
	if in.Page > 0 {
		params.Set("page", strconv.Itoa(in.Page))
	}
	if in.Number > 0 {
		params.Set("number", strconv.Itoa(in.Number))
	}
	body, err := apiGet(ctx, "/api/users/me/results", params)
	if err != nil {
		return errResult(err), struct{}{}, nil
	}
	return textResult(body), struct{}{}, nil
}

func handleGetWorkout(ctx context.Context, _ *mcp.CallToolRequest, in getWorkoutInput) (*mcp.CallToolResult, struct{}, error) {
	params := url.Values{}
	if in.Include != "" {
		params.Set("include", in.Include)
	}
	path := fmt.Sprintf("/api/users/me/results/%d", in.ID)
	body, err := apiGet(ctx, path, params)
	if err != nil {
		return errResult(err), struct{}{}, nil
	}
	return textResult(body), struct{}{}, nil
}

func handleGetWorkoutStrokes(ctx context.Context, _ *mcp.CallToolRequest, in getWorkoutStrokesInput) (*mcp.CallToolResult, struct{}, error) {
	path := fmt.Sprintf("/api/users/me/results/%d/strokes", in.ID)
	body, err := apiGet(ctx, path, nil)
	if err != nil {
		return errResult(err), struct{}{}, nil
	}
	return textResult(body), struct{}{}, nil
}

func apiGet(ctx context.Context, path string, params url.Values) (string, error) {
	token := os.Getenv("CONCEPT2_TOKEN")
	if token == "" {
		return "", fmt.Errorf("CONCEPT2_TOKEN environment variable is not set")
	}

	u := baseURL + path
	if len(params) > 0 {
		u += "?" + params.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.c2logbook.v1+json")

	slog.Debug("concept2 api request", "method", "GET", "url", u)

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode == http.StatusUnauthorized {
		return "", fmt.Errorf("authentication failed (401): token may be expired or invalid")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("API returned HTTP %d: %s", resp.StatusCode, truncate(string(body), 500))
	}

	var buf json.RawMessage
	if err := json.Unmarshal(body, &buf); err != nil {
		return string(body), nil
	}
	compact, err := json.MarshalIndent(buf, "", "  ")
	if err != nil {
		return string(body), nil
	}
	return string(compact), nil
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}
}

func errResult(err error) *mcp.CallToolResult {
	result := &mcp.CallToolResult{}
	result.SetError(err)
	return result
}
