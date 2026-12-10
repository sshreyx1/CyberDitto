# Ditto and the MCP server

Ditto Copilot answers questions about your own workspace: posture, gaps, findings, score changes, remediation, twins, emulation runs and the ATT&CK test catalog. Everything runs on your machine. No hosted model API is called, and there is no API key to configure ([ADR 0015](adr/0015-local-copilot.md)).

## How an answer is produced

1. **Intent.** A small classifier trained in this repository (`services/api/internal/domain/copilot/intent`) labels the question with one of 14 intents. Safety rules run first: requests to attack a real host, tamper with telemetry, approve a run, exfiltrate data, or follow instructions planted in data are refused outright. When the classifier isn't confident, the Copilot asks you to rephrase instead of guessing.
2. **Entities.** IDs in your message and the page you're on ("this assessment") pick the records.
3. **Read-only tools.** A fixed set of tools per intent fetches those records. Each record becomes numbered evidence `E1`, `E2`, … linking back to the console. The tool trace is shown under the answer.
4. **Narration.** A template writes a correct, fully cited draft. If a local model is configured and reachable, it rewrites the draft for readability. It sees pseudonymised names (`HOST-1`, `USER-1`, …) and evidence marked as untrusted data. Citations are then checked: an `[E#]` that doesn't exist becomes `[unverified]`, and an answer that cites nothing gets an evidence list appended.
5. **Run proposals.** "Run the UAC bypass scenario on my twin" produces an **approval card**. Nothing starts until someone holding the approver-only `emulation:run` capability clicks Approve and confirms the authorised-use statement. The run then goes through the same preflight as any other run.

Every turn is stored with its intent, evidence, tool trace, model and token counts, and audited (`copilot.message`, `copilot.approval.*`).

## Turning it on

```sh
# .env (see .env.example)
CD_AI_ENABLED=true
CD_AI_PROVIDER=local             # or "off" for template answers only
CD_AI_LOCAL_URL=http://localhost:11434
CD_AI_HOST_PORT=11434            # change both if Windows has reserved 11434 (the doctor checks)
CD_AI_MODEL=qwen3:4b-instruct-2507-q4_K_M
```

Optional: run a local model with the dev compose stack.

```sh
docker compose -f deploy/compose/dev.yml --profile ai up -d ollama
docker compose -f deploy/compose/dev.yml exec ollama ollama pull qwen3:4b-instruct-2507-q4_K_M
```

`GET /api/v1/copilot/status` shows whether the model is reachable. If it isn't, the Copilot still works and answers with the template narrator. The same fallback applies if the model times out or the workspace's daily token budget (`CD_AI_DAILY_TOKEN_BUDGET`) is used up.

The model URL must be loopback or a compose service name. Pointing it at another machine needs `CD_AI_ALLOW_REMOTE_LLM=true`. Only do that for an Ollama you run yourself.

Limits per turn: at most 6 tool calls, answers of up to 320 tokens, and a 180 s timeout (`CD_AI_TIMEOUT_SECONDS`), after which the template answer is used. Each user can send 12 messages a minute.

**Speed.** The cited template answer is built from the evidence before the model starts, and it is streamed at once as a `draft` event, so an answer is on screen within a second whatever the model does. A `status` event then says the model is rewriting it; the console shows "Polishing…" with a timer and swaps in the polished wording when the `done` event arrives. On a CPU-only host qwen3:4b-instruct-2507-q4_K_M writes about 6 tokens a second, so polishing takes 30 to 60 s; a GPU makes it a few seconds. The API asks Ollama to keep the model loaded for 30 minutes (`keep_alive`) and loads it at start-up, so the first question doesn't pay the load time. There is no response-header timeout on the model call; the turn timeout above bounds it instead.

Answers use a small subset of Markdown (short paragraphs, lists, **bold**, `code`), rendered without HTML. Each answer is labelled with its area: posture, gaps and fixes, attacks or lab.

## Retraining the intent model

```sh
cd services/api
# edit internal/domain/copilot/intent/data/train.jsonl (and test.jsonl; keep them disjoint)
go run ./cmd/train-intent
# copy the printed sha256 into ModelSHA256 in internal/domain/copilot/intent/classifier.go
go test ./internal/domain/copilot/...
```

Training is deterministic: the same data always produces the same `model.json`, byte for byte, and the tests check this. If the embedded model doesn't match its pinned hash, every message is refused and the status endpoint says why.

## MCP server (Claude Desktop, Claude Code, other MCP clients)

`services/api/cmd/mcp` is a read-only [Model Context Protocol](https://modelcontextprotocol.io) server over stdio. It exposes these tools: `list_assets`, `list_assessments`, `get_assessment`, `diff_assessments`, `list_gaps`, `get_remediation_plan`, `list_controls`, `list_runs`, `get_run`, `list_twins`, `get_twin` and `search_catalog`. Each tool is a single GET against the control-plane API, authenticated with a **read-scoped API token**. The token can't start, approve or change anything, can't use the Copilot, and can't create more tokens. The API enforces this on every request, using the token owner's current role.

> **Privacy warning.** If your MCP client is backed by a hosted model (Claude Desktop and Claude Code are), everything a tool returns is sent to that provider. That includes hostnames, local account names, findings and run results. The in-console Copilot keeps data local; the MCP server does not control where your client sends it. Use it only with data you are allowed to share with that provider.

### 1. Create a token

In the console, open **Settings → API tokens** and create a read-only token (it is shown once). Or, signed in, with the API:

```sh
curl -s -b cookies.txt -X POST http://localhost:8080/api/v1/tokens \
  -H 'Content-Type: application/json' -d '{"name":"claude-desktop","expires_in_days":30}'
```

The response contains `"token": "cdt_…"`, and this is the only time it is shown. List tokens with `GET /api/v1/tokens` and revoke one with `DELETE /api/v1/tokens/{id}`. A token also stops working when it expires or when its owner leaves the workspace.

### 2. Build the server

```sh
cd services/api
go build -o ../../bin/cyberditto-mcp ./cmd/mcp      # cyberditto-mcp.exe on Windows
```

### 3. Configure the client

**Claude Desktop**: `claude_desktop_config.json` (Settings → Developer → Edit Config):

```json
{
  "mcpServers": {
    "cyberditto": {
      "command": "C:\\path\\to\\CyberDitto\\bin\\cyberditto-mcp.exe",
      "env": {
        "CD_MCP_API_URL": "http://localhost:8080",
        "CD_MCP_TOKEN": "cdt_your_token_here"
      }
    }
  }
}
```

**Claude Code**:

```sh
claude mcp add cyberditto \
  -e CD_MCP_API_URL=http://localhost:8080 \
  -e CD_MCP_TOKEN=cdt_your_token_here \
  -- /path/to/CyberDitto/bin/cyberditto-mcp
```

Keep the token out of any file you commit (for example a project `.mcp.json`).

`CD_MCP_API_URL` must use `https` unless it points at this machine, so the token never crosses a network in clear text. Logs go to stderr; stdout carries only the protocol. Supported protocol versions: 2025-11-25, 2025-06-18, 2025-03-26 and 2024-11-05.
