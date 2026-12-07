package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

// maxResultBytes bounds one tool result handed to the client's model.
const maxResultBytes = 200 * 1024

// Param is one string argument of a tool.
type Param struct {
	Name        string
	Description string
	Required    bool
	UUID        bool
}

// Tool is one read-only MCP tool.
type Tool struct {
	Name        string
	Title       string
	Description string
	Params      []Param
	run         func(ctx context.Context, args map[string]string) (string, error)
}

func (t Tool) schema() map[string]any {
	props := map[string]any{}
	required := []string{}
	for _, p := range t.Params {
		prop := map[string]any{"type": "string", "description": p.Description}
		if p.UUID {
			prop["format"] = "uuid"
		}
		props[p.Name] = prop
		if p.Required {
			required = append(required, p.Name)
		}
	}
	return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}

// call validates arguments against the declared params before anything
// is sent: unknown arguments are refused and IDs must be UUIDs, so a
// model can't smuggle path segments or query strings into the API URL.
func (t Tool) call(ctx context.Context, raw map[string]any) (string, error) {
	declared := map[string]Param{}
	for _, p := range t.Params {
		declared[p.Name] = p
	}
	args := map[string]string{}
	for k, v := range raw {
		p, ok := declared[k]
		if !ok {
			return "", fmt.Errorf("unknown argument %q", k)
		}
		s, ok := v.(string)
		if !ok {
			return "", fmt.Errorf("argument %q must be a string", k)
		}
		s = strings.TrimSpace(s)
		if p.UUID {
			id, err := uuid.Parse(s)
			if err != nil {
				return "", fmt.Errorf("argument %q must be a UUID", k)
			}
			s = id.String()
		}
		if len(s) > 200 {
			return "", fmt.Errorf("argument %q is too long", k)
		}
		args[k] = s
	}
	for _, p := range t.Params {
		if p.Required && args[p.Name] == "" {
			return "", fmt.Errorf("argument %q is required", p.Name)
		}
	}
	return t.run(ctx, args)
}

// Client calls the control-plane API with a read-scoped token.
type Client struct {
	base  *url.URL
	token string
	http  *http.Client
}

// ErrInsecureURL is returned for a plain-http API URL that isn't local:
// the bearer token would cross the network in clear text.
var ErrInsecureURL = errors.New("mcp: CD_MCP_API_URL must use https unless it points at this machine")

// NewClient validates the API URL and token.
func NewClient(apiURL, token string, hc *http.Client) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(apiURL, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("mcp: invalid API URL %q", apiURL)
	}
	if u.Scheme == "http" && !isLocalHost(u.Hostname()) {
		return nil, ErrInsecureURL
	}
	if !strings.HasPrefix(token, "cdt_") {
		return nil, errors.New("mcp: CD_MCP_TOKEN must be a CyberDitto API token (cdt_…); create one in the console under Settings → API tokens")
	}
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{base: u, token: token, http: hc}, nil
}

func isLocalHost(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// get fetches path (already validated) and returns the body as text.
func (c *Client) get(ctx context.Context, path string, query url.Values) (string, error) {
	u := *c.base
	u.Path = strings.TrimRight(u.Path, "/") + path
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("CyberDitto API unreachable: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResultBytes+1))
	if err != nil {
		return "", err
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return "", errors.New("the API token was rejected (expired, revoked, or its owner left the workspace)")
	case resp.StatusCode == http.StatusForbidden:
		return "", errors.New("the API token's read scope does not allow this")
	case resp.StatusCode == http.StatusNotFound:
		return "", errors.New("not found in this workspace")
	case resp.StatusCode >= 400:
		var p struct {
			Title  string `json:"title"`
			Detail string `json:"detail"`
		}
		_ = json.Unmarshal(body, &p)
		return "", fmt.Errorf("API error %d: %s %s", resp.StatusCode, p.Title, p.Detail)
	}
	if len(body) > maxResultBytes {
		return string(body[:maxResultBytes]) + "\n…[truncated: result larger than 200 KiB]", nil
	}
	var out bytes.Buffer
	if json.Indent(&out, body, "", " ") == nil {
		return out.String(), nil
	}
	return string(body), nil
}

// Tools are the read-only tools, each a single GET on the API.
func Tools(c *Client) []Tool {
	id := func(name, what string) Param {
		return Param{Name: name, Description: what + " (UUID)", Required: true, UUID: true}
	}
	get := func(path string) func(context.Context, map[string]string) (string, error) {
		return func(ctx context.Context, a map[string]string) (string, error) {
			p := path
			for k, v := range a {
				p = strings.ReplaceAll(p, "{"+k+"}", v)
			}
			return c.get(ctx, p, nil)
		}
	}
	return []Tool{
		{Name: "list_assets", Title: "List assets", Description: "Endpoints registered in the workspace.", run: get("/api/v1/assets")},
		{Name: "list_assessments", Title: "List assessments", Description: "Compliance assessments, newest first, with score and grade.", run: get("/api/v1/assessments")},
		{Name: "get_assessment", Title: "Get an assessment", Description: "One assessment with every control finding and its evidence.",
			Params: []Param{id("assessment_id", "Assessment ID")}, run: get("/api/v1/assessments/{assessment_id}")},
		{Name: "diff_assessments", Title: "Compare two assessments", Description: "What changed between an earlier assessment and a later one of the same asset.",
			Params: []Param{id("assessment_id", "Later assessment ID"), id("against_id", "Earlier assessment ID")},
			run: func(ctx context.Context, a map[string]string) (string, error) {
				return c.get(ctx, "/api/v1/assessments/"+a["assessment_id"]+"/diff", url.Values{"against": {a["against_id"]}})
			}},
		{Name: "list_gaps", Title: "List gaps", Description: "Failed controls mapped to ATT&CK techniques, with any emulation evidence.",
			Params: []Param{id("assessment_id", "Assessment ID")}, run: get("/api/v1/assessments/{assessment_id}/gaps")},
		{Name: "get_remediation_plan", Title: "Get a remediation plan", Description: "Ordered fixes for an assessment's failed controls.",
			Params: []Param{id("assessment_id", "Assessment ID")}, run: get("/api/v1/assessments/{assessment_id}/remediation")},
		{Name: "list_controls", Title: "List controls", Description: "The compliance control catalog (CIS / Essential Eight mappings).", run: get("/api/v1/controls")},
		{Name: "list_runs", Title: "List emulation runs", Description: "Adversary-emulation runs on lab twins, with status and outcomes.", run: get("/api/v1/runs")},
		{Name: "get_run", Title: "Get an emulation run", Description: "One run with preflight checks and per-test outcomes.",
			Params: []Param{id("run_id", "Run ID")}, run: get("/api/v1/runs/{run_id}")},
		{Name: "list_twins", Title: "List twins", Description: "Lab twins built from asset snapshots and their state.", run: get("/api/v1/twins")},
		{Name: "get_twin", Title: "Get a twin", Description: "One lab twin.", Params: []Param{id("twin_id", "Twin ID")}, run: get("/api/v1/twins/{twin_id}")},
		{Name: "search_catalog", Title: "Search the ATT&CK test catalog",
			Description: "Pinned Atomic Red Team tests and scenarios. Optional query matches technique ID, name or tactic.",
			Params:      []Param{{Name: "query", Description: "e.g. T1059.001 or 'credential'"}},
			run: func(ctx context.Context, a map[string]string) (string, error) {
				return searchCatalog(ctx, c, a["query"])
			}},
	}
}

// searchCatalog filters the catalog locally so a broad listing doesn't
// flood the client's context.
func searchCatalog(ctx context.Context, c *Client, query string) (string, error) {
	body, err := c.get(ctx, "/api/v1/attack/catalog", nil)
	if err != nil {
		return "", err
	}
	var cat struct {
		Commit    string           `json:"commit"`
		Verified  bool             `json:"verified"`
		Tests     []map[string]any `json:"tests"`
		Scenarios []map[string]any `json:"scenarios"`
	}
	if err := json.Unmarshal([]byte(body), &cat); err != nil {
		return "", errors.New("unexpected catalog response")
	}
	q := strings.ToLower(query)
	match := func(m map[string]any) bool {
		if q == "" {
			return true
		}
		b, _ := json.Marshal(m)
		return strings.Contains(strings.ToLower(string(b)), q)
	}
	tests := []map[string]any{}
	for _, t := range cat.Tests {
		if match(t) && len(tests) < 25 {
			tests = append(tests, t)
		}
	}
	scenarios := []map[string]any{}
	for _, s := range cat.Scenarios {
		if match(s) {
			scenarios = append(scenarios, s)
		}
	}
	out, _ := json.MarshalIndent(map[string]any{
		"catalog_commit": cat.Commit, "verified": cat.Verified, "tests": tests, "scenarios": scenarios,
		"note": "Tests run only on a lab twin, after an approver approves the run in the CyberDitto console.",
	}, "", " ")
	return string(out), nil
}
