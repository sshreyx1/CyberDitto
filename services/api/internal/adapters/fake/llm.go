package fake

import (
	"context"
	"fmt"
	"sync"

	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// LLM is a scripted ports.LLM for tests and evals: it records every
// request (so tests can inspect exactly what a model would have seen) and
// streams a reply in small chunks.
type LLM struct {
	mu sync.Mutex
	// Reply computes the answer from the request; nil echoes the draft's
	// first line with a citation of E1.
	Reply func(req ports.ChatRequest) string
	// Fail makes Chat and Ping fail as an unreachable model would.
	Fail                           bool
	PromptTokens, CompletionTokens int
	requests                       []ports.ChatRequest
}

func (l *LLM) Provider() string { return "fake" }
func (l *LLM) Model() string    { return "fake-narrator" }

func (l *LLM) Chat(ctx context.Context, req ports.ChatRequest, onToken func(string) error) (ports.ChatResult, error) {
	l.mu.Lock()
	l.requests = append(l.requests, req)
	fail, reply := l.Fail, l.Reply
	pt, ct := l.PromptTokens, l.CompletionTokens
	l.mu.Unlock()
	if fail {
		return ports.ChatResult{}, fmt.Errorf("%w: fake model is down", ports.ErrLLMUnavailable)
	}
	text := "Here is what the evidence shows [E1]."
	if reply != nil {
		text = reply(req)
	}
	r := []rune(text)
	for i := 0; i < len(r); i += 7 {
		if err := ctx.Err(); err != nil {
			return ports.ChatResult{}, err
		}
		if err := onToken(string(r[i:min(i+7, len(r))])); err != nil {
			return ports.ChatResult{Content: text}, err
		}
	}
	if pt == 0 {
		pt = 100
	}
	if ct == 0 {
		ct = len(r) / 4
	}
	return ports.ChatResult{Content: text, Model: l.Model(), PromptTokens: pt, CompletionTokens: ct}, nil
}

func (l *LLM) Ping(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.Fail {
		return fmt.Errorf("%w: fake model is down", ports.ErrLLMUnavailable)
	}
	return nil
}

// Requests returns every request seen so far.
func (l *LLM) Requests() []ports.ChatRequest {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]ports.ChatRequest(nil), l.requests...)
}
