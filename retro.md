# Retro

> Phases 0–4b written retroactively on 2026-09-25 from a code read, not at the time. `go build ./...` and `go vet ./...` pass clean. There are no tests, so every "bug" below was found by reading the code, and none has been reproduced by a test yet. Phase 4e exists to do that.
>
> **Update 2026-10-21.** A fault audit on 2026-10-19 found 32 problems (IDs **A1–A32**), 25 of them reproduced against a running stack with a probe script. Each one is recorded under the phase that introduced it, marked ✅ fixed (with how, and the evidence after the fix) or ⏳ open. The full list is in the [fault audit index](#fault-audit-index-2026-10-19) at the end. "Fixed" means fixed and re-verified in the working tree on 2026-10-21. There are still no Go tests: the evidence comes from the probe script.

---

## Phase 0 — Foundation (2026-06-20 → 2026-06-23)

**Intended:** config, logger, Postgres + Redis clients, Docker Compose, a `main.go` that wires everything and shuts down gracefully.

**Went well**
- The split between committed yaml and env secrets held up. No secret has ever been committed (`.env` was gitignored from the first commit).
- Graceful shutdown (SIGTERM → cancel the worker → drain HTTP for 30s) and explicit pool limits from day 1.
- Health checks on every compose service.

**Went wrong**
- First config design (`viper.Unmarshal`) was reversed within hours: mapstructure's field naming doesn't match snake_case yaml keys.
- `/health` returns `ok` without checking Postgres/Redis/RabbitMQ. It's a liveness check pretending to be a readiness check, and an ALB (Phase 11) would keep routing to a task whose DB is down.
- `log.Fatal` inside the server goroutine skips all the `defer`s in `main`.

**Surprised us**
- Commit `bfa5ee9` is titled "fixed bug of cancel not being deferred", but its diff only removes a comment. The history doesn't show what the bug or the fix was.

**Would change:** make `/health` check dependencies (or split into `/livez` + `/readyz`).

**Decisions that mattered most:** secrets/env split; manual `viper.Get` (the only reversal this phase).

**Fault audit 2026-10-19 — findings from this phase**
- ✅ **A11 — The dev Compose stack is reachable from the network.** Every service is published on `0.0.0.0` with default credentials, Redis has no password, and RedisInsight has no login. Reproduced: an attacker who can reach port 6379 writes `refresh_token:{sha256(x)}` → `<victim user id>`, then calls `/auth/refresh` with `x` and gets `200` with the victim's tokens (account takeover). **Open.** Fix: `127.0.0.1:` host bindings on every port, plus `requirepass` on Redis. No phase planned.
  ✅ **Fixed 2026-12-21.** Every port is published on `127.0.0.1`, and Redis runs with `--requirepass ${REDIS_PASSWORD}` (compose refuses to start without it). Verified: an unauthenticated `SET refresh_token:x` gets `NOAUTH`.
- ✅ **A25 — Config that does nothing, or accepts unsafe values.** `S3.UseSSL` and `JWT_REFRESH_SECRET` are read but never used, and the `.env.example` placeholders (`change-me-access-secret`, MinIO's `hashvault123`) are accepted at startup. **Open.** Fix: delete the unused keys, and refuse placeholder or short secrets in `validate`.
  ✅ **Fixed 2026-12-21.** `JWT_REFRESH_SECRET` and `S3.UseSSL` are gone. `checkSecret` refuses an empty, `change-me…` or shorter-than-32 `JWT_ACCESS_SECRET` / `S3_KEY_SECRET`, without printing the value. A test parses `.env.example` and requires it to be refused. The local `.env` got fresh secrets the same day.
- ✅ **A27 — No request body size limit, and Gin trusts every proxy.** A huge JSON body is read into memory, and `c.ClientIP()` can be spoofed with `X-Forwarded-For`, which matters once Phase 7 rate-limits by IP. **Open.** Fix: `http.MaxBytesReader` middleware and `r.SetTrustedProxies(...)`. Phase 7.
  ✅ **Fixed 2026-12-21 (second batch).** `BodyLimit` (1 MiB; declared length → 413 at once, chunked → `MaxBytesReader`, `bindJSON` maps it to 413) and `routes.NewEngine` calls `SetTrustedProxies(server.trusted_proxies)`, empty by default. A test showed Gin's default really returns a spoofed `X-Forwarded-For` as `ClientIP()`.
- ✅ **A29 — In development, GORM logs every SQL statement with its values,** including the bcrypt hash in `INSERT INTO "users"`. **Open.** Fix: log at `Warn`, or with parameterized queries (`ParameterizedQueries: true`).
  ✅ **Fixed 2026-12-21 (second batch).** `database.NewSQLLogger`: GORM's default logger with `ParameterizedQueries`. Test fails with the hash printed when it's off; live log: 0 hashes, 0 emails.
- ✅ **A30 — Images aren't pinned.** `minio/minio:latest` can no longer be pulled (it only works from the local cache), and `redis/redisinsight:latest` floats. **Open.** Fix: pin each image to a version tag or digest.
  ✅ **Fixed 2026-12-21 (second batch).** postgres 16.14, redis 7.4.9, rabbitmq 3.13.7, RedisInsight by digest, `pgsty/minio:RELEASE.2026-08-04T00-00-00Z` (as ForgeOps; healthcheck `mc ready local`). All five came up healthy from the compose file.

---

## Phase 1 — Models & Repositories (2026-06-21 → 2026-07-01)

**Intended:** 5 models (User, Folder, File, StorageObject, ShareLink) + a repository interface/implementation for each, with services kept independent of GORM.

**Went well**
- Splitting File from StorageObject made Phase 4b dedup a feature to add, not a migration.
- Every file/folder repo method takes `userID`, so ownership checks can't be skipped by accident.
- `ErrNotFound` kept GORM out of services; that held through Phases 2–4b.
- Heavy "why" comments in `user.go`/`folder.go`. Phase 1 was a learning phase, and the comments did their job.

**Went wrong / latent bugs**
- `DecrementRefCount` runs an UPDATE and then a separate SELECT. Two concurrent deletes can both see 0 → the S3 object is purged twice. It's written as if it were atomic, but it isn't. Scheduled in Phase 4e.
  **✅ Fixed 2026-10-21 (A15):** one statement, `UPDATE storage_objects SET ref_count = ref_count - 1 WHERE id = ? RETURNING ref_count`, run inside the delete transaction. Its row lock serializes concurrent deletes. Evidence: 10 owners deleting their 10 references at once → `{"204":10}`, and the object was purged exactly once (0 rows left). The Phase 1 one-connection test wasn't re-run.
- `IncrementStorage` is atomic but has no limit check, so the quota check is check-then-act → race (Phase 4e).
  **✅ Fixed 2026-10-21 (A7):** confirm now reserves quota with the new `ReserveStorage`: `UPDATE users SET used_storage = used_storage + ? WHERE id = ? AND used_storage + ? <= storage_limit`, where 0 rows affected means `ErrStorageExceeded`. `IncrementStorage` remains only for refunds on delete.
- Folder delete soft-deletes only that one row. Its children keep a `parent_folder_id` that points at a deleted folder. They can't be reached from root but still count toward `used_storage`. Not on the phase plan.
- `email` has a unique index together with soft delete → a deleted user's email stays taken forever. Latent: there's no user-delete endpoint yet.
- `ShareLink` doesn't match CLAUDE.md: no permissions field, no owner column, repo methods not scoped by user, and the token is stored in plaintext (refresh tokens are hashed). Revisit before Phase 5.
- `folderRepo.Update` uses `Save`, which writes every column including `user_id`. It's safe only while the service always loads the folder first.

**Would change**
- Write the concurrency test next to each "atomic" repo method when it's written.
- Decide what cascades on delete during model design.
- Use a composite index `(user_id, parent_folder_id)` on folders, matching what `files` already has.

**Decisions that mattered most:** File/StorageObject split; tenant scoping in repo signatures.

**Fault audit 2026-10-19 — findings from this phase**
- ✅ **A15 — `DecrementRefCount` race.** Fixed; see the note on the first bullet above.
- ✅ **A28 — `IncrementRefCount` ignored `RowsAffected`.** On a row that had just been deleted, it silently updated nothing, and confirm went on to link a file to it. **Fixed 2026-10-21:** the method is gone. Confirm uses `Upsert` (`INSERT … ON CONFLICT (checksum) DO UPDATE SET ref_count = ref_count + 1 RETURNING …, (xmax = 0) AS inserted`), which always returns the row it touched and says whether it created it.
- ✅ **Repositories couldn't join a transaction** (listed in JIT Phase1 Part 4). **Fixed 2026-10-21:** every repository method now takes its handle from `dbFromContext(ctx, r.db)`, so it joins the transaction `TxManager.WithinTx` put in the context. Confirm and delete each run in one transaction.
- ✅ **A31 — The share-link repository isn't scoped by user** (see the `ShareLink` bullet above). **Open.** Fix before Phase 5 uses it.
  ✅ **Fixed 2026-12-21 (second batch).** Every method takes the caller's `userID` (Create is one `INSERT … SELECT … WHERE EXISTS` on the caller's live file), and `FindByToken` returns only unexpired links to live files. Four mutants, one per rule, each fail a test. Still for the Phase 5 brief: store tokens hashed, like refresh tokens.

---

## Phase 2 — Auth (JWT + OAuth) + queue (2026-06-25 → 2026-07-22)

**Intended:** register/login/refresh/logout, Google OAuth, auth middleware, RabbitMQ publisher + email worker skeleton.

**Went well**
- Opaque refresh tokens, hashed in Redis. HMAC alg pinned on validate. bcrypt for passwords.
- Signup can't fail because of the email path (fire-and-forget publish).
- The worker exits cleanly on context cancel. Malformed messages are Nacked without requeue.

**Went wrong**
- **Refresh rotation isn't atomic.** `Refresh` does `GET` then `DEL` as two separate calls. Two concurrent requests with the same token both pass the GET, and both get a new token pair. Fix: `GETDEL` (one command). The `DEL` error is also ignored (the comment accepts that).
- **No reuse detection.** Once a token has been rotated, presenting it again just returns 401. The session family isn't revoked. If an attacker refreshes first, the victim is logged out and the attacker keeps the session.
- **OAuth pre-account-takeover.** The Google callback logs into any existing account with that email. Signup never verifies email ownership, and the callback doesn't check Google's `verified_email`. An attacker can register `victim@gmail.com` with a password before the victim ever signs in; when the victim later uses Google, they land in an account the attacker still has a password for.
- **OAuth state isn't bound to the browser.** State is returned in the JSON body and stored globally in Redis, not in a cookie, so any valid state works from any browser → login CSRF is still possible.
- `JWT_REFRESH_SECRET` is required at startup but read by nothing. Looks like a leftover from a JWT-refresh design.
- The worker never reconnects. If RabbitMQ drops, it logs "channel closed unexpectedly" and stops for good while the API keeps running. Publish has no publisher confirms, so "persistent" messages can still be lost in flight.
- Smaller: `Logout` calls `c.JSON` directly (breaks the handler rule); the OAuth callback repeats `issueTokenPair`; it compares with `err != ErrNotFound` instead of `errors.Is`; login without a user skips bcrypt, so timing reveals whether an email exists (and `/register`'s 409 reveals it anyway).

**Surprised us**
- Portfolio report 003 ("JWT Rotation") says a refresh token "works exactly once" and that a stolen one is "revealed the moment both parties try to use it". Neither is true in the code: the GET/DEL race allows two uses, and nothing detects reuse. The article describes the intended design, not what was built.

**Would change:** `GETDEL`; reuse detection with family revocation; bind OAuth state to a cookie; require `verified_email` before linking accounts; remove `RefreshSecret`.

**Decisions that mattered most:** opaque refresh + hashing; fail-closed refresh; linking OAuth by email (the risky one).

**Reproduced 2026-10-15** (snapshot `3476121`, real output in [JIT/Phase2.md](JIT/Phase2.md)):
- The GET/DEL refresh race: one token accepted up to 5 times out of 10 concurrent requests (8 of 150 trials). `GETDEL` → 0 of 150.
- The worker and publisher don't recover from a broker restart: 0 consumers, every later welcome email lost, `/health` ok.
- Timing enumeration: unknown email ≈4 ms, known email + wrong password ≈110 ms.

**Found while writing the JIT (2026-10-15), not in the list above:**
- Logout fails open: `200 logged out` during a Redis outage, and the token still refreshes afterwards.
- Concurrent signups for one email: 1 × 201 and 9 × 500 (the unique index holds, `23505` isn't mapped to `ErrEmailTaken`).
- Passwords over 72 bytes → 500 (bcrypt's `ErrPasswordTooLong`); mixed-case emails make separate accounts.
- No 500 is ever logged: `respondServiceError`'s `default` swallows the error, and there's no request logger.
- Bindings are two exact keys, but CLAUDE.md says `email.*`, so a new `email.*` event is dropped unrouted. RabbitMQ down at boot is fatal.
- `fetchGoogleProfile` ignores the HTTP status → a non-200 can create a user with `email = ""` (code read).
- `oauth_service.go` lacks the `var _` interface check; `GoogleRedirect` also calls `c.JSON` directly; `var _ = time.Second` keeps an unused import alive.
- The tree didn't build from `48dd729` (06-29) to `1ceae57` (07-22): wiring was committed before what it wired.

**Predictions I got wrong:** none recorded. Phase 2 predates the JIT spec, so there's no `Phase2.predict.md`.

**Fault audit 2026-10-19 — findings from this phase** (A9, A12, A13, A19, A22 fixed 2026-12-21 with integration tests on real Postgres and Redis; the rest open. Details in the bullets above and in JIT/Phase2.md Part 4)
- ✅ **A9 — Refresh rotation is `GET` then `DEL`,** so one token can be accepted several times (up to 5 of 10 concurrent requests). Fix: `GETDEL`, verified with a throwaway build on 2026-10-15 (0 of 150 trials). Phase 4e test #6.
  ✅ **Fixed 2026-12-21.** `GETDEL`, also for the OAuth state. `TestRefresh_ConcurrentUseSucceedsOnce` went red first on the old code with **10 of 10** acceptances (warm connection pool), then 1 per round over 50 rounds.
- ✅ **A12 — Google sign-in links to any account with the same email,** without checking Google's `verified_email` (pre-account takeover). Code read. Fix: require `verified_email`, and link to an existing password account only after a login to it.
  ✅ **Fixed 2026-12-21.** `verified_email` must be true (absent counts as false). A Google login never joins an account that has a password: `409` with "sign in with it instead". There is no linking flow yet, so a user who registered with a password can't add Google sign-in.
- ✅ **A13 — OAuth `state` isn't bound to the browser** (login CSRF). Code read. Fix: an HttpOnly, SameSite=Lax state cookie, compared on callback.
  ✅ **Fixed 2026-12-21.** `hv_oauth_state` (HttpOnly, SameSite=Lax, path `/api/v1/auth/google`, 10 min, `Secure` outside development), compared in constant time and cleared after use. A callback without it gets `401` before the service runs.
- ✅ **A19 — Logout fails open:** `200 logged out` during a Redis outage, and the token still refreshes afterwards. Fix: return the `DEL` error (503).
  ✅ **Fixed 2026-12-21.** New `ErrUnavailable` → `503`, with the cause (internal host names) kept out of the body. Verified by stopping Redis under the running API: `503`, then `200` after recovery, and the token no longer refreshes.
- ✅ **A20 — Account edge cases:** login timing reveals which emails exist (≈4 ms vs ≈110 ms); concurrent signups → 9 × 500 instead of 409; passwords over 72 bytes → 500; emails are case-sensitive. Fixes: a dummy bcrypt compare on unknown emails; map `23505` on `idx_users_email` to `ErrEmailTaken`; `max=72` bytes; lowercase emails plus a unique index on `lower(email)`.
  ✅ **Fixed 2026-12-21 (second batch).** A dummy bcrypt comparison for unknown and Google-only accounts (measured after: 128 ms vs 128 ms, before: 1 ms vs 107 ms); `users.Create` maps SQLSTATE 23505 to `ErrDuplicate` → 409; over 72 **bytes** → 400 (counted in bytes: 37 × `é` is 74 bytes); emails lowercased + trimmed, and a unique index on `lower(email)` (`AutoMigrate` creates it; it fails loudly if two existing users differ only in case). All four tests failed on the old code first.
- ✅ **A21 — The email worker and publisher never reconnect after a broker restart,** and `/health` stays ok. Fix: watch `NotifyClose`, redial with backoff, report the broker in a readiness check. Phase 6.
  ✅ **Fixed 2026-12-21 (second batch).** `queue.Broker` supervises the connection (`NotifyClose`, redial with backoff 100 ms → 30 s, topology and consumer redeclared). `GET /ready` checks Postgres, Redis and the broker (503 + the failing names). Test: three forced disconnects with `rabbitmqctl close_all_connections`, messages flow after each; with the supervisor disabled it times out. Live API: `/ready` was 503 `["rabbitmq"]` for ~190 ms, then 200. Events published while down are still dropped (no outbox).
- ✅ **A36 (new) — Shutdown closed RabbitMQ before draining HTTP,** so a signup in flight during the 30 s drain lost its welcome email. Found by reading `main.go` while fixing A21. **Fixed 2026-12-21:** `srv.Shutdown` first, then cancel the broker and `broker.Wait()`. Proven by reading the code only; no automated test (the order lives in `main`).
- ✅ **A37 (new) — The email worker logged recipients' email addresses** (`zap.String("to", p.Email)`). Found by reading `worker.go` while fixing A21. **Fixed 2026-12-21:** logs the user ID instead (no identifier for OTP mail). End-to-end run: 2 welcome emails handled, 0 occurrences of the account's email in the whole API log.
- ✅ **A22 — `fetchGoogleProfile` ignores the HTTP status,** so a non-200 can create a user with `email = ""`. Code read. Fix: check the status, and reject an empty email.
  ✅ **Fixed 2026-12-21.** Also caps the body at 1 MiB. Both cases were red first: a user was created.
- ✅ **A26 — 500s are never logged,** and there's no request log (`respondServiceError`'s `default` drops the error). Fix: log in the `default` branch, plus request-logging middleware with a request ID. Phase 9.
  ✅ **Fixed 2026-12-21 (second batch).** `middleware.RequestLog`: `X-Request-ID` (plain incoming IDs kept, others replaced), one log line per request without the query string (the OAuth callback carries the code there), and `respondServiceError`'s default branch logs the cause with that ID.

---

## Phase 3 — Folders (2026-06-30 → 2026-07-23)

**Intended:** create / list root / list children / rename / soft-delete, all scoped by user.

**Went well**
- Parent ownership is checked before create and before listing children, so a user can't attach folders to, or browse, someone else's tree.
- Handlers are thin and use the respond helpers; UUID parsing returns 400 before the service is called.

**Went wrong**
- Delete doesn't cascade (see Phase 1). This is where it becomes user-visible: delete a folder and its contents disappear from view but keep using quota.
- Duplicate names are allowed within one folder. No unique `(user_id, parent_folder_id, name)`.
- `GET /folders/:id` returns only subfolders. There's no endpoint that lists files (`FileRepository.ListByFolder` exists, but nothing calls it).

**Would change:** decide on the cascade (recursive CTE soft-delete vs. refusing to delete a non-empty folder) before building anything on top.

**Decisions that mattered most:** ownership check in the service rather than an FK.

**Fault audit 2026-10-19 — findings from this phase**
- ✅ **A18 — Deleting a folder doesn't touch its contents.** Reproduced: after `DELETE /folders/:id` → `204`, a file inside it was still downloadable, its subfolder was still readable by ID, and `used_storage` was unchanged. **Open.** Fix: either refuse to delete a non-empty folder, or soft-delete the subtree (recursive CTE) and its files in one transaction, refunding their quota.
  ✅ **Fixed 2026-12-21.** Cascade, but **not in one transaction**: stored bytes can't be rolled back, so a rollback after the third of five byte deletes would revive two file rows whose bytes are gone. Each file goes through the existing single-file delete (its own transaction); the folders are soft-deleted last, under `FOR UPDATE` on the subtree (recursive CTE), only once no file is left. Uploads and new subfolders take `FOR SHARE` on their folder inside their transaction, so they either land first and get deleted, or are refused with 404. A failure leaves a smaller, consistent folder; retrying finishes it. Tests: subtree + quota + shared bytes kept, other user 404, store failing on the third delete, 40 rounds of racing uploads/subfolders (each mutation of the locking turns it red). Rows orphaned by the old bug before this fix are not cleaned up.
  - ✅ **A35 (new) — Rename could bring a deleted folder back.** `Update` used GORM `Save`; when its UPDATE matches no row (the folder was deleted after it was read), Save falls back to `INSERT … ON CONFLICT DO UPDATE` and the row returns. Now a one-column `UPDATE … WHERE user_id = ?` that reports `ErrNotFound`. Found while fixing A18; test `TestRenameFolder_DoesNotBringBackADeletedFolder`.
- ✅ **A23 — There's no endpoint that lists files** (third bullet above). **Open.** Fix: `GET /folders/:id/files` and `GET /files?folder_id=` on top of `ListByFolder`, with pagination.
  ✅ **Fixed 2026-12-21 (second batch).** `GET /api/v1/files?folder_id=&limit=&cursor=`, keyset-paginated on `(file_name, id)` (default 100, max 500), opaque cursor, owner check on every page. A test puts two same-named files across a page boundary; ordering by name alone fails it.

---

## Phase 4a — Basic file upload via presigned URLs (≈2026-07-24)

**Intended:** init → presigned PUT → confirm; presigned GET download; delete. The API stays on the control plane.

**Went well**
- Bytes never pass through Go. The 15s server timeouts are fine at any file size.
- One SDK covers MinIO and S3; `ensureBucket` means dev needs no setup.

**Went wrong**
- **`confirm` never checks S3.** No `HeadObject`: a client can confirm a file it never uploaded, and the server records a `StorageObject` for bytes that don't exist.
  **✅ Fixed 2026-10-21 (A4):** confirm calls `StatObject` (a `HEAD` with checksum mode) on the caller's staging key. No object → `422 upload missing or does not match its checksum`. Evidence: confirm with no PUT → `422` (was `201`).
- **The size is whatever the client says.** The presigned PUT isn't bound to a Content-Length, and confirm trusts `req.Size`. Claim 1 byte, upload 5 GB.
  **✅ Fixed 2026-10-21 (A5):** the presigned PUT now signs `Content-Length`, confirm compares the size the store recorded, and quota is charged with the object's real size. Evidence: a 1 MiB PUT to a URL signed for 1 byte → `403 SignatureDoesNotMatch`; confirm → `422`. Before: `201`, charged 1 byte.
- Delete runs four steps with no transaction (file row → decrement → S3 delete → row delete). If a later step fails, earlier ones aren't rolled back. Deleting from S3 before the DB row means a failed row delete leaves a `StorageObject` whose bytes are gone, and the next dedup hit links new users to nothing.
  **✅ Fixed 2026-10-21 (A3).** The audit showed this wasn't hypothetical: it failed on *every* last-reference delete. See A3 below.

**Surprised us:** the presigned design was chosen for scale, but its real cost is trust: once the server stops seeing the bytes, every property of the bytes (existence, size, hash) is only something the client claims.

**Would change:** `HeadObject` on confirm and compare the size (and ideally the checksum, via S3's `x-amz-checksum-sha256`).

**Decisions that mattered most:** presigned URLs.

**Fault audit 2026-10-19 — findings from this phase**
- ✅ **A3 — Deleting the last copy of a file broke that content for everyone.** The old order was: soft-delete the file row → delete the S3 bytes → delete the `storage_objects` row. The last step always failed with `violates foreign key constraint "fk_files_storage_object" (SQLSTATE 23503)`, because the *soft-deleted* file row still references the object. Result: a 500, the bytes gone, the quota not refunded, and a dead `ref_count 0` row left behind. Every later upload of the same bytes was linked to that dead row (even a fully verified upload, since the upsert found the row and skipped the copy), and their downloads failed with `NoSuchKey`.
  **Fixed 2026-10-21:** `Delete` is one transaction: scoped soft delete → refund `StorageObject.Size` → `DecrementRefCount … RETURNING` (locks the row). At 0: `PurgeTombstones` hard-deletes the soft-deleted file rows that still reference the object → delete the object row → delete the S3 bytes **last**. If any step fails, everything rolls back, and the bytes are only removed when nothing else can fail after them. Evidence: last-reference delete → `204` (was `500`); no object row and no file row left; `used_storage` 23 → 0 (was stuck at 23); a later upload of the same bytes downloads correctly (was `NoSuchKey`); 10 concurrent deletes → `{"204":10}`; deleting again → `404`.
- ✅ **A4, A5 — Confirm without an upload, and client-claimed size.** Fixed; see the notes on the bullets above.
- ✅ **A7 — The quota check was check-then-act.** Reproduced: 10 concurrent 50-byte confirms against a 100-byte limit → `300 / 100` used. **Fixed 2026-10-21:** `ReserveStorage` is a conditional `UPDATE` inside the confirm transaction. Evidence: `{"201":2,"422":8}`, `100 / 100`.
- ✅ **A8 — A size near `int64` max overflowed the quota check.** `used + size` wrapped negative, passed, then confirm failed with `bigint out of range` after creating the file row (uncharged). **Fixed 2026-10-21:** `size` is capped at 5 GiB in the DTO (`lte=5368709120`), which is also S3's single-PUT limit, and confirm runs in a transaction. Evidence: `400`.
- ✅ **A10 — The uploader controlled the stored object's Content-Type.** HTML uploaded as `pic.png` with `Content-Type: text/html` was served back as `text/html`, which is stored XSS on the storage origin. **Fixed 2026-10-21:** promotion copies the bytes with `MetadataDirective: REPLACE` and `application/octet-stream`, and the presigned GET forces `ResponseContentType: application/octet-stream` plus `Content-Disposition: attachment; filename*=UTF-8''<name>`. Evidence: the same file now downloads as `application/octet-stream`, as an attachment.
- ✅ **A24 — Presigned URLs use the S3 endpoint the API sees** (`http://localhost:9000`, or `http://minio:9000` inside Docker), which clients can't reach in a container or production setup. **Open.** Fix: a separate public endpoint for presigning (`S3_PUBLIC_ENDPOINT`), or a CDN/domain in front of the bucket.
  ✅ **Fixed 2026-12-21 (second batch).** `S3_PUBLIC_ENDPOINT` (`s3.public_endpoint`): presigned URLs are signed for it, the API still talks to `S3_ENDPOINT`. The host is inside the signature, so rewriting afterwards wouldn't work. Unit test + live: URLs on `127.0.0.1:29000` while the API used `localhost:29000`, download 200.
- **A38 (new, 2026-12-23): download file names with `=`, `:` or `@` gave an invalid header.** The A10 fix (`bf742cd`) builds `Content-Disposition` as `filename*=UTF-8''` + `url.PathEscape(name)`, and `PathEscape` leaves those three characters unescaped, which that form forbids. Found while researching fuzz targets for `TESTING.md`; a standalone Go program running the same expression got `mime: invalid media parameter` for `a=b.txt` and `x:y@z.txt` (8 other names parsed). Browsers not tested. Low: at worst the download gets another name, and `application/octet-stream` still keeps A10 closed. **Open.** Proposed fix: `mime.FormatMediaType` in a `contentDisposition` helper, proven by a round-trip fuzz test seen red first. Page: [`security/findings/A38`](security/findings/A38-download-filename-header.md).

---

## Phase 4b — Deduplication (≈2026-07-24)

**Intended:** skip the upload when the checksum already exists; refcount shared objects; per-user quota.

**Went well**
- Content-addressed keys + File/StorageObject split → dedup came to about 40 lines of service code.

**Went wrong**
- **Confused deputy** (already in CLAUDE.md 4e): know a hash → claim the file → download bytes you never had. `init-upload` also answers "does anyone have this hash?" for any hash.
  **✅ Fixed 2026-10-21 (A2, A16):** possession-scoped dedup. See A2 below.
- **Overwrite** (already in CLAUDE.md 4e): the presigned PUT targets the shared `objects/{checksum}`, so anyone can replace stored bytes.
  **✅ Fixed 2026-10-21 (A1):** nobody gets a URL for `objects/` anymore. See A1 below.
- **Quota underflow — NEW, not in CLAUDE.md.** Confirm charges the client's `req.Size`; delete refunds the real `StorageObject.Size`. Confirm a dedup hit of a 5 GB object claiming `size: 1`, delete it → `used_storage` drops by ~5 GB. Repeat → negative usage → unlimited quota.
  **✅ Fixed 2026-10-21 (A6):** confirm charges `StorageObject.Size`, the same number delete refunds, and a mismatched size claim fails verification. Evidence: claiming 1 byte for a 1 MiB object → `422`; an honest upload charges 1,048,576 and its delete returns `used_storage` to 0 (was −1,048,575).
- The three races already listed under Phase 4e (decrement, find-then-create, check-then-act quota).
  **✅ Fixed 2026-10-21 (A15, A14, A7):** `UPDATE … RETURNING`, an `ON CONFLICT` upsert, and a conditional quota `UPDATE`. See the A-items.

**Surprised us**
- Portfolio report 001 ("Content-Addressable Storage") says both refcount operations are atomic SQL and that the 50-concurrent-confirm case "is tested against a real Postgres". The decrement is two statements, and the repo has no tests. The quota section ("accounting is per user") misses the underflow.
- `ObjectStore` interface, `tx.go`, and `test.txt` (the 4e plan) all date from 2026-08-21: the 4e refactor was started and left unfinished. `fileService` still depends on `*S3Client`, and no repo uses `dbFromContext`.

**Would change:** never trust a client-supplied number for accounting; take size from the `StorageObject` row. Write the concurrency tests before publishing claims about concurrency.

**Decisions that mattered most:** client-side hash dedup (the whole 4e security section comes from it); refcounting over GC.

**Fault audit 2026-10-19 — findings from this phase**
- ✅ **A1 — Anyone could replace a file's contents for everyone (content poisoning).** Every upload URL pointed at the shared `objects/{sha256}` key, and nothing checked the bytes against the hash. Reproduced: Mallory took a URL for `hash(real installer)`, uploaded malware and confirmed; the victim's later upload of the real installer was deduplicated, and their download returned `MALWARE payload`.
  **Fixed 2026-10-21:**
  - Uploads go to a per-user staging key, `staging/{userID}/{sha256}`.
  - The presigned PUT carries `x-amz-checksum-sha256`, so MinIO/S3 rejects bytes that don't match (`XAmzContentChecksumMismatch`).
  - That header isn't part of the URL signature, so confirm doesn't rely on it. It reads the SHA-256 the *store* recorded (`HEAD` with checksum mode): an upload sent without the header has none, and fails.
  - Only then is the staged object copied to `objects/{sha256}`, with `CopySourceIfMatch` on the ETag that was checked, so a re-upload in between can't slip through. The staged copy is then deleted.
  - A lifecycle rule expires unconfirmed staging objects after 1 day.

  Evidence: evil bytes with the header → `400 XAmzContentChecksumMismatch`; without it → stored in staging, but confirm → `422`; 0 object rows for the hash; the victim downloads the real installer.
- ✅ **A2 — Knowing a hash was enough to download the file.** Reproduced: Bob, holding only the hash of Asha's private notes, confirmed it and downloaded them. **Fixed 2026-10-21:** possession-scoped dedup. The upload may be skipped only if the caller already owns a live file with that checksum (`files.UserHasLiveCopy`). Everyone else uploads, and storage is still shared, because a verified upload of existing content just adds a reference. Evidence: Bob → `deduplicated: false`, confirm without bytes → `422`; Asha re-uploading her own file → `deduplicated: true`; Bob uploading the real bytes → `201`, still 1 object row (`ref_count 3`).
- ✅ **A6 — Quota underflow.** Fixed; see the bullet above.
- ✅ **A14 — Concurrent first confirms of new content** both `INSERT`ed, and the loser hit `idx_storage_objects_checksum` → 500 (1 of 10). **Fixed 2026-10-21:** a single `INSERT … ON CONFLICT (checksum) DO UPDATE SET ref_count = ref_count + 1 RETURNING …`. Evidence: 10 concurrent confirms → `{"201":10}`, `ref_count` 10 = 10 file rows.
- ✅ **A16 — `init-upload` told anyone whether *any* user stored a file.** **Fixed 2026-10-21** with A2: `deduplicated: true` now only reflects the caller's own files.
- ✅ **A17 — Checksums weren't normalised.** The same bytes with an uppercase hash became a second object, and the `hexadecimal` validator also accepted a `0x` prefix. **Fixed 2026-10-21:** `normalizeChecksum` lowercases and requires `^[0-9a-f]{64}$`. Evidence: uppercase → `deduplicated: true` for its owner; `0x…` → `400`.

- ✅ **A33 (found 2026-11-08) — Cross-tenant theft via server-side copy on the presigned PUT.** The upload PUT signs only Content-Length + the checksum header, so it does not forbid `x-amz-copy-source`. Because content lived at the guessable key `objects/{sha256}`, an attacker who knew only a victim’s hash could init-upload, PUT with `x-amz-copy-source: /hashvault/objects/{hash}` and an empty body (MinIO copies the victim’s real bytes into the attacker’s staging key), then confirm (the staged SHA-256 now matches) and download it. This is A2’s theft again, through the *upload* path instead of the dedup skip. Reproduced across 4 header variants: `PUT=200 confirm=201 read victim bytes=true`.
  **Fixed 2026-11-08:** object keys are opaque — `objects/{HMAC-SHA256(S3_KEY_SECRET, checksum)}` instead of `objects/{checksum}`. A known hash can no longer name another user’s object, so `x-amz-copy-source` points at a nonexistent key. Still deterministic, so dedup is intact. New required env var `S3_KEY_SECRET`. Evidence after fix: all 4 variants → `PUT=404 NoSuchKey`, confirm `422`; the 13 earlier fixes still hold. Defence-in-depth still owed: presign with a storage credential scoped to `PutObject staging/*` and no `GetObject objects/*`. See Decisions.md 2026-11-08.

**Introduced by the fixes (2026-10-21), accepted for now**
- Two users with the same file now each upload it once (bandwidth). Storage is still shared. That's the trade-off of possession-scoped dedup.
- **The upload API changed.** Clients must send `x-amz-checksum-sha256` (returned in `upload_headers`); a client that doesn't gets `422` at confirm.
- The S3 copy (confirm) and S3 delete (delete) run inside the DB transaction, so each holds a pooled connection for one network call.
- If the final `COMMIT` fails *after* the S3 delete succeeded, the object row comes back without its bytes. The window is tiny; a reconciling GC job would close it.
- Rows broken by the old delete code (`ref_count <= 0`) aren't repaired automatically. Clean them up once with: `DELETE FROM files WHERE deleted_at IS NOT NULL AND storage_object_id IN (SELECT id FROM storage_objects WHERE ref_count <= 0); DELETE FROM storage_objects WHERE ref_count <= 0;`

---

## Phase 10a: CI, the test job (2026-12-23)

**Intended:** run TESTING.md checks 1-4 on GitHub for every push to `main` and every pull request, so a red result is visible before a merge; a README badge. The Dockerfile and image push are Phase 10b.

**Went well**
- Rehearsing CI on a fresh Linux clone (inside `golang:1.26.12`) predicted GitHub exactly: green locally, then green in run #1 (lint 2m59s, govulncheck 0m39s, tests 2m29s).
- The commands live in the Makefile, so `make lint`, `make vuln` and `make test-integration` are the CI jobs, with the same pinned versions.
- The gate was proven, not assumed: a throwaway pull request with one failing test (run #2) went red in Tests only, with lint and govulncheck green.

**Went wrong**
- `make lint` had called `golangci-lint`, which was never installed or configured: the target never worked on this machine.
- `gofmt -l` on Windows listed 52 of the 58 Go files, all for CRLF line endings, not formatting. `.gitattributes` (`*.go text eol=lf`) brought it to the 6 real ones, which were then formatted.
- The local CI rehearsal printed "ALL GREEN" after staticcheck's download failed (`unexpected EOF` from the module proxy), because `make ... | grep ...` reports grep's exit code. The workflow itself never pipes.
- I first recorded the gosec finding (G124 on the OAuth state cookie) as a new rule turning old code red. It wasn't: G124 exists since gosec v2.26.0 (April 2026), and the cookie was new code from 2026-12-21 that no gosec run had seen. Corrected in Decisions.md the same day.

**Surprised us:** lint is the slowest job, slower than the integration tests, because `go run tool@version` compiles staticcheck and gosec from source on every run.

**Would change:** cache the built tools, keyed on the Makefile's versions; run actionlint in CI.

**Decisions that mattered most:** pinning (tools by version, actions by commit SHA); the Makefile as the one definition of each check.

**Predictions I got wrong:** none to review; predictions were skipped ("skip and go").

**Merged:** pull request #1 merged on GitHub as `bbda733`; run #3 on `main` green, so the README badge shows green.

**Still open:** branch protection on `main` (the setting that actually blocks a red merge; GitHub reports no rules on `main` yet); `e2e.yml` and `nightly.yml` (TESTING.md item 18). Full write-up: `JIT/Phase10a.md`.

---

## Fault audit index (2026-10-19)

32 findings from a code read plus probes against a fresh stack on 2026-10-19; fixes verified 2026-10-21. "Evidence" says how each one was found: **run** = reproduced against the running system, **code** = found by reading only. Details are under each phase above.

| ID | Finding | Phase | Evidence | Status |
|---|---|---|---|---|
| A1 | Content poisoning via the shared `objects/{sha256}` key | 4b | run | ✅ staging key + store-verified SHA-256 + conditional copy |
| A2 | Hash alone gives access to another user's file | 4b | run | ✅ possession-scoped dedup |
| A3 | Deleting the last copy breaks that content for everyone | 4a | run | ✅ one transaction, tombstones purged, S3 deleted last |
| A4 | Confirm without an upload succeeds | 4a | run | ✅ `StatObject` on the staging key |
| A5 | Size is whatever the client claims | 4a | run | ✅ signed `Content-Length` + stored size |
| A6 | Quota driven negative (charge ≠ refund) | 4b | run | ✅ charge `StorageObject.Size` |
| A7 | Quota check-then-act race (300/100) | 1 / 4a | run | ✅ conditional `UPDATE` (`ReserveStorage`) |
| A8 | `int64` overflow in the quota check | 4a | run | ✅ 5 GiB cap + transaction |
| A9 | Refresh rotation `GET`+`DEL` race | 2 | run | ✅ `GETDEL` (2026-12-21) |
| A10 | Stored XSS via uploader-controlled Content-Type | 4a | run | ✅ octet-stream + attachment |
| A11 | Dev Compose exposed (Redis no password, `0.0.0.0`) | 0 | run | ✅ loopback ports + `requirepass` (2026-12-21) |
| A12 | OAuth links by unverified email | 2 | code | ✅ `verified_email` + never join a password account (2026-12-21) |
| A13 | OAuth state not browser-bound | 2 | code | ✅ state cookie (2026-12-21) |
| A14 | Concurrent first confirms → 500 | 4b | run | ✅ `ON CONFLICT` upsert |
| A15 | `DecrementRefCount` UPDATE-then-SELECT race | 1 | run | ✅ `UPDATE … RETURNING` in a transaction |
| A16 | `init-upload` existence oracle | 4b | run | ✅ (with A2) |
| A17 | Checksum case not normalised; `0x` accepted | 4b | run | ✅ `normalizeChecksum` |
| A18 | Folder delete doesn't cascade | 3 | run | ✅ per-file deletes, folders last under locks (2026-12-21) |
| A19 | Logout fails open | 2 | run | ✅ `503` (2026-12-21) |
| A20 | Login timing, signup race, 72-byte passwords, email case | 2 | run | ✅ dummy hash, 23505 → 409, byte limit, `lower(email)` index (2026-12-21) |
| A21 | Worker/publisher never reconnect | 2 | run | ✅ supervised reconnect + `/ready` (2026-12-21) |
| A22 | Google profile status ignored | 2 | code | ✅ status + empty email checked (2026-12-21) |
| A23 | No endpoint lists files | 3 | code | ✅ `GET /files`, keyset pages (2026-12-21) |
| A24 | Presigned URLs use the internal S3 host | 4a | code | ✅ `S3_PUBLIC_ENDPOINT` (2026-12-21) |
| A25 | Unused config, placeholder secrets accepted | 0 | code | ✅ `checkSecret` (2026-12-21) |
| A26 | 500s never logged, no request log | 2 | run | ✅ request IDs, access log, 500 cause logged (2026-12-21) |
| A27 | No body limit; all proxies trusted | 0 | code | ✅ 1 MiB body limit, no trusted proxies by default (2026-12-21) |
| A28 | `IncrementRefCount` ignored `RowsAffected` | 1 | code | ✅ replaced by the upsert |
| A29 | Dev SQL log prints password hashes | 0 | code | ✅ parameterized SQL log (2026-12-21) |
| A30 | Unpinned images | 0 | code | ✅ every image pinned (2026-12-21) |
| A31 | Share-link repo not user-scoped | 1 | code | ✅ owner-scoped share links (2026-12-21) |
| A32 | No automated tests | — | — | ✅ 2026-12-21: testcontainers harness; 57 test functions incl. the Phase 4e suite #1–#5, each original bug re-introduced in a scratch copy fails one |
| A33 | Cross-tenant copy via `x-amz-copy-source` on the presigned PUT | 4b | run | ✅ opaque HMAC object key (2026-11-08) |
| A34 | Known-vulnerable deps / Go toolchain (govulncheck) | 0 | run | ✅ deps bumped (2026-11-08); toolchain go1.26.11 + quic-go v0.59.1, govulncheck 0 reachable (2026-12-07); go 1.26.12 + x/net v0.64.0 for three new net/http advisories (2026-12-21) |
| A35 | Rename resurrects a deleted folder (GORM `Save` falls back to an upsert) | 3 | run | ✅ one-column `UPDATE` (2026-12-21) |
| A36 | Shutdown closed RabbitMQ before HTTP drained | 0 | code | ✅ broker closes after `srv.Shutdown` (2026-12-21) |
| A37 | Email worker logged recipients' addresses | 2 | code | ✅ user ID only (2026-12-21) |
| A38 | Download file names with `=`, `:` or `@` gave an invalid `Content-Disposition` | 4a | code | open: fix proposed (`mime.FormatMediaType`), found 2026-12-23 |

**Totals:** 37 fixed, 0 open (A1–A37), 2026-12-21. Since then: A38 open (2026-12-23), so 38 found, 37 fixed. One page per finding, with how it was found and proven: [`security/`](security/README.md). Still owed as defence in depth: a down-scoped upload credential (A33), and an outbox for events published while the broker is down (A21).

## Follow-up fault audit (2026-11-08)

Re-verified the 2026-10-21 fixes and attacked the upload path from new angles,
against a throwaway loopback-only `hvaudit` stack (same images). Tools: `go
build/vet/test`, `gofmt`, `staticcheck` (clean), `gosec` (0 issues), `govulncheck`,
a git-history secret scan (nothing committed), and two Node probe scripts.

- **All 13 previously-fixed findings still hold** (A1–A8, A10, A14–A17), re-reproduced.
- **A33 (new, high, fixed):** `x-amz-copy-source` on the presigned PUT let a client
  server-side-copy another user’s `objects/{hash}` and download it — A2 via the upload
  path. Fixed with opaque HMAC object keys (`S3_KEY_SECRET`). Recorded under Phase 4b.
- **A34 (new, medium, partial):** govulncheck flagged 18 reachable advisories. Bumped
  `amqp091-go 1.12.0→1.14.0`, `x/net 0.56→0.60`, `x/text 0.40→0.42` (clears the module
  ones). The rest are stdlib CVEs (net/http, crypto/tls, crypto/x509, mime/multipart)
  that need a Go 1.26.10 toolchain. Add govulncheck to CI (Phase 10).
- **A25 reminder:** the JWT secrets in the local `.env` are still the `.env.example`
  placeholders (values not printed). Rotate before any deployment.

Full log: `security-audit-2026-11-08.txt` at the repo root.

**A34 closed (2026-12-07).** Pinned `toolchain go1.26.11` in `go.mod` (the go command
fetches it automatically with `GOTOOLCHAIN=auto`). Going to 1.26.10 as the audit planned
was not enough: by now govulncheck also flagged GO-2026-6859 (net/http HTTP/1 server crash,
MaxBytesReader header race, fixed in 1.26.11) and GO-2026-5676 (quic-go QPACK memory
exhaustion, reachable through amqp091, fixed in quic-go v0.59.1). After both bumps:
`go build`/`go vet` clean, govulncheck "Your code is affected by 0 vulnerabilities"
(3 unreachable module advisories remain). The Phase 10 Dockerfile builder image must use Go 1.26.11+.
