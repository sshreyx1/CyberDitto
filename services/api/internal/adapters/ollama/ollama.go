// Package ollama is the ports.LLM adapter for a local Ollama server
// (docs/adr/0015). It speaks Ollama's native /api/chat streaming protocol
// (newline-delimited JSON) and refuses, by default, to talk to anything
// that isn't on this machine or the compose network: the Copilot must
// never send workspace data to the internet.
package ollama

import (
	"bufio"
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
	"syscall"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// Defaults (docs/adr/0015). qwen3:4b-instruct-2507 is Apache-2.0 and runs on a laptop
// CPU. It is the non-thinking build: the plain qwen3:4b tag now points at a
// thinking-only model that ignores think=false.
const (
	DefaultURL   = "http://localhost:11434"
	DefaultModel = "qwen3:4b-instruct-2507-q4_K_M"
)

// Config configures the adapter.
type Config struct {
	URL   string
	Model string
	// AllowRemote permits a URL that isn't loopback or a compose service
	// name. Off by default; turning it on is an explicit operator choice.
	AllowRemote bool
	// KeepAlive is how long Ollama keeps the model loaded after a
	// request. Zero means DefaultKeepAlive. A short hold frees the
	// model's memory sooner on a machine that also runs twins.
	KeepAlive time.Duration
	// HTTPClient overrides the client (tests). When nil, a client whose
	// dialer refuses non-local addresses is used unless AllowRemote.
	HTTPClient *http.Client
}

// Client is the adapter.
type Client struct {
	base  *url.URL
	model string
	http  *http.Client
	keep  string
}

// ErrRemoteURL is returned for a URL that would leave the machine.
var ErrRemoteURL = errors.New("ollama: URL is not loopback or a compose service name; set CD_AI_ALLOW_REMOTE_LLM=true to allow it")

// New validates cfg and returns a client.
func New(cfg Config) (*Client, error) {
	if cfg.URL == "" {
		cfg.URL = DefaultURL
	}
	if cfg.Model == "" {
		cfg.Model = DefaultModel
	}
	u, err := ValidateURL(cfg.URL, cfg.AllowRemote)
	if err != nil {
		return nil, err
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Transport: newTransport(cfg.AllowRemote)}
	}
	if cfg.KeepAlive <= 0 {
		cfg.KeepAlive = DefaultKeepAlive
	}
	return &Client{base: u, model: cfg.Model, http: hc, keep: cfg.KeepAlive.String()}, nil
}

// ValidateURL accepts http(s) URLs whose host is loopback, "localhost",
// host.docker.internal, or a single-label name (a compose service such as
// "ollama"), unless allowRemote.
func ValidateURL(raw string, allowRemote bool) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("ollama: invalid URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("ollama: URL scheme must be http or https, got %q", u.Scheme)
	}
	if u.User != nil {
		return nil, errors.New("ollama: URL must not contain credentials")
	}
	host := u.Hostname()
	if host == "" {
		return nil, errors.New("ollama: URL has no host")
	}
	if allowRemote || localHost(host) {
		u.Path = strings.TrimRight(u.Path, "/")
		return u, nil
	}
	return nil, ErrRemoteURL
}

func localHost(host string) bool {
	h := strings.ToLower(host)
	if h == "localhost" || h == "host.docker.internal" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}
	// A single-label name only resolves on a local network (compose
	// services, /etc/hosts); the dialer re-checks the address it gets.
	return !strings.Contains(h, ".")
}

// newTransport's dialer refuses to connect anywhere but loopback and
// private ranges, so a single-label name that resolves to a public
// address (a search-domain surprise, DNS rebinding) still can't leak.
func newTransport(allowRemote bool) *http.Transport {
	d := &net.Dialer{Timeout: 5 * time.Second}
	if !allowRemote {
		d.Control = func(network, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip == nil || !(ip.IsLoopback() || ip.IsPrivate()) {
				return fmt.Errorf("ollama: refusing to connect to non-local address %s", host)
			}
			return nil
		}
	}
	return &http.Transport{
		DialContext: d.DialContext,
		// No ResponseHeaderTimeout: on a CPU, loading the model and reading
		// the prompt can take minutes before the first byte. The caller's
		// context (the Copilot's turn timeout) bounds the whole request.
		MaxIdleConns:    4,
		IdleConnTimeout: 90 * time.Second,
	}
}

func (c *Client) Provider() string { return "local" }
func (c *Client) Model() string    { return c.model }

type chatOptions struct {
	Temperature float64 `json:"temperature"`
	NumPredict  int     `json:"num_predict,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
	// Think=false asks reasoning models (qwen3) not to emit a thinking
	// trace; the Copilot only wants the answer.
	Think   bool        `json:"think"`
	Options chatOptions `json:"options"`
	// KeepAlive keeps the model loaded between questions, so only the
	// first one after a quiet spell pays for loading it.
	KeepAlive string `json:"keep_alive,omitempty"`
}

// DefaultKeepAlive is how long the model stays loaded after a request.
const DefaultKeepAlive = 30 * time.Minute

// Warm loads the model into memory (an empty generate request), so the
// first real question doesn't wait for it. Errors are ignored by callers:
// a cold model still answers, just later.
func (c *Client) Warm(ctx context.Context) error {
	payload, _ := json.Marshal(map[string]any{"model": c.model, "keep_alive": c.keep})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base.String()+"/api/generate", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ollama: warm-up returned %d", resp.StatusCode)
	}
	return nil
}

type chatChunk struct {
	Model   string `json:"model"`
	Message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"message"`
	Done            bool   `json:"done"`
	DoneReason      string `json:"done_reason"`
	PromptEvalCount int    `json:"prompt_eval_count"`
	EvalCount       int    `json:"eval_count"`
	Error           string `json:"error"`
}

// Chat streams a completion from POST /api/chat.
func (c *Client) Chat(ctx context.Context, req ports.ChatRequest, onToken func(string) error) (ports.ChatResult, error) {
	body := chatRequest{Model: c.model, Stream: true, Think: false, KeepAlive: c.keep,
		Options: chatOptions{Temperature: req.Temperature, NumPredict: req.MaxTokens}}
	for _, m := range req.Messages {
		body.Messages = append(body.Messages, chatMessage{Role: m.Role, Content: m.Content})
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return ports.ChatResult{}, err
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base.String()+"/api/chat", bytes.NewReader(payload))
	if err != nil {
		return ports.ChatResult{}, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(hreq)
	if err != nil {
		return ports.ChatResult{}, fmt.Errorf("%w: %v", ports.ErrLLMUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return ports.ChatResult{}, fmt.Errorf("%w: ollama returned %d: %s", ports.ErrLLMUnavailable, resp.StatusCode, strings.TrimSpace(errorText(msg)))
	}

	res := ports.ChatResult{Model: c.model}
	var content strings.Builder
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	done := false
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var ch chatChunk
		if err := json.Unmarshal(line, &ch); err != nil {
			return res, fmt.Errorf("%w: malformed stream line: %v", ports.ErrLLMUnavailable, err)
		}
		if ch.Error != "" {
			return res, fmt.Errorf("%w: %s", ports.ErrLLMUnavailable, ch.Error)
		}
		if ch.Model != "" {
			res.Model = ch.Model
		}
		if ch.Message.Content != "" {
			content.WriteString(ch.Message.Content)
			if err := onToken(ch.Message.Content); err != nil {
				res.Content = content.String()
				return res, err
			}
		}
		if ch.Done {
			res.PromptTokens, res.CompletionTokens = ch.PromptEvalCount, ch.EvalCount
			res.Truncated = ch.DoneReason == "length"
			done = true
			break
		}
	}
	res.Content = content.String()
	if err := sc.Err(); err != nil {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		return res, fmt.Errorf("%w: reading stream: %v", ports.ErrLLMUnavailable, err)
	}
	if !done {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		return res, fmt.Errorf("%w: stream ended before done", ports.ErrLLMUnavailable)
	}
	return res, nil
}

func errorText(b []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(b, &e) == nil && e.Error != "" {
		return e.Error
	}
	return string(b)
}

// Ping checks GET /api/tags lists the configured model.
func (c *Client) Ping(ctx context.Context) error {
	hreq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base.String()+"/api/tags", nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(hreq)
	if err != nil {
		return fmt.Errorf("%w: %v", ports.ErrLLMUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: ollama returned %d", ports.ErrLLMUnavailable, resp.StatusCode)
	}
	var tags struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tags); err != nil {
		return fmt.Errorf("%w: decode tags: %v", ports.ErrLLMUnavailable, err)
	}
	for _, m := range tags.Models {
		if m.Name == c.model || m.Model == c.model || m.Name == c.model+":latest" {
			return nil
		}
	}
	return fmt.Errorf("%w: model %q is not pulled (run: ollama pull %s)", ports.ErrLLMUnavailable, c.model, c.model)
}
