# 0022: Passkeys (WebAuthn)

- **Status:** accepted
- **Date:** 2026-12-10
- **Implements:** the passkey part of 0003 and of security-assessment A1/F6

## Context

Sign-in was password-only (security assessment A1). ADR 0003 planned passkeys. Every signed-in user should be able to register passkeys and then sign in with one instead of a password, on the minikube install (`https://cyberditto.localhost`, console and API on one origin) and in development (`http://localhost:3000` console, `http://localhost:8080` API).

## Decision

**Library.** `github.com/go-webauthn/webauthn` **v0.18.2** (published 2026-09-19 per proxy.golang.org, 82 days old on 2026-12-10; MASTER_PLAN §0.3). It is the maintained Go relying-party library (BSD-3-Clause). It sits in `internal/adapters/webauthn` behind `ports.WebAuthn`, like Argon2 behind `ports.PasswordHasher`. The app layer sees only opaque ceremony state and `iam.Passkey`.

**Relying party.** `CD_WEBAUTHN_RP_ID` names it. By default it is the host of the first `CD_ALLOWED_ORIGINS` entry, the console's own origin, which is already the CSRF and CORS allow-list. Every allowed origin is an accepted WebAuthn origin. The browser only lets a page use a relying party id equal to its host or a parent domain of it, so the API logs a warning for allowed origins outside it, and refuses to start if none is inside it. This gives `cyberditto.localhost` on minikube and `localhost` in development, with no new setting.

**Passkeys only, user verification required.**
- Registration asks for a discoverable credential (`residentKey: required`) with `userVerification: required` and no attestation (`attestation: none`).
- Sign-in is usernameless (`navigator.credentials.get` with no allow list) and also requires user verification.
- A passkey therefore replaces the password with something held plus a PIN or biometric, and the sign-in page never asks for an email first, so it reveals nothing about which accounts exist.
- No attestation: CyberDitto does not restrict authenticator models, and "none" reveals nothing identifying about the device.
- The user handle is the account's UUID: random, stable, not personal data.

**Storage (migration 0016).**
- `user_passkeys` holds `id`, `user_id` (FK to users, `ON DELETE CASCADE`), `name`, `credential_id` (unique), the COSE `public_key`, `sign_count`, `aaguid`, `transports` and timestamps.
- Two more columns the protocol needs: `flags`, the authenticator-data flag byte, because WebAuthn requires the backup-eligible flag to match at every sign-in; and `attestation_format`.
- Passkeys belong to users, which are not workspace-scoped, so there is no RLS, as for `sessions`. Every query is keyed by the signed-in user's id or by the credential id the authenticator sent.
- The app role may only update `sign_count`, `flags` and `last_used_at`. It can never rewrite a key.

**Ceremony state in Postgres, not a cookie.** A begun registration or sign-in is a row in `passkey_ceremonies`:
- It is keyed by a SHA-256 of the challenge, holds the library's session data, and expires after 5 minutes, the same timeout the browser prompt gets.
- Finishing takes the row with one `DELETE ... RETURNING`, so a challenge is used at most once, even with two replicas racing.
- Registration rows also carry the user who began them, and only that user can finish them.
- Expired rows are swept whenever a new one is saved. Beginning a ceremony shares the sign-in rate limit (10 a minute per address), so the table stays small.

A signed, httpOnly, short-lived cookie was the alternative. It was rejected because:
- It needs a new server-side signing key shared by every API replica: one more secret to generate, distribute and rotate.
- A cookie can be replayed for as long as it is valid unless the server also remembers which challenges were used. That brings back the table.
- The challenge is already in the browser's answer (`clientDataJSON`), so the server finds the state from the response itself. The API keeps the request bodies the task defines (`{name, credential}` and `{credential}`) and needs no second cookie next to the session's.

**Routes.**
- `GET /api/v1/me/passkeys`, `POST /api/v1/me/passkeys/register/{begin,finish}` and `DELETE /api/v1/me/passkeys/{id}` need a signed-in session. An API token gets 403 even with the owner's role, as for password change.
- `POST /api/v1/auth/passkey/{begin,finish}` is public.
- Every POST shares the sign-in rate limit.
- A successful sign-in goes through the same code as a password sign-in: a fresh session, the same cookie, the same body.
- Every credential-side failure is one 401: unknown or removed passkey, expired or reused challenge, wrong origin, bad signature, a counter that did not increase.
- Audited actions: `passkey.register`, `passkey.delete` and `passkey.login`. A failure on a real account's passkey is audited as `passkey.login_failed`.
- A removed member's passkeys no longer sign in, because the account has no membership. Deleting a user deletes their passkeys.

**Limits.** 20 passkeys per account. Names are 1 to 64 characters with no control characters; an empty name becomes "Passkey".

**Console.**
- The sign-in page shows "Sign in with a passkey" only where `PublicKeyCredential` exists.
- Settings, Account has a Passkeys panel to add, list (added, last used) and remove passkeys, with a confirmation before removing.
- Base64url conversion is done by hand in `lib/passkeys.ts`, so there is no new npm dependency.
- The offline demo answers passkey writes with the usual `NOT_IN_DEMO` problem and lists none.

## Consequences

- Passkeys are an alternative to the password, not MFA. Requiring a second factor (passkey or TOTP) for owners and admins is still open (A1), as is a breached-password check.
- Adding a passkey needs the current password as well as a signed-in session (`POST /me/passkeys/register/begin` takes `current_password`; a wrong one is 401 and audited as `passkey.register_reauth_failed`). Without it, someone holding a stolen session could add their own passkey and keep access after a password change, which does not remove passkeys. Every `passkey.register` is audited and Settings lists every passkey.
- A clone signal (a non-zero signature counter that did not increase) refuses the sign-in. Synced passkeys report 0 and are unaffected.
- Tests: the adapter, the app service and the HTTP routes are tested with a software authenticator (`internal/adapters/webauthn/webauthntest`). It builds real "none" attestations and ES256 assertions, so wrong origins, missing user verification, replays, foreign keys and counter rollbacks are each checked against the real library. The Postgres adapter and the whole flow also have integration tests.
- Changing the relying party id later (for example moving the console to another domain) makes existing passkeys unusable. They must be registered again; passwords keep working.
