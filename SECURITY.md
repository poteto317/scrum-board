# Security Policy

## Supported versions

This project is a local learning MVP. Only the latest `main` is maintained.

## Reporting a vulnerability

Please do **not** open a public issue for security reports that include secrets or exploit details.

- Prefer GitHub Security Advisories for this repository, or
- Contact the repository owner via GitHub.

## Authentication and authorization (current)

Browsers sign in through the application. Protected routes require a session cookie or user API key. HTTP Basic credentials are ignored. nginx serves the SPA without an authentication challenge.

The HTTP API is **not** open. Behavior depends on the layer:

| Layer | Role |
| --- | --- |
| App Cookie session (`sb_session`) | Primary browser path after `POST /api/auth/login` or Firebase exchange `POST /api/auth/firebase` |
| Sign-up | Off unless `SIGNUP_ENABLED=true` (and never with Firebase login). `POST /api/auth/signup` lets anyone create a `member` account with a login name and password. 5 accounts per network (IPv6 by /64) and `SIGNUP_DAILY_LIMIT` (default 100) in total within 24 hours, counted in the database; names that look like an existing or a reserved one are refused with one message; 5 refused names lock the network out for 15 minutes (counted per server instance), and one network has one sign-up processed at a time. The network is stored with the account (`user_signups.ip_bucket`) and cleared at the first successful sign-up or server start after those 24 hours |
| Trial | Off unless `TRIAL_ENABLED=true`. `POST /api/auth/trial` lets anyone create a temporary `member` account with sample data, without a name or password. 5 trials per network (IPv6 by /64) and `TRIAL_DAILY_LIMIT` (default 50) in total within 24 hours, counted in the database (failed starts count too); one network has one start processed at a time. The account ends after 24 hours (its session gets 401), or at once when trials are switched off, and `POST /api/trials/purge` deletes it with all its data. It has no usable password and cannot create API keys, link accounts, add, invite or be added as a project member, store files or read the workspace's AI usage and shared command templates (`trialForbiddenRoutes`; a test makes every route decide). The server makes no outside request for it. 500 changes and 3 AI requests per trial. The recurring and weekly sprint jobs skip its projects, as what they create is not counted. The network (`trial_users.ip_bucket`) is cleared after those 24 hours, at the next trial or server start, or deleted with the trial |
| Google Identity Services | Optional web OAuth client ID. A signed ID token with a five-minute browser challenge must match a linked Google subject. Linking requires the same application session that started the challenge. No email matching or account creation. |
| GitHub OAuth | Optional (`GITHUB_OAUTH_CLIENT_ID`, `GITHUB_OAUTH_CLIENT_SECRET`, `PUBLIC_ORIGIN`). Authorization code with PKCE; a ten-minute `HttpOnly`, `SameSite=Lax` state cookie, bound to the session for linking. No scope; the access token is used once and not stored. No email matching or account creation. nginx does not log the callback URL; Cloud Run request logs still record it (the code is single-use and useless without the PKCE verifier and client secret). |
| Apple login | Optional (`APPLE_LOGIN_CLIENT_ID`, `APPLE_LOGIN_TEAM_ID`, `APPLE_LOGIN_KEY_ID`, `APPLE_LOGIN_PRIVATE_KEY`, https `PUBLIC_ORIGIN`). Same flow as GitHub, with its own state cookies. Apple documents no PKCE; the ID token's `nonce` ties the code to the browser that started the flow. The ID token is read only from Apple's token endpoint over TLS, so its signature is not checked; `iss`, `aud`, `exp` and `nonce` are. No scope, and no token is stored. The private key signs a five-minute client secret per login and goes to Secret Manager. nginx does not log the callback URL; Cloud Run request logs still record it (the code is single-use, expires after 5 minutes, and is useless without the private key and the matching state cookie). |
| X login | Optional (`X_LOGIN_CLIENT_ID`, `X_LOGIN_CLIENT_SECRET`, `PUBLIC_ORIGIN`). Same flow as GitHub, PKCE included, with its own state cookies. X requires the `tweet.read` and `users.read` scopes for the user lookup; only the user ID is read, and no token is stored. X charges for each lookup and the app's limiter counts failures only, so the spending limit in X's Developer Console is what caps the cost. The client secret goes to Secret Manager. nginx does not log the callback URL; Cloud Run request logs still record it (the code expires after 30 seconds and is useless without the PKCE verifier and client secret). |
| Firebase Auth (email/password) | FE obtains an ID token; server verifies with `FIREBASE_PROJECT_ID` (JWKS) and matches `users.firebase_uid`. Unlinked / disabled → 401. Without `FIREBASE_PROJECT_ID` the exchange API returns 503; `GET /api/public-config` omits `firebase` unless `FIREBASE_API_KEY` / `FIREBASE_AUTH_DOMAIN` / `FIREBASE_PROJECT_ID` are all set |
| User API key | Global keys use `sbk_` + hex. Project keys use `sbk_p_` + hex and a distinct hash input so older servers reject them. Project keys take precedence over session cookies, inherit the issuer’s ACLs and are restricted to an explicit set of routes and one project. A project key stops working (401) as soon as its owner is no longer a member of that project. Header `X-Api-Key` or `Authorization: Bearer sbk_…`. The MCP server (`mcp/`) sends it as `X-Api-Key` from `SCRUM_BOARD_API_KEY` (and then sends no Basic header); it does not follow redirects, so the key cannot be forwarded to another host (#338). DB stores **SHA-256 hash only** (plaintext shown once on mint). Failures rate-limited like login on **separate counters** (`api_key`). Success is not audited per request. Inherits the user’s role / disabled. All of a user’s keys are revoked on password change / admin reset / disable / logout-all (see Password change) |
| COOKIE_ONLY | `POST /api/auth/change-password`, `POST /api/auth/logout-all`, and `/api/users/me/api-keys` CRUD require a valid `sb_session` Cookie; global API key alone → 401, project API key → 403 |
| Roles | `admin` / `member` (and related checks in handlers) |
| Project membership | Members use only the projects they belong to; admins use all of them. Every other project answers like one that does not exist, on every route (`project_outsider_routes_test.go` runs all project routes as an outsider). Admins add members; the creator invites by login name and the person has to accept within 14 days. The answer to an invitation is the same whether or not the name exists, and a refusal is not shown to the inviter. The creator and admins remove members and delete the project; a member can leave, the creator cannot. The user list shows a non-admin only themself and the people they share a project with, without roles. A label belongs to one project. The list filter and the header menu are kept per user and project, and a filter drops the column and label ids its project cannot use. Columns and board settings belong to one project; every member of it can change them. An item that moves to another project takes its history and the names of its labels with it |
| Item ACL | Per-item view/edit access where configured, within the project's members: `public` items are not visible outside the project either |
| CSRF | State-changing requests (not GET/HEAD/OPTIONS) must carry an `Origin` equal to `PUBLIC_ORIGIN` (or, when unset, the request's own origin); without `Origin`, `Sec-Fetch-Site: cross-site`/`same-site` is rejected and non-browser clients (no fetch metadata) pass. JSON bodies require `Content-Type: application/json`. SameSite=Lax cookies remain as a second layer (#172) |
| Browser entry | HTML and static files load without authentication. Even public items, attachments and roadmaps require authentication. Item ACLs still apply. |

Cookie session storage and cleanup:

- Cookie holds the raw session ID; `sessions.id` stores SHA-256 hex only.
- Deploying hashed storage clears all sessions once (`session_id_hash_v1` marker).
- Expired rows are removed on login and via `POST /api/sessions/purge`.
- Unlinked AI chat compose images (`message_id` NULL) older than 24h are removed via `POST /api/ai-chat-images/purge` (Cloud Scheduler; no login opportunistic purge).
- Do not roll this release with old plaintext-session binaries still serving the same DB: a new login may write a hashed row while an old revision still expects plaintext (or the reverse), so requests can 401 until every instance is on the hashed build.

Password change (`POST /api/auth/change-password`, Cookie required):

- Verifies the current password, then clears **all** sessions for that user and issues a new Cookie on this device (other devices lose access).
- Failed current-password attempts share the login attempt limiter keys (login-name + client IP); a lock returns the same 429 as login (L-213).
- Admin resetting another user’s password via `PATCH /api/users/{id}` still clears that user’s sessions without re-issuing a Cookie. Self-password via PATCH requires `currentPassword` and re-issues Cookie like the POST.
- **API keys are revoked too (#336).** A password change (self, admin reset, or admin changing their own), disabling a user, and `POST /api/auth/logout-all` revoke every active API key of that user in the same transaction as the session delete (`revoked_at` is set; the rows stay until the user issues keys again, which deletes all but about the newest 20, #419). 
  - Revocation cannot be undone and enabling the user again does not bring keys back; the user mints new keys. A self `PATCH` authenticated with an API key also revokes that key. Firebase-only users (no password) lose their keys through logout-all, an admin reset, or disabling. Lock order is users → sessions → user_api_keys.
  - Known limit: a key created by a request already in flight after the revoke transaction stays valid; repeat the operation to close it. Not covered: changing the Firebase link or the role does not revoke sessions or keys.
- Every password change also writes an `auth.password_change` row to the database (not to `slog`); see [Persisted audit events (DB)](#persisted-audit-events-db).
- If session creation fails after the password update (same class of failure as login after credentials are accepted), the password is already changed and every prior session is gone; the client must log in again with the new password.

`AUTH_USER` is the login name for the empty-DB admin seed (Compose and Cloud Run). When `users` is empty, `AUTH_USER` and `ADMIN_INITIAL_PASSWORD` are required; when users already exist, seed is a no-op and those env vars may be omitted. **`ADMIN_INITIAL_PASSWORD` must differ from `AUTH_PASSWORD` when both are set** to prevent reuse of a former shared password (L-1001). Create/Update also reject any user password equal to `AUTH_PASSWORD` (when set) with HTTP 400; seed still fails with `ErrAuthSeed`.

Session-exempt routes are documented in [docs/openapi.yaml](docs/openapi.yaml) (implementation: `auth_middleware.go`).

### Security audit logging

Privilege-related actions emit structured `slog` events (`msg` = `security audit`) to stdout → Cloud Run → Cloud Logging. Only one event, `auth.password_change`, is also stored in the database (`security_audit_events`; see [Persisted audit events (DB)](#persisted-audit-events-db)); every other event is `slog` only. Search Cloud Logging with `jsonPayload.event="auth.login"` (also `auth.signup`, `auth.trial`, `user.create`, `user.update`, `api_key.create`, `api_key.revoke`, `item.acl.update`, `project.member.add`, `project.member.remove`, `project.member.invite`, `project.member.invite_cancel`, `project.member.invite_accept`, `project.member.invite_decline`, `ai.credits.update`, and the WARN `security_audit.persist`).

| event | outcome | When |
| --- | --- | --- |
| `auth.login` | `success` | Form `POST /api/auth/login` or Firebase / Google exchange / GitHub, Apple or X callback / sign-up / trial after **CreateSession** (`auth_method=login` \| `firebase` \| `google` \| `github` \| `apple` \| `x` \| `signup` \| `trial`). API key success is **not** logged per request. |
| `auth.login` | `failure` / `locked` | Form login, Firebase, Google, GitHub, Apple, X, and API key (`auth_method` = `login` \| `firebase` \| `google` \| `github` \| `apple` \| `x` \| `api_key`). Current-password failures on change-password are **not** `auth.login`. Audit attrs never include plaintext passwords or API keys (key_prefix only). |
| `auth.signup` | `success` | Someone created an account. Logs the user ID, login name and client IP |
| `auth.signup` | `failure` | A sign-up was refused: name not available, a limit, or busy (`reason`, client IP). Bad input and requests while sign-up is off are not logged |
| `auth.trial` | `success` | Someone started a trial. Logs the user ID, the generated login name and client IP |
| `auth.trial` | `failure` | A trial was refused: a limit, or busy (`reason`, client IP). Requests while trials are off are not logged |
| `google.link` | `success` | User links Google to their own account. Logs the app user ID and client IP only. |
| `github.link` | `success` | User links GitHub to their own account. Logs the app user ID and client IP only. |
| `apple.link` | `success` | User links Apple to their own account. Logs the app user ID and client IP only. |
| `x.link` | `success` | User links X to their own account. Logs the app user ID and client IP only. |
| `user.create` | `success` | Admin creates a user |
| `user.update` | `success` | Role / disabled / password / `firebase_uid` actually changed (one line per request; self password via change-password helper only). Attrs include `firebase_uid_changed` bool; never the UID value itself |
| `api_key.create` | `success` | User mints an API key (`key_prefix` only; **no plaintext**) |
| `api_key.revoke` | `success` | User revokes an API key (`api_key_id`; **no plaintext**) |
| `item.acl.update` | `success` | Item ACL replaced |
| `project.member.add` | `success` | A person was added to a project (not when they already were a member). Logs the actor, project and target user IDs and the client IP |
| `project.member.remove` | `success` | A person was removed from a project or left it. Same attributes |
| `project.member.invite` | `success` | Someone was invited (not when the name already had a pending invitation). Logs the actor, project, invitation and target user IDs (0 when nobody has the name) and the client IP, never the typed name |
| `project.member.invite_cancel`, `.invite_accept`, `.invite_decline` | `success` | An invitation was cancelled, accepted or declined. Logs the actor, project and invitation IDs and the client IP. Joining by accepting does not log `project.member.add` |
| `ai.credits.update` | `success` | AI credit limit set or cleared |
| `security_audit.persist` | `failure` | Writing an `auth.password_change` row to the database failed (WARN, `error` attribute). |

**API keys and the audit trail.** Revoking API keys in bulk (#336) has no audit event of its own. A password change leaves `auth.password_change` (DB) and `user.update` (`slog`); disabling a user leaves `user.update` (`slog`) only when the user was actually disabled; `POST /api/auth/logout-all` leaves no audit record. `api_key.revoke` is emitted only when a user revokes a single key. When a later issue deletes an old revoked row, the time of a revocation in bulk is lost with it.

`client_ip` uses the same `clientIP` helper as the login rate limiters (#170/#176). Logs must never include passwords, request bodies, or other secrets. Failures on user/ACL/credits HTTP paths do not emit audit events; brute-force is covered by `auth.login` failure/locked. Refused sign-ups and trials do emit `auth.signup` and `auth.trial`, because those routes are open to everyone. (`security_audit.persist` warns about a failed database write, so it is not an exception to the HTTP-failure rule.) The same rule applies to the `detail` and `client_ip` columns of the database table below.

#### Persisted audit events (DB)

`auth.password_change` (`outcome=success`) is written only to the `security_audit_events` table, not to `slog`. The `user.update` line is a separate `slog` event. One row is written after each successful password change, whichever way it was made:

- the user's own `POST /api/auth/change-password`;
- the user's own `PATCH /api/users/{id}` on themself;
- an admin resetting another user's password with `PATCH /api/users/{id}`.

A failed write does not fail the password change and is not retried: `security_audit.persist` (WARN) is then the only in-band sign that a row is missing, and `user.update` is the only record of the change. The password update and the audit write are separate calls, so a cancelled request or a crash between them can also leave no row and no warning: do not read the absence of the warning as proof that no row is missing.

- Columns: `id`, `created_at`, `event`, `outcome`, `actor_user_id`, `target_user_id`, `client_ip`, `detail` (JSON; no secrets).
- `actor_user_id` and `target_user_id` reference `users(id)` with `ON DELETE RESTRICT`. There is no API to delete a user, and deleting one directly in SQL fails while audit rows reference it.
- Read it with `GET /api/security-audit` (admin only): newest first, `limit` defaults to 50, a value above 200 is clamped to 200, and a non-numeric, below-1, or repeated `limit` is a 400. Each event includes `actorLoginName`, `targetLoginName` (looked up from `users`; omitted when the user row is not found) and `clientIp`.
- **Retention: there is none.** Rows are never deleted or expired, so `client_ip` and login names (personal data) stay in the database indefinitely.

### Scheduler job token (`X-Scheduler-Token`, #337)

Cloud Scheduler calls seven session-exempt routes (`/api/trash/purge`, `/api/sessions/purge`, `/api/ai-chat-images/purge`, `/api/trials/purge`, `/api/recurring/run`, `/api/sprints/run-weekly`, `/api/archive/auto-archive`) with a shared secret. An admin session also passes.

- **Strength.** `SCHEDULER_JOB_TOKEN` must be at least 32 bytes after trimming (`openssl rand -hex 32` gives 64). Use printable ASCII only: the value travels in an HTTP header, and the checks only reject ASCII whitespace. A shorter value makes the server refuse to start (`checkSchedulerJobToken`, the first statement of `run()`; the message carries neither the value nor its length). Unset or blank keeps token auth off, so only an admin session can run the jobs. `deploy-gcp.sh` and the six `ensure-*-scheduler.sh` scripts reject a token under 32 bytes or containing whitespace before any gcloud/docker call (`scripts/lib/scheduler-token.sh`; CI runs `scripts/check-scheduler-token-strength.sh`).
- **Failure limit.** A wrong `X-Scheduler-Token` counts per client IP (same `clientIP` as the login limiters, IPv6 grouped by /64) with a separate limiter: 5 failures within 15 minutes lock the IP for 15 minutes. While locked, even the right token gets the same 403 as a wrong one. An admin session still passes. A missing or blank header, a wrong `Content-Type`, and a server with no token configured are not counted.
- **Audit.** Failures and lock-outs are logged as `auth.login` (`failure` / `locked`, `auth_method=scheduler_token`, `login_name=scheduler`, `client_ip`). Successes are not logged (the jobs run on a schedule). The token is never logged.
- **Plaintext in the job config (accepted for now).** `ensure-*-scheduler.sh` passes the token in Cloud Scheduler `--headers`, so anyone with `cloudscheduler.jobs.get` can read it. Treat that permission as sensitive. Moving to OIDC (Cloud Scheduler signs the call, no shared secret) is a separate change.
- **Side effect of the per-IP limit.** Cloud Scheduler calls come from shared Google addresses, so a job that keeps sending an old token (for example during rotation) can lock out the other jobs behind the same address for up to 15 minutes. Counters are process-local, so with several instances each one counts on its own. The key relies on nginx setting `X-Real-IP`; if `clientIP` cannot be determined (empty), all such requests share one bucket.
- **Rotation.** Add a new Secret Manager version, then update all seven jobs in the same session (the weekly sprint job has no ensure script: use `gcloud scheduler jobs update http` by hand), deploy, and check that all seven return 2xx. Failures between the secret change and the last job update clear on their own within 15 minutes.

### Known limitations of login rate limiting

- `Allow` and `RecordFailure` run in separate critical sections with the DB lookup and bcrypt in between, so concurrent requests can exceed 5 attempts before the lock applies (L-986). The effective per-burst ceiling is nginx `api_login` (1r/s, burst 5) for login and `api_general` (10r/s, burst 20) for other API requests.
- Counters are process-local memory; they are not shared across instances.
- The per-IP key comes from nginx: `deploy/nginx.conf` trusts only Cloud Run's front end (`set_real_ip_from 169.254.0.0/16`, `real_ip_header X-Forwarded-For`, `real_ip_recursive on`), so `$remote_addr` (nginx `limit_req` keys and `X-Real-IP` to the API) is the real client (before #171, production showed `169.254.169.126` for every client). The app's counters bucket IPv6 clients by /64 (one client usually owns a whole /64); nginx `limit_req` still keys per address. Clients sharing one egress IP (NAT, office LAN, carrier-grade NAT) or one IPv6 /64 still share the lock, and clients sharing one address share the `limit_req` budget. If Cloud Run's front-end address range changes, realip stops applying and every client shares one key again; `scripts/check-nginx-real-ip.sh` guards the config, and production access logs should be checked after any deploy that changes `deploy/nginx.conf` (including a request with a spoofed `X-Forwarded-For`) and after platform changes.
- The login-name part of the pair key is `strings.ToLower(loginName)`, while `users.login_name` uses `utf8mb4_0900_ai_ci` (also ignores accents and width). Spelling variants get separate pair counters, but every failure also counts toward the per-IP key, so variants give no extra attempts per IP.
- There is no per-account cap across IPs: an attacker with many IPs can try one account 5 times per IP per 15 minutes. This was chosen so that nobody can lock someone else's login from another address (#171). Because IPv6 is bucketed by /64 (see the per-IP key item), rotating addresses inside a /64 does not reset the lock.

### Known limitations of account linking

- A linked Google, GitHub, Apple or X account cannot be unlinked on screen. Someone who steals a session can link their own account and keep logging in after a password change; an operator has to delete the row (`user_google_accounts`, `user_github_accounts`, `user_oauth_accounts`).

### Known limitations of sign-up

Decide on these before opening sign-up; none of them matters while it is off.

- AI use is limited per person, and sign-ups and trials also share a daily limit (`AI_SELF_SIGNUP_DAILY_LIMIT`, 200 by default; `0` turns it off), which a few accounts can use up for the others. The overall token limit is cumulative and shared: once used up, AI stops for everyone.
- The 409 of sign-up tells whether a login name is taken, 5 tries per network and 15 minutes. An invitation shows its project name and the inviter's display name to a stranger, who can decline it; disabling the inviter stops their invitations.
- In projects not created by an admin, there can be 2,000 items (archive and trash included) and 20 recurring rules, and one person can store 100 MiB of attachments and AI chat media over all of them. One person can have 20 API keys that are not revoked; issuing one deletes all but about the newest 20 revoked rows (`api_key_limit.go`, #419). Admins are exempt from the limits. Each issue and revocation still writes an audit log line, limited only by the request rate. Comments, roadmap nodes, sprints and records such as coverage are not limited.
- One member can use up the items and rules of a project. The creator of the project cannot see or delete items whose viewers exclude them; an admin has to. At the limit, recurring rules stop without a notice on screen.
- Attachments of a project that a person has left do not count for them. Neither do those of an item that moved to a project of an admin. Attachments on an item that the person can no longer edit do count, though they cannot delete them.
- The limit of 100 MiB per project can be exceeded by moving items, and by different people who upload at the same moment.
- Items in the trash count until the purge job (`POST /api/trash/purge`) runs; create that job before opening sign-up.
- A version from before these limits does not apply them; while both versions run, uploads through the two do not wait for each other.
- The server fetches at most 60 link titles and 60 PR titles per person and hour, and 1,000 PR titles per hour for all people together. Admins have no limit and do not count toward the total. It counts in memory, per instance and since its start. A few people can use up the shared limit, which leaves the others with `owner/repo#number`; link titles have no shared limit, but at most 8 are fetched at the same time.
- A PR title is not shown once GitHub reports the repository as private. A title seen while it was public can be shown until an hour after it was last confirmed: the server asks again after 10 minutes, but only when someone needs the title, and that request still gets the old one. So does everyone while GitHub does not answer or the limit is reached.
- Only admins see the overall AI usage and its limit. The others learn only that nothing is left.
- The command templates are visible to admins and to the members of projects created by an admin; a project without a recorded creator counts as one. That includes a sign-up who was invited to such a project. Making someone an admin also shows them to the members of that person's projects.
- Recurring rules of a disabled user keep running.

### Known limitations of request sizes

- nginx keeps a request body until it has all of it, before the API can check the login. It therefore takes at most 2 MiB, and 27 MiB only on the two upload routes, where 4 requests per IP and 8 per instance may carry a body at once (`deploy/nginx.conf`, `scripts/check-nginx-body-limit.sh`; #417).
- Someone without a login can keep those 8 places busy from two IPs. Uploads then get a 503; the rest of the app keeps working.

### Known limitations of project membership

- Column names and board settings belong to one project and are visible to its members only. An item that moves to another project keeps its history, so members there can read the column names it had before.
- `POST /api/projects/{id}/members` is for admins only and answers 404 for an unknown login name. A creator learns that a login name exists only when the invitation is accepted. Adding and inviting together are limited to 30 tries per person and hour (process-local, like the login counters).
- An AI answer that is already running when a person is removed is still sent to the end.
- Rolling back to a version without membership shows every project to every user again and revives the project keys of removed members.

### Known limitations of CSRF protection

- Production must be opened at the URL that matches `PUBLIC_ORIGIN`. Opening Cloud Run's other URL form (`*.asia-northeast1.run.app` vs `*-an.a.run.app`) makes every update fail with 403 (`リクエスト元が不正です。`); login is subject to the same check.
- Local Compose leaves `PUBLIC_ORIGIN` unset, so the comparison target is the origin built from `Host` (`frontend/nginx.conf` forwards `$http_host` to keep the port). This relies on the stack listening on `127.0.0.1` only and not being exposed.

## Important deployment notes

- Docker Compose binds services to `127.0.0.1` by default. Do not expose the stack to the public internet without TLS and reviewing auth settings.
- Default database passwords in `.env.example` / Compose (`scrum_dev`, `root_dev_only`) and local seed passwords (`local_dev_admin`, etc.) are for **local development only**. Change them before any shared or hosted use.
- Production deploy uses Secret Manager for `DB_PASSWORD`, `ADMIN_INITIAL_PASSWORD` and `SCHEDULER_JOB_TOKEN`. Rotate values and restrict IAM.
- Optional AI card formatting (`POST /api/items/refined`) sends draft text to Anthropic when `ANTHROPIC_API_KEY` is set and may incur usage charges. Keep the key in an untracked `.env` (or your secret store), never in git. Each non-admin user has a daily limit for the AI chats (`AI_CHAT_DAILY_LIMIT`) and one for proofreading and AI card creation (`AI_FORMAT_DAILY_LIMIT`), 20 each by default; `0` turns a limit off. Everyone who came without an admin (sign-ups and trials) also shares one limit a day for all of these (`AI_SELF_SIGNUP_DAILY_LIMIT`, 200 by default), so that their number does not decide the bill. It is first come, first served: a few accounts can use it up for the others, but not for admins or the users an admin added. Only admins see the count.
- The project chat sends the question, the conversation, attached images and the text of the items it reads to the provider the person chose: Anthropic, or OpenAI when `OPENAI_API_KEY` is set. Every logged-in user can choose it, trial users included; the screen says so before the text is sent. Proofreading a new Todo (`POST /api/items/proofread`) sends the draft to the chosen provider in the same way. A request for a provider without a key is refused, never sent to the other one. Requests to OpenAI carry `store: false`, but its abuse-monitoring logs may keep content for up to 30 days. The OpenAI key is sent only to `api.openai.com` (redirects are not followed) and neither the key nor OpenAI's error text is logged or returned. Set a spending limit in the OpenAI console: the app counts uses and tokens, not money.

## Secret hygiene

- Do not commit `.env`, API keys, tokens, or private keys.
- If a secret is ever committed, rotate it immediately and scrub history if needed.
- GitHub Actions is off for this repository, so nothing checks a push or a pull request by itself. Before a merge into `main`, run `./scripts/security-checks.sh` (#420): `govulncheck`, `npm audit`, the deploy guards, and `gitleaks` over the whole history. Known limits: nothing stops a merge without it, and it runs after a push, so treat a pushed secret as leaked. What a pull request contains runs only in containers without credentials, but they have a network, and Docker Desktop lets them reach services on the computer (`host.docker.internal`), such as a running development stack: read the diff of a pull request from someone you do not know first. The versions of its Node and gitleaks images are pinned in the script and are not updated by Dependabot.
