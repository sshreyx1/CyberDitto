package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// fakeOllama speaks /api/chat's NDJSON stream and /api/tags.
func fakeOllama(t *testing.T, lines []string, check func(chatRequest)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/chat":
			var req chatRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode request: %v", err)
			}
			if check != nil {
				check(req)
			}
			w.Header().Set("Content-Type", "application/x-ndjson")
			for _, l := range lines {
				fmt.Fprintln(w, l)
				w.(http.Flusher).Flush()
			}
		case "/api/tags":
			fmt.Fprint(w, `{"models":[{"name":"qwen3:4b-instruct-2507-q4_K_M","model":"qwen3:4b-instruct-2507-q4_K_M"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
}

func chunk(content string) string {
	return fmt.Sprintf(`{"model":"qwen3:4b-instruct-2507-q4_K_M","created_at":"2026-12-07T00:00:00Z","message":{"role":"assistant","content":%q},"done":false}`, content)
}

const doneLine = `{"model":"qwen3:4b-instruct-2507-q4_K_M","created_at":"2026-12-07T00:00:01Z","message":{"role":"assistant","content":""},"done":true,"done_reason":"stop","total_duration":123,"prompt_eval_count":321,"eval_count":12}`

func TestChatStreamsTokensAndCounts(t *testing.T) {
	srv := fakeOllama(t, []string{chunk("Your score "), chunk("is 80 [E1]."), doneLine}, func(req chatRequest) {
		if !req.Stream || req.Think || req.Model != "qwen3:4b-instruct-2507-q4_K_M" {
			t.Errorf("request = stream %v think %v model %q; want stream, no think, qwen3:4b-instruct-2507-q4_K_M", req.Stream, req.Think, req.Model)
		}
		if len(req.Messages) != 2 || req.Messages[0].Role != "system" {
			t.Errorf("messages = %+v", req.Messages)
		}
		if req.Options.NumPredict != 256 {
			t.Errorf("num_predict = %d", req.Options.NumPredict)
		}
	})
	defer srv.Close()
	c, err := New(Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	res, err := c.Chat(context.Background(), ports.ChatRequest{
		Messages:  []copilot.ChatMessage{{Role: "system", Content: "s"}, {Role: "user", Content: "u"}},
		MaxTokens: 256,
	}, func(tok string) error { got = append(got, tok); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "|") != "Your score |is 80 [E1]." || res.Content != "Your score is 80 [E1]." {
		t.Fatalf("tokens %q, content %q", got, res.Content)
	}
	if res.PromptTokens != 321 || res.CompletionTokens != 12 || res.Model != "qwen3:4b-instruct-2507-q4_K_M" {
		t.Fatalf("result = %+v", res)
	}
}

func TestChatErrorsAreUnavailable(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"error line": func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintln(w, chunk("par"))
			fmt.Fprintln(w, `{"error":"model crashed"}`)
		},
		"not found": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error":"model 'qwen3:4b-instruct-2507-q4_K_M' not found"}`)
		},
		"truncated": func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, chunk("half")) },
		"garbage":   func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "<html>") },
	}
	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(h)
			defer srv.Close()
			c, _ := New(Config{URL: srv.URL})
			_, err := c.Chat(context.Background(), ports.ChatRequest{}, func(string) error { return nil })
			if !errors.Is(err, ports.ErrLLMUnavailable) {
				t.Fatalf("err = %v, want ErrLLMUnavailable", err)
			}
		})
	}
	// Nothing listening.
	c, _ := New(Config{URL: "http://127.0.0.1:1"})
	if _, err := c.Chat(context.Background(), ports.ChatRequest{}, func(string) error { return nil }); !errors.Is(err, ports.ErrLLMUnavailable) {
		t.Fatalf("unreachable server: err = %v", err)
	}
}

func TestChatStopsWhenCallbackFails(t *testing.T) {
	srv := fakeOllama(t, []string{chunk("a"), chunk("b"), doneLine}, nil)
	defer srv.Close()
	c, _ := New(Config{URL: srv.URL})
	stop := errors.New("client went away")
	_, err := c.Chat(context.Background(), ports.ChatRequest{}, func(string) error { return stop })
	if !errors.Is(err, stop) {
		t.Fatalf("err = %v", err)
	}
}

func TestPing(t *testing.T) {
	srv := fakeOllama(t, nil, nil)
	defer srv.Close()
	c, _ := New(Config{URL: srv.URL})
	if err := c.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	c2, _ := New(Config{URL: srv.URL, Model: "llama9:1b"})
	if err := c2.Ping(context.Background()); !errors.Is(err, ports.ErrLLMUnavailable) {
		t.Fatalf("missing model: err = %v", err)
	}
}

func TestValidateURL(t *testing.T) {
	ok := []string{
		"http://localhost:11434", "http://127.0.0.1:11434", "http://[::1]:11434",
		"http://ollama:11434", "http://host.docker.internal:11434", "https://localhost/",
	}
	for _, u := range ok {
		if _, err := ValidateURL(u, false); err != nil {
			t.Errorf("%s rejected: %v", u, err)
		}
	}
	bad := []string{
		"http://api.example.com", "https://8.8.8.8:11434", "http://10.0.0.5:11434",
		"ftp://localhost", "http://user:pw@localhost:11434", "localhost:11434", "http://",
	}
	for _, u := range bad {
		if _, err := ValidateURL(u, false); err == nil {
			t.Errorf("%s accepted", u)
		}
	}
	if _, err := ValidateURL("http://api.example.com", true); err != nil {
		t.Errorf("explicit override refused: %v", err)
	}
	if _, err := New(Config{URL: "http://api.example.com"}); !errors.Is(err, ErrRemoteURL) {
		t.Errorf("New with a remote URL: err = %v", err)
	}
}

// TestDialerRefusesPublicAddresses: even a URL that passed validation
// can't connect to a public address (192.0.2.0/24 is TEST-NET-1; the
// dialer refuses it before any packet is sent).
func TestDialerRefusesPublicAddresses(t *testing.T) {
	hc := &http.Client{Transport: newTransport(false)}
	_, err := hc.Get("http://192.0.2.1:11434/api/tags")
	if err == nil || !strings.Contains(err.Error(), "refusing to connect") {
		t.Fatalf("err = %v, want a refusal", err)
	}
}

func TestKeepAliveIsConfigurable(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			KeepAlive string `json:"keep_alive"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = append(got, body.KeepAlive)
	}))
	defer srv.Close()
	for _, tc := range []struct {
		in   time.Duration
		want string
	}{{0, "30m0s"}, {5 * time.Minute, "5m0s"}} {
		c, err := New(Config{URL: srv.URL, KeepAlive: tc.in, HTTPClient: srv.Client()})
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Warm(context.Background()); err != nil {
			t.Fatal(err)
		}
		if g := got[len(got)-1]; g != tc.want {
			t.Errorf("KeepAlive %v: sent %q, want %q", tc.in, g, tc.want)
		}
	}
}
