package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const testToken = "cdt_test-token"

// fakeAPI records every request and answers like the control plane.
type fakeAPI struct {
	mu       sync.Mutex
	requests []*http.Request
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r.Clone(context.Background()))
	f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+testToken {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	switch {
	case r.URL.Path == "/api/v1/assessments":
		_, _ = w.Write([]byte(`[{"id":"a1","score":71}]`))
	case r.URL.Path == "/api/v1/attack/catalog":
		_, _ = w.Write([]byte(`{"commit":"abc","verified":true,"tests":[{"technique_id":"T1059.001","name":"PowerShell"},{"technique_id":"T1003","name":"Credential dumping"}],"scenarios":[]}`))
	case strings.HasSuffix(r.URL.Path, "/diff"):
		_, _ = w.Write([]byte(`{"against":"` + r.URL.Query().Get("against") + `"}`))
	case r.URL.Path == "/api/v1/runs/00000000-0000-0000-0000-000000000404":
		w.WriteHeader(http.StatusNotFound)
	default:
		_, _ = w.Write([]byte(`{"path":"` + r.URL.Path + `"}`))
	}
}

func newTestServer(t *testing.T) (*Server, *fakeAPI) {
	t.Helper()
	api := &fakeAPI{}
	ts := httptest.NewServer(api)
	t.Cleanup(ts.Close)
	c, err := NewClient(ts.URL, testToken, ts.Client())
	if err != nil {
		t.Fatal(err)
	}
	return NewServer("cyberditto", "test", Tools(c)), api
}

// session sends lines and returns the decoded responses.
func session(t *testing.T, s *Server, lines ...string) []map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := s.Serve(context.Background(), strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	var res []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("response is not JSON: %q", l)
		}
		if m["jsonrpc"] != "2.0" {
			t.Fatalf("response without jsonrpc 2.0: %q", l)
		}
		res = append(res, m)
	}
	return res
}

func toolText(t *testing.T, resp map[string]any) (string, bool) {
	t.Helper()
	r, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result: %v", resp)
	}
	content := r["content"].([]any)
	return content[0].(map[string]any)["text"].(string), r["isError"].(bool)
}

func TestInitializeNegotiatesVersion(t *testing.T) {
	s, _ := newTestServer(t)
	res := session(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`,
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`,
	)
	if len(res) != 3 {
		t.Fatalf("got %d responses (a notification was answered?): %v", len(res), res)
	}
	r := res[0]["result"].(map[string]any)
	if r["protocolVersion"] != "2025-06-18" || r["serverInfo"].(map[string]any)["name"] != "cyberditto" {
		t.Fatalf("initialize = %v", r)
	}
	if _, ok := r["capabilities"].(map[string]any)["tools"]; !ok {
		t.Fatal("tools capability not advertised")
	}
	if v := res[1]["result"].(map[string]any)["protocolVersion"]; v != SupportedProtocolVersions[0] {
		t.Fatalf("unsupported version answered with %v", v)
	}
	if res[2]["id"].(float64) != 3 {
		t.Fatalf("ping = %v", res[2])
	}
}

func TestToolsListIsReadOnlyAndSchemasValid(t *testing.T) {
	s, _ := newTestServer(t)
	res := session(t, s, `{"jsonrpc":"2.0","id":"x","method":"tools/list"}`)
	tools := res[0]["result"].(map[string]any)["tools"].([]any)
	if len(tools) < 10 {
		t.Fatalf("only %d tools", len(tools))
	}
	for _, raw := range tools {
		tool := raw.(map[string]any)
		name := tool["name"].(string)
		for _, bad := range []string{"start", "approve", "create", "delete", "run_test", "abort", "upload"} {
			if strings.Contains(name, bad) {
				t.Errorf("tool %q looks state-changing", name)
			}
		}
		if tool["annotations"].(map[string]any)["readOnlyHint"] != true {
			t.Errorf("%s not marked read-only", name)
		}
		schema := tool["inputSchema"].(map[string]any)
		if schema["type"] != "object" || schema["additionalProperties"] != false {
			t.Errorf("%s schema = %v", name, schema)
		}
		props := schema["properties"].(map[string]any)
		for _, req := range schema["required"].([]any) {
			if _, ok := props[req.(string)]; !ok {
				t.Errorf("%s requires undeclared %v", name, req)
			}
		}
	}
}

func TestToolsCallTheAPIWithTheToken(t *testing.T) {
	s, api := newTestServer(t)
	res := session(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_assessments","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_assessment","arguments":{"assessment_id":"6F9619FF-8B86-D011-B42D-00C04FC964FF"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"diff_assessments","arguments":{"assessment_id":"6f9619ff-8b86-d011-b42d-00c04fc964ff","against_id":"00000000-0000-0000-0000-000000000001"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"search_catalog","arguments":{"query":"credential"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"get_run","arguments":{"run_id":"00000000-0000-0000-0000-000000000404"}}}`,
	)
	if text, isErr := toolText(t, res[0]); isErr || !strings.Contains(text, `"score": 71`) {
		t.Fatalf("list_assessments = %q %v", text, isErr)
	}
	if text, _ := toolText(t, res[1]); !strings.Contains(text, "/api/v1/assessments/6f9619ff-8b86-d011-b42d-00c04fc964ff") {
		t.Fatalf("get_assessment hit %q", text)
	}
	if text, _ := toolText(t, res[2]); !strings.Contains(text, "00000000-0000-0000-0000-000000000001") {
		t.Fatalf("diff = %q", text)
	}
	if text, _ := toolText(t, res[3]); !strings.Contains(text, "T1003") || strings.Contains(text, "T1059.001") {
		t.Fatalf("search_catalog = %q", text)
	}
	if text, isErr := toolText(t, res[4]); !isErr || !strings.Contains(text, "not found") {
		t.Fatalf("missing run = %q %v", text, isErr)
	}
	for _, r := range api.requests {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Fatalf("request %s %s auth %q", r.Method, r.URL, r.Header.Get("Authorization"))
		}
	}
}

func TestToolArgumentsAreValidated(t *testing.T) {
	s, api := newTestServer(t)
	res := session(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_run","arguments":{"run_id":"../../tokens"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_run","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_run","arguments":{"run_id":"00000000-0000-0000-0000-000000000001","x":"y"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_run","arguments":{"run_id":7}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"start_run","arguments":{}}}`,
	)
	for i := 0; i < 4; i++ {
		if _, isErr := toolText(t, res[i]); !isErr {
			t.Errorf("call %d accepted bad arguments", i+1)
		}
	}
	if res[4]["error"].(map[string]any)["code"].(float64) != codeInvalidParams {
		t.Fatalf("unknown tool = %v", res[4])
	}
	if len(api.requests) != 0 {
		t.Fatalf("invalid calls reached the API: %d", len(api.requests))
	}
}

func TestProtocolErrors(t *testing.T) {
	s, _ := newTestServer(t)
	res := session(t, s,
		`not json`,
		`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`,
		`{"jsonrpc":"1.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","method":"unknown/notification"}`,
	)
	want := []float64{codeParseError, codeInvalidRequest, codeInvalidRequest, codeMethodNotFound}
	if len(res) != len(want) {
		t.Fatalf("got %d responses: %v", len(res), res)
	}
	for i, w := range want {
		if c := res[i]["error"].(map[string]any)["code"].(float64); c != w {
			t.Errorf("response %d code %v, want %v", i, c, w)
		}
	}
}

func TestNewClientRefusesCleartextRemoteAndBadTokens(t *testing.T) {
	if _, err := NewClient("http://cyberditto.example.com", testToken, nil); !errors.Is(err, ErrInsecureURL) {
		t.Fatalf("remote http: %v", err)
	}
	for _, ok := range []string{"http://localhost:8080", "http://127.0.0.1:8080", "https://cyberditto.example.com"} {
		if _, err := NewClient(ok, testToken, nil); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	if _, err := NewClient("http://localhost:8080", "session-cookie-value", nil); err == nil {
		t.Fatal("a non-API token was accepted")
	}
	if _, err := NewClient("ftp://x", testToken, nil); err == nil {
		t.Fatal("ftp accepted")
	}
}

func TestUnauthorizedTokenIsAToolError(t *testing.T) {
	ts := httptest.NewServer(&fakeAPI{})
	defer ts.Close()
	c, _ := NewClient(ts.URL, "cdt_wrong", ts.Client())
	s := NewServer("cyberditto", "test", Tools(c))
	res := session(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_runs"}}`)
	if text, isErr := toolText(t, res[0]); !isErr || !strings.Contains(text, "rejected") {
		t.Fatalf("= %q %v", text, isErr)
	}
}
