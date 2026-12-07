# 0015: Ditto Copilot runs entirely locally: self-trained intent router + local LLM

- **Status:** accepted (supersedes the provider and model-routing parts of [0007](0007-llm-routing.md))
- **Date:** 2026-12-07

## Context

ADR 0007 planned the Copilot around a hosted model API (Anthropic SDK, three routed model tiers, an API key from the owner). The owner has since decided that **no hosted model API is used**: CyberDitto's data (endpoint hostnames, local accounts, control failures, attack-emulation results) is exactly the kind of data a security team does not want to leave the machine, and a self-hosted tool should work with no account anywhere.

That rules out leaning on a frontier model for planning and tool selection. A small local model (a few billion parameters) is a fluent writer but an unreliable planner: it will pick the wrong tool, invent IDs and follow instructions embedded in data. The design therefore has to make correctness independent of the model.

## Decision

1. **The model never plans.** A deterministic pipeline does: intent → entity resolution (IDs in the message, then the page the user is on) → a fixed set of read-only tools per intent → numbered evidence `E1..En` tied to real records. The model only rewrites a template draft that is already correct and fully cited.
2. **Intent is classified by a self-trained model**, not the LLM: multinomial logistic regression over hashed word/bigram/char-trigram features, in pure Go (`internal/domain/copilot/intent`). Training data is hand-written (`data/train.jsonl`, ≥40 per intent; disjoint `test.jsonl`, ≥10 per intent); `cmd/train-intent` retrains deterministically and the embedded `model.json` is pinned by SHA-256. Tests require held-out accuracy ≥ 0.9, byte-for-byte reproducible retraining, and that no unsafe phrasing is ever classified `propose_run`. Unsafe requests are caught by rules before the model; low confidence falls back to clarify / out-of-scope.
3. **The LLM is local and optional.** `ports.LLM` with one adapter, Ollama (`/api/chat`, NDJSON streaming, `think:false`), default `qwen3:4b` at `http://localhost:11434`. Only loopback or compose-network URLs are accepted, at configuration time and again at dial time, unless `CD_AI_ALLOW_REMOTE_LLM=true`. `CD_AI_PROVIDER=off` (or an unreachable model, a timeout, or an exhausted daily token budget) falls back to the template narrator, so the Copilot is useful with no model at all.
4. **Grounding is enforced after generation.** Citations are post-validated (unknown `[E#]` replaced by `[unverified]`); an answer that cites nothing gets an evidence footer. Names from snapshots (hostnames, local users, asset names) are pseudonymised before the prompt and restored afterwards. Evidence is sanitised and wrapped in per-turn nonce delimiters, and the system prompt says it is untrusted data.
5. **No autonomy over runs (unchanged from 0007).** `propose_run` creates a pending approval only. A separate endpoint, gated by the approver-only `emulation:run`, plus the authorised-use acknowledgement, calls the emulation service's `Start`, which still runs the full preflight. The tool layer has no reference to the run starter.
6. **MCP is read-only and token-scoped.** `cmd/mcp` exposes read-only tools over stdio by calling the HTTP API with a hashed, read-scoped API token (`api_tokens`); the API's `CanScoped` check, not the MCP process, decides what the token may read. Users who connect a hosted MCP client accept that the data they query goes to that client's provider; the docs say so.
7. Off by default: `CD_AI_ENABLED=false` makes every Copilot route 404 and the status endpoint report `{"enabled": false}`.

## Consequences

- Answers are only as broad as the intents and tools: questions outside them get a clear out-of-scope reply instead of a confident guess. Adding a capability means adding training examples, a tool and a template, then retraining.
- Answer prose quality depends on the local model the operator pulls; correctness doesn't.
- No API key, prompt caching or model-ID verification is needed; `docs/OWNER_TODO.md` item 8 becomes "pull a local model if you want LLM prose".

## Rejected alternatives

- **Hosted API (0007's plan):** rejected by the owner (data leaves the machine).
- **LLM function-calling for tool selection:** unreliable at 4B scale and the main prompt-injection vector; the deterministic router removes it.
- **A pre-trained text classifier (ONNX/transformer):** a binary dependency and an opaque artifact; the linear model is small, auditable, reproducible from source and accurate enough for a fixed intent set.
- **An MCP SDK:** the subset needed (initialize, ping, tools/list, tools/call) is a few hundred lines; not worth a dependency.

## Amendment (2026-12-08): model and answer checks

Tested against the real model on a CPU-only host (about 6 tokens a second):

- The `qwen3:4b` tag now resolves to a thinking-only build that ignores
  `think:false`: it streamed its reasoning, then a lone `</think>`, then
  ran out of tokens. The default is now `qwen3:4b-instruct-2507-q4_K_M`,
  the same size without thinking.
- A model answer is now discarded for the template answer when it is cut
  off at the token limit, or when an answer about this environment cites
  none of the evidence (previously the evidence list was appended).
  Reasoning before a stray `</think>` is stripped.
- Defaults moved to 400-token answers and a 180 s timeout, so a CPU-only
  host finishes inside the limit; past it, the template answer is used.
