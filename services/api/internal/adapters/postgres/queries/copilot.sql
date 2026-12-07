-- name: InsertCopilotThread :one
INSERT INTO copilot_threads (workspace_id, user_id, title)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetCopilotThread :one
SELECT * FROM copilot_threads WHERE id = $1 AND workspace_id = $2;

-- name: ListCopilotThreads :many
SELECT * FROM copilot_threads
WHERE workspace_id = $1 AND user_id = $2
ORDER BY updated_at DESC
LIMIT $3;

-- name: TouchCopilotThread :execrows
UPDATE copilot_threads SET updated_at = $3 WHERE id = $1 AND workspace_id = $2;

-- name: InsertCopilotMessage :one
INSERT INTO copilot_messages
    (workspace_id, thread_id, role, content, intent, confidence, evidence, tool_trace, meta,
     model, prompt_tokens, completion_tokens)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: ListCopilotMessages :many
SELECT * FROM copilot_messages
WHERE thread_id = $1 AND workspace_id = $2
ORDER BY created_at, id;

-- name: SumCopilotTokensSince :one
SELECT COALESCE(SUM(prompt_tokens + completion_tokens), 0)::bigint AS total
FROM copilot_messages
WHERE workspace_id = $1 AND created_at >= $2;

-- name: InsertCopilotApproval :one
INSERT INTO copilot_approvals (workspace_id, thread_id, message_id, requested_by, status, proposal)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetCopilotApproval :one
SELECT * FROM copilot_approvals WHERE id = $1 AND workspace_id = $2;

-- name: ListCopilotApprovalsForThread :many
SELECT * FROM copilot_approvals
WHERE thread_id = $1 AND workspace_id = $2
ORDER BY created_at, id;

-- Conditional on status = 'pending', so two approvers acting at once can't
-- both decide the same request.
-- name: DecideCopilotApproval :one
UPDATE copilot_approvals
SET status = $3, decided_by = $4, decided_at = $5, decision_note = $6
WHERE id = $1 AND workspace_id = $2 AND status = 'pending'
RETURNING *;

-- name: SetCopilotApprovalRun :execrows
UPDATE copilot_approvals SET run_id = $3
WHERE id = $1 AND workspace_id = $2 AND status = 'approved';

-- name: InsertAPIToken :one
INSERT INTO api_tokens (workspace_id, user_id, name, token_hash, scope, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetAPITokenByHash :one
SELECT * FROM api_tokens WHERE token_hash = $1;

-- name: ListAPITokensForUser :many
SELECT * FROM api_tokens WHERE user_id = $1 ORDER BY created_at DESC;

-- name: RevokeAPIToken :execrows
UPDATE api_tokens SET revoked_at = COALESCE(revoked_at, $3)
WHERE id = $1 AND user_id = $2;

-- name: TouchAPIToken :exec
UPDATE api_tokens SET last_used_at = $2 WHERE id = $1;
