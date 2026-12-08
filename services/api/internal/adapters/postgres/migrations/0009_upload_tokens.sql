-- +goose Up
-- +goose StatementBegin

-- Upload tokens: a collector on another machine sends its own snapshot
-- with a token that can do nothing else (iam.ScopeUpload).
ALTER TABLE api_tokens DROP CONSTRAINT IF EXISTS api_tokens_scope_check;
ALTER TABLE api_tokens ADD CONSTRAINT api_tokens_scope_check CHECK (scope IN ('read', 'upload'));

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM api_tokens WHERE scope = 'upload';
ALTER TABLE api_tokens DROP CONSTRAINT IF EXISTS api_tokens_scope_check;
ALTER TABLE api_tokens ADD CONSTRAINT api_tokens_scope_check CHECK (scope IN ('read'));
-- +goose StatementEnd
