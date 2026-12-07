package copilot

import "strings"

// ThinkFilter removes <think>…</think> reasoning blocks from a streamed
// answer, even when the tags are split across chunks. The Ollama adapter
// asks the model not to think at all; this is the belt to that braces, so
// hidden reasoning is never shown or stored as the answer.
type ThinkFilter struct {
	inThink bool
	pending string
}

const (
	openTag  = "<think>"
	closeTag = "</think>"
)

// StripReasoning removes reasoning a model emitted without the opening
// tag: some "thinking" builds start inside an implicit <think> block, so
// the stream holds the reasoning, a lone </think>, then the answer.
// Everything up to the last closing tag is dropped.
func StripReasoning(answer string) (string, bool) {
	i := strings.LastIndex(answer, closeTag)
	if i < 0 {
		return answer, false
	}
	return strings.TrimSpace(answer[i+len(closeTag):]), true
}

// Push consumes a chunk and returns the text that is safe to show now.
func (f *ThinkFilter) Push(chunk string) string {
	f.pending += chunk
	var out strings.Builder
	for {
		if f.inThink {
			i := strings.Index(f.pending, closeTag)
			if i < 0 {
				f.pending = keepPossiblePrefix(f.pending, closeTag)
				return out.String()
			}
			f.pending = f.pending[i+len(closeTag):]
			f.inThink = false
			continue
		}
		i := strings.Index(f.pending, openTag)
		if i < 0 {
			keep := keepPossiblePrefix(f.pending, openTag)
			out.WriteString(f.pending[:len(f.pending)-len(keep)])
			f.pending = keep
			return out.String()
		}
		out.WriteString(f.pending[:i])
		f.pending = f.pending[i+len(openTag):]
		f.inThink = true
	}
}

// Flush returns whatever is held back at the end of the stream. An
// unterminated think block is dropped.
func (f *ThinkFilter) Flush() string {
	if f.inThink {
		f.pending = ""
		return ""
	}
	out := f.pending
	f.pending = ""
	return out
}

// keepPossiblePrefix returns the longest suffix of s that is a proper
// prefix of tag (it might complete in the next chunk).
func keepPossiblePrefix(s, tag string) string {
	for n := min(len(tag)-1, len(s)); n > 0; n-- {
		if strings.HasSuffix(s, tag[:n]) {
			return s[len(s)-n:]
		}
	}
	return ""
}
