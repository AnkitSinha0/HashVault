# Decisions

> Entries for Phases 0–4b were reconstructed on 2026-09-25 from code, in-code comments, and commit history. Dates are commit dates, or file dates for work not yet committed (Phase 3 handler/DTO, Phase 4a/4b). Where the reasoning at the time was not written down, the entry says "(reconstructed)". Every `Would flip if:` line was added on 2026-09-30, after the fact, so all of them are marked "(reconstructed)".

## [2026-06-20] Modular monolith: one binary runs the API and the queue worker
Why: One deploy, one process to debug, and no network hops between modules. The boundaries are enforced through interfaces (repo → service → handler), so a module can be pulled out later if it ever needs to scale on its own. The email worker is a goroutine in the same process, reading RabbitMQ deliveries.
Alternative considered: microservices from day one — rejected because a single developer would pay the distributed-systems cost (deploys, tracing, network failures) before there's any load that needs it.
Would flip if: one module needs to scale, deploy or fail on its own. For example, the email worker's load or failure domain diverges from the API's, or a second team owns a module. Then extract that module along its existing interface. (reconstructed)

## [2026-06-20] Secrets only in env; non-secret tuning in a committed `config.yaml`; env overrides yaml
Why: `config.yaml` holds pool sizes, TTLs and the region, and is safe to commit. DSNs, JWT secrets and S3 keys never touch git. `.env` is only a dev convenience (`godotenv` is silent when it's missing). In prod the same keys arrive as real env vars from ECS.
Alternative considered: everything in `.env` — rejected because non-secret defaults would then be undocumented and not shared across the team.
Would flip if: the binary has to start with no files next to it, as in a distroless container or when started from another folder. Then defaults in code plus env only (the ForgeOps choice) beats a yaml that must sit in the working directory. (reconstructed)

## [2026-06-20] Fill the config struct field-by-field with `viper.GetX`, not `viper.Unmarshal`
Why: This reversed the first version. `Unmarshal` goes through mapstructure, which matches Go field names without underscores (`MaxOpenConns` → `maxopenconns`), so it never matches yaml keys like `max_open_conns`. Making it work needs a `mapstructure:` tag on every field. The explicit `GetString("database.max_open_conns")` makes each mapping visible, which suits a learning codebase. Side effect not recorded at the time: with `AutomaticEnv`, `Unmarshal` also skips keys that exist only in env (like `database.dsn`, which isn't in the yaml). Explicit `Get` calls don't have that gap.
Alternative considered: `Unmarshal` + `mapstructure` tags on every field — rejected as tag noise on every struct.
Would flip if: the config grows to dozens of keys. Then one tagged `Unmarshal`, with every env-only key registered (`BindEnv`/`SetDefault`), is less code than one `Get` per field. (reconstructed)

## [2026-06-20] Run Gin inside our own `http.Server` with timeouts; drain for 30s on SIGINT/SIGTERM
Why: Gin's `r.Run(":8080")` uses a server with no timeouts and no way to stop it gracefully. `ReadTimeout`/`WriteTimeout` of 15s stop slow clients (slowloris) from holding connections, and `IdleTimeout` of 60s closes idle keep-alives. On SIGTERM (`docker stop`, an ECS deploy), `srv.Shutdown` stops accepting and lets requests in flight finish instead of cutting them off. Present since the first `main.go` (`a0d662d`). (reconstructed)
Alternative considered: `r.Run(":8080")` — rejected because it has no timeouts and no graceful stop.
Would flip if: a reverse proxy in front (ALB, nginx) already enforces client timeouts and the process is never stopped mid-request (a throwaway demo). Streaming responses (SSE, proxied downloads) don't flip the choice; they need per-route write deadlines instead of the server-wide 15s. (reconstructed)

## [2026-06-21] Set explicit Postgres pool limits (25 open / 5 idle / 300s max lifetime)
Why: `database/sql` has no limit on open connections by default. Under a burst, the app can open more connections than Postgres's `max_connections` allows and take the DB down for everyone. The lifetime cap retires connections that went stale after a DB restart or network blip.
Alternative considered: driver defaults — rejected because of the unlimited open connections.
Would flip if: a pooler such as PgBouncer or RDS Proxy sits in front and queues excess clients itself. Then Postgres is protected there, and the app-side cap only needs to be high enough not to throttle. (reconstructed)

## [2026-06-23] Split a logical `File` from a physical `StorageObject`
Why: A `File` is one user's name for some bytes: owner, folder, filename, mime type. A `StorageObject` is the bytes themselves: checksum, S3 key, size, ref_count. Many `File` rows can point to one `StorageObject`, so identical content is stored once, and `ref_count` decides when the S3 object can be deleted. This split is what makes dedup (Phase 4b) and later content-defined chunking (Phase 13) possible without a schema rewrite.
Alternative considered: one `files` table with a blob/S3 key per row — rejected because every upload of the same bytes would cost a separate copy in S3, and adding dedup later would mean migrating every row.
Would flip if: cross-user dedup stops being possible or wanted. For example, per-user encryption keys turn identical plaintexts into different ciphertexts, so a separate bytes table would buy nothing. (reconstructed)

## [2026-06-21] UUID primary keys, generated in the app (`BeforeCreate`)
Why: IDs show up in URLs (`/files/:id`). With sequential integers, anyone can guess other users' resource IDs and see how many rows exist. Generating the ID in Go means the service knows it before the INSERT. (reconstructed)
Alternative considered: `bigserial` — rejected because the IDs can be enumerated; DB-side `gen_random_uuid()` — rejected because GORM wouldn't know the ID until the insert returns (reconstructed).
Would flip if: IDs never leave the server (internal join tables), or insert locality matters at high write volume. Random v4 UUIDs scatter B-tree inserts, and a `bigserial` or a time-ordered UUIDv7 avoids that. (reconstructed)

## [2026-06-24] Nullable `*uuid.UUID` for parent folder, with SQL `NULL` meaning root
Why: A plain `uuid.UUID` can't express "no parent". Its zero value is `uuid.Nil` (`00000000-…`), which looks like a real ID and would need magic-value checks everywhere. A pointer maps directly to SQL `NULL`, and the repo turns `nil` into `IS NULL`.
Alternative considered: `uuid.Nil` as a "root" sentinel — rejected because of the magic value. A real per-user root-folder row — not chosen because it's an extra row to create on signup and to protect from deletion (reconstructed).
Would flip if: the root needs its own data, such as sharing a whole drive, per-root permissions or quota. Then a real per-user root-folder row earns its cost. (reconstructed)

## [2026-06-24] Repositories return their own `ErrNotFound` sentinel, not `gorm.ErrRecordNotFound`
Why: If services checked `gorm.ErrRecordNotFound`, every service would depend on GORM. Swapping to pgx/sqlx later would mean touching business logic. Each repo translates the error at the boundary, so services see only `repositories.ErrNotFound`. Other errors pass through unchanged because they are real failures, not a missing row.
Alternative considered: return GORM errors directly — rejected because it couples the service layer to the ORM.
Would flip if: GORM becomes a permanent, deliberate dependency that services already use directly (scopes, `*gorm.DB` transactions). Then the translation layer protects nothing. (reconstructed)

## [2026-06-24] Counters use atomic SQL expressions via `UpdateColumn`
Why: `used_storage` and `ref_count` change with `gorm.Expr("col + ?")`, which is one statement, so concurrent requests can't lose each other's updates. The code uses `UpdateColumn` rather than `Update` so that changing a counter doesn't fire hooks or bump `updated_at`.
Alternative considered: read the row, change the value in Go, `Save` — rejected because it's two round trips and two concurrent requests would overwrite each other.
Would flip if: the new value depends on logic SQL can't express. Then read-modify-write is right, but inside a transaction with `SELECT … FOR UPDATE`, never a plain `Save`. (reconstructed)

## [2026-06-29] Tenant scoping is inside the repo query (`WHERE id = ? AND user_id = ?`)
Why: `FindByID`, `ListBy*`, and `Delete` on files and folders require `userID` as a parameter. A service can't forget the ownership check, because it can't call the method without one. Another user's resource returns `ErrNotFound`, the same as one that doesn't exist, so no existence information leaks. (reconstructed)
Alternative considered: fetch by ID, then compare `UserID` in the service — rejected because each call site has to remember to compare. One missed check is an IDOR bug, and a 403 confirms the resource exists (reconstructed).
Would flip if: access becomes richer than ownership (shared folders, team roles). `AND user_id = ?` can't express "shared with me", so the check moves to a policy layer in the service, or to Postgres row-level security. (reconstructed)

## [2026-06-25] Access token is a 15-min HS256 JWT; refresh token is an opaque random string stored in Redis
Why: The access token is checked on every request without a DB/Redis lookup, and 15 minutes limits the damage if one leaks. The refresh token is 32 random bytes with no payload. It's valid only while its Redis key exists, so logout and rotation can revoke it immediately. A JWT can't be revoked before it expires.
Alternative considered: refresh token as a long-lived signed JWT — rejected because it can't be revoked without a denylist, and a denylist brings back the lookup that stateless tokens were supposed to avoid. (The config still requires `JWT_REFRESH_SECRET`, which nothing reads — see retro.)
Would flip if: there's no server-side store to check against (verification at the edge or offline). Then a signed refresh token with a short lifetime is acceptable, if immediate revocation can be given up. (reconstructed)

## [2026-06-25] Refresh tokens are stored as `sha256(token)`, not bcrypt and not plaintext
Why: If Redis leaks (a dump, or someone with RedisInsight access), the attacker should get nothing they can use. SHA-256 is enough here because the token is 256 bits of randomness, so there's nothing to brute-force. The hash also has to be deterministic, because the key is looked up by it (`refresh_token:{sha256}`). (reconstructed)
Alternative considered: bcrypt — rejected because it's salted, so the token can't be looked up by key, and it's deliberately slow, which only matters for low-entropy passwords (reconstructed). Plaintext — rejected because a Redis dump would expose live sessions.
Would flip if: the token has low entropy (user-chosen, or a 6-digit OTP). Then a fast unsalted hash can be brute-forced, and a slow salted hash with lookup by a separate ID is needed. (reconstructed)

## [2026-06-25] Access-token validation pins the signing algorithm to HMAC
Why: `ValidateAccessToken` rejects any token whose `alg` isn't HMAC before handing over the key. That blocks the classic alg-confusion attacks (`alg: none`, or RS/HS swapping). (reconstructed)
Alternative considered: trust the token's `alg` header — rejected because the token would choose how it gets verified.
Would flip if: never toward trusting the header. If other services have to verify tokens, the pin moves to an asymmetric algorithm (EdDSA/RS256), and it's still a pin. (reconstructed)
Corrected 2026-10-15 (JIT Phase 2 §3.1): the pin is not what stops `alg: none`. With the check removed, golang-jwt v5 still rejected a `none` token (it requires `jwt.UnsafeAllowNoneSignatureType` as the key). Here the pin is defense in depth against RS/HS confusion once an asymmetric key appears. `jwt.WithValidMethods([]string{"HS256"})` would be the tighter pin; it also excludes HS384/HS512.

## [2026-06-27] Welcome email goes through RabbitMQ, fire-and-forget; registration never waits on it
Why: A slow or down SMTP server/queue must never make signup fail or slow down. `Publish` logs errors and returns nothing, so callers can't depend on it. The consumer uses `Prefetch(1)`, and it Nacks malformed payloads without requeue so a poison message can't loop forever.
Alternative considered: send SMTP inline in the request — rejected because of the added latency and because it couples signup to the mail provider being up. Transactional outbox — not done; it's the stronger guarantee, but a lost welcome email is an acceptable loss.
Would flip if: the message must not be lost (OTP, password reset, billing). Then the right choice is a transactional outbox, or at least publisher confirms, not fire-and-forget. (reconstructed)
Note 2026-10-15 (JIT Phase 2 §3.2): after a broker restart, publisher and worker never recover. Every later publish fails, the queue shows 0 consumers, and `/health` stays ok. "Acceptable loss" was meant for one email, not for all of them until the next deploy.

## [2026-07-22] Refresh fails closed: any Redis error on `/refresh` returns 401
Why: For an auth check, "can't verify" has to mean "deny". Rate limiting (Phase 7) will deliberately fail open instead, so the Redis failure policy is chosen per use case, not globally.
Alternative considered: fall back to allowing the refresh — rejected because a Redis outage would then disable token revocation.
Would flip if: for a specific low-risk check, availability is worth more than enforcement. The Phase 7 rate limiter is that case. For auth, never. (reconstructed)
Note 2026-10-15 (JIT Phase 2 §3.5): confirmed: `/refresh` with Redis stopped → 401. But `Logout` ignores its `DEL` error and fails *open*: it returned `200 logged out` during the outage, and the same token refreshed once Redis was back.

## [2026-07-22] OAuth: CSRF state in Redis with a 10-min TTL; a Google login is linked to any existing account with the same email
Why: Redis TTL gives single-use, self-expiring state with no cleanup job. Linking by email means one person gets one account whether they signed up with a password or with Google. (reconstructed)
Alternative considered: a separate account per provider — rejected as duplicate accounts. Linking has a pre-account-takeover risk, recorded in the retro.
Would flip if: the provider's email can't be trusted as verified (no `verified_email`, or a provider that lets users set any email). Then don't auto-link: require a login to the existing account first. (reconstructed)

## [2026-07-23] Check parent-folder ownership in the service, not with a DB foreign key
Why: A foreign key only proves the parent folder exists, not that it belongs to the caller. `folders.FindByID(parentID, userID)` before the insert proves both, so a user can't attach a folder under someone else's tree by guessing its UUID. (reconstructed)
Alternative considered: an FK constraint on `parent_folder_id` — it doesn't check ownership, so it would still need the service check.
Would flip if: ownership is encoded in the key. A composite FK `(user_id, parent_folder_id) → folders(user_id, id)` makes Postgres enforce existence and ownership together, and the service check becomes defence in depth. (reconstructed)

## [2026-07-24] File bytes go straight between client and S3 via presigned URLs; the API only handles metadata
Why: Bytes never pass through the Go process, so memory, bandwidth and the 15s server write timeout don't depend on file size, and the API scales by request count rather than GB. Upload is two steps: `init-upload` returns a presigned PUT, then `confirm` writes the DB rows.
Alternative considered: stream uploads through the API — rejected because every byte would cost the server twice (in and out), and large files would hit the timeouts. Cost of this choice: the server never sees the bytes, so it can't verify what was uploaded (see retro).
Would flip if: the server must see the bytes before they are stored (virus scan, server-side hashing to close the dedup hole, content moderation), or files are small enough that one request beats two. (reconstructed)

## [2026-07-24] One AWS SDK for both MinIO (dev) and S3 (prod), switched by endpoint config
Why: The same code path runs in dev and prod. A non-empty `S3_ENDPOINT` turns on path-style addressing for MinIO. `ensureBucket` creates the bucket at startup so dev needs no manual setup.
Alternative considered: `minio-go` in dev — rejected because two clients would mean the dev path isn't the prod path.
Would flip if: prod isn't AWS S3, e.g. MinIO itself in prod, or a store whose features the AWS SDK doesn't expose. (reconstructed)

## [2026-07-24] Dedup by client-supplied SHA-256 before upload; S3 key is `objects/{checksum}`
Why: The client hashes the file locally. If `init-upload` finds that checksum already stored, the client skips uploading altogether — the biggest bandwidth saving dedup can give. The content-addressed key means identical bytes always go to the same object.
Alternative considered: the server hashes after upload — rejected at the time because the client would always upload in full, which removes most of the dedup benefit. This choice is the root of the confused-deputy and quota bugs in the retro; Phase 4e revisits it.
Would flip if: users don't trust each other, which they don't. An unverified client hash can't be allowed to grant access to someone else's bytes, so server-side verification or possession-scoped dedup is right. Phase 4e makes that call. (reconstructed)

## [2026-07-24] Reference counting to decide when to delete an S3 object
Why: `ref_count` is kept on the `StorageObject` row. When a delete brings it to zero, the S3 object and the row are removed right away, so storage is freed as it's released and there's no background job.
Alternative considered: periodic mark-and-sweep of unreferenced objects — rejected because it needs a scheduler and a full scan. Its advantage, which we gave up: it tolerates crashes and races. Pure refcounting has to be exactly right under concurrency, and the current decrement isn't (Phase 4e).
Would flip if: decrements can't be made exactly-once, e.g. multi-step deletes without a transaction, or crashes between steps. Then a periodic sweep is needed as a safety net or as the replacement. (reconstructed)
Note 2026-10-21: the flip condition was real. Deletes were multi-step without a transaction, and every last-reference delete failed halfway (retro A3). Refcounting is kept, but now inside one transaction; see the 2026-10-21 delete entry below.

## [2026-10-21] Uploads go to a per-user staging key; the store's own SHA-256 decides whether they are accepted
Why: The client used to upload straight to the shared `objects/{sha256}` key, and nothing checked the bytes against the hash, so anyone could plant different bytes under a popular file's hash (retro A1). Now `init-upload` presigns a PUT to `staging/{userID}/{sha256}`, signed for the exact `Content-Length` and sent with `x-amz-checksum-sha256`; S3/MinIO rejects bytes that don't match. Confirm reads the checksum and size the *store* recorded (`HEAD` with checksum mode) and only then copies the object to `objects/{sha256}`, conditional on the ETag it checked. The header isn't covered by the URL signature, so a client can leave it off, but then the store records no SHA-256 and confirm refuses. Tested against MinIO on 2026-10-21. The bytes still never pass through the API.
Alternative considered: the server re-hashes the staged bytes itself (`GetObject` + SHA-256) — rejected because it pulls every upload through the API, the cost presigned URLs exist to avoid. Challenge-response on the claimed hash — weaker (it proves knowledge of parts of the file, not that the stored bytes match) and an extra round trip.
Would flip if: the object store can't verify and report SHA-256 checksums (some S3-compatible stores can't). Then re-hash on the server, ideally in a worker rather than in the confirm request.

## [2026-10-21] Dedup is scoped to possession: only the owner of a copy may skip the upload
Why: Skipping the upload whenever the hash existed meant that knowing a hash was enough to get the file (retro A2), and `init-upload` told anyone whether a file existed anywhere (A16). Now the upload may be skipped only when the caller already owns a live file with that checksum. Everyone else uploads, and a verified upload of existing content just adds a reference, so storage is still shared.
Alternative considered: global dedup with server-side proof (the client uploads anyway and the server verifies before linking) — that's what this is for non-owners. Challenge-response proofs of possession (hash random byte ranges) — saves the bandwidth, but more protocol to get right.
Would flip if: cross-user duplicate uploads become a meaningful share of bandwidth (popular public files). Then add a proof-of-possession challenge for files above a size threshold.

## [2026-10-21] File delete is one transaction; the S3 bytes are deleted last, while the object row is locked
Why: The old delete ran four independent steps and deleted the S3 bytes before the `storage_objects` row. The row delete always failed on `fk_files_storage_object`, because the soft-deleted file row still references it. That left a dead row whose bytes were gone, and later uploads of the same content were linked to it (retro A3). Now one transaction runs: scoped soft delete → refund the object's size → `UPDATE … RETURNING ref_count` (locks the row) → at zero, hard-delete the soft-deleted file rows that still reference the object → delete the object row → delete the S3 object. A failure anywhere rolls back. Because the row stays locked until commit, a concurrent confirm of the same content waits and can't reuse bytes that are being deleted.
Alternative considered: mark-and-sweep GC (set `ref_count` to 0, and a job later deletes rows and bytes after a grace period) — more robust to crashes, but it needs a scheduler and its own race handling against confirms. `ON DELETE CASCADE` on the FK — would remove soft-deleted file rows silently, from any code path.
Would flip if: S3 latency makes holding a transaction (and a pooled connection) across the delete call too costly, or a commit failing after the S3 delete (row back, bytes gone) is ever observed. Then switch to GC with a grace period.

## [2026-10-21] Counters and quota change in single SQL statements: upsert, `UPDATE … RETURNING`, conditional `UPDATE`
Why: Three check-then-act races were reproduced: concurrent first confirms → 500 (A14), concurrent deletes both seeing zero (A15), and the quota ending at 300/100 (A7). Each is now one statement that decides and writes atomically: `INSERT … ON CONFLICT (checksum) DO UPDATE SET ref_count = ref_count + 1 RETURNING …, (xmax = 0) AS inserted`; `UPDATE … SET ref_count = ref_count - 1 … RETURNING ref_count`; and `UPDATE users … WHERE used_storage + ? <= storage_limit`, where 0 rows affected means over quota. Quota is charged with the object's real size, the same number delete refunds (A6).
Alternative considered: `SELECT … FOR UPDATE` then write — correct, but more round trips. `SERIALIZABLE` isolation — correct, but it needs retry loops everywhere.
Would flip if: the decision needs logic SQL can't express in one statement. Then lock the row with `SELECT … FOR UPDATE` inside the transaction.

## [2026-10-21] Stored files are always served as opaque attachments
Why: The uploader controlled the stored object's Content-Type, so HTML uploaded as `pic.png` was served as `text/html` on the storage origin (stored XSS, A10). Promotion now replaces the object's metadata with `application/octet-stream`, and the presigned GET forces `application/octet-stream` plus `Content-Disposition: attachment; filename*=UTF-8''<name>`. The bytes are shared across users, so the per-file name lives on the download URL, not on the object.
Alternative considered: serving the user's declared MIME type — that's the hole. An allowlist of safe inline types — needs maintenance, and still renders on the storage origin.
Would flip if: in-browser previews are needed. Then serve inline content from a separate, cookie-less domain with a strict CSP.

## [2026-12-21] A Google login never joins an account that has a password
Why: Registration doesn't verify email addresses, so anyone can register `victim@gmail.com` with a password before the victim ever signs in. Linking the victim's later Google login to that row would give both people one account (retro A12). Google's `verified_email` is now required, and an existing account with a password answers `409` instead of being joined. OAuth-only accounts (no password) are still found by email.
Alternative considered: link after a login to the password account (the retro's suggested fix) — correct, but it needs a linking flow and UI that don't exist yet. Match by Google's stable `id` (`sub`) instead of email — better, and needs a column plus migration of existing OAuth users.
Would flip if: registration verifies addresses (then the password owner provably owns the email too), or an explicit "connect Google" flow ships.

## [2026-12-21] Folder delete cascades file by file, and the folders go last
Why: A deleted folder left its files downloadable and still charged (retro A18). One transaction for the whole subtree looks atomic, but stored bytes can't be rolled back: after the third of five byte deletes fails, the rollback would restore two file rows whose bytes are already gone. So each file goes through the existing single-file delete (one transaction each, bytes last), and the folders are soft-deleted at the end, under `FOR UPDATE` on the whole subtree, only if no file is left. Inserts into a folder take `FOR SHARE` on it inside their transaction, so a racing upload either commits first and is deleted on the next pass, or waits and then gets 404. A failure halfway leaves a smaller, consistent folder; the client retries.
Alternative considered: refuse to delete a non-empty folder — simplest and safe, but with no endpoint that lists files (A23) a client can't empty one. Soft-delete everything in one transaction and purge bytes later with a GC job — truly atomic for the user, but needs the scheduler this project has avoided so far (see the 2026-10-21 delete entry).
Would flip if: folders get large enough that a request times out while deleting them (then move the per-file loop to a background job and hide the folder at once), or a GC job exists anyway.

## [2026-12-21] The OAuth state is bound to the browser with a cookie
Why: The state lived only in Redis, so any valid state worked from any browser: an attacker could start a login, stop before the callback, and send the victim the callback link, signing the victim into the attacker's account (login CSRF, retro A13). The redirect endpoint now also sets `hv_oauth_state` (HttpOnly, SameSite=Lax, scoped to `/api/v1/auth/google`, `Secure` outside development), and the callback requires it to equal the query's state. Lax, not Strict: the callback is a top-level navigation from Google, and Strict would drop the cookie.
Alternative considered: PKCE alone — protects the code exchange, not which browser finishes the login. A signed state that embeds a browser nonce — the same check without Redis, but the Redis entry also gives single use for free.
Would flip if: the API is called from a different site than the one that receives the callback (the cookie wouldn't be sent); then bind the state to that front end's session instead.

## [2026-12-21] Integration tests use testcontainers, one Postgres and one Redis per package
Why: The bugs worth testing here are SQL and Redis semantics (`GETDEL`, row locks, recursive CTEs), which mocks reproduce wrongly or not at all. `TestMain` starts real containers once per package, and each test truncates. They sit behind the `integration` build tag, so `make test` needs no Docker. The object store is faked in memory (`testutil.FakeStore`), because the store's checks were already verified against MinIO and the fake can fail on demand.
Alternative considered: a shared dev database via an env var (ForgeOps' `TEST_DATABASE_DSN`) — faster, but tests then depend on what's in a long-lived database. miniredis — doesn't implement every command the same way and can't be stopped like a real outage.
Would flip if: the suite gets slow enough to matter; then share one container across packages, or run packages in parallel.

## [2026-12-21] Every failed login pays for one bcrypt comparison
Why: An unknown email answered in ~1 ms and a wrong password in ~110 ms, so response time told anyone which addresses have accounts (retro A20). Login now compares against a dummy hash, made once at startup at the same cost, whenever there's no real hash to check (unknown email, Google-only account, over-long password). Measured after: 128 ms both ways.
Alternative considered: a constant response delay — hides the gap only if it's longer than the slowest real check, and wastes that time on every success too. Rate limiting (Phase 7) — slows enumeration down but doesn't remove the signal.
Would flip if: the hash cost changes per user (then the dummy must match the user's cost, or be re-made when the default changes).

## [2026-12-21] The RabbitMQ connection is supervised, and events published while it's down are dropped
Why: After a broker restart the publisher and consumer stayed dead until the API restarted, and `/health` still said ok (retro A21). `queue.Broker` watches `NotifyClose`, redials with capped backoff and redeclares the exchange, queue and consumer; `/ready` reports the broker. Publishing stays fire-and-forget, so a welcome email sent during the gap is lost, as it was before.
Alternative considered: a transactional outbox (write the event in the same database transaction, a relay publishes it) — never loses an event, but adds a table, a relay and duplicate handling; worth it once emails matter (Phase 6). Blocking registration until the broker is back — makes the email path a hard dependency of signup, which the 2026-06-27 decision rejected.
Would flip if: an event must not be lost (OTP, billing). Then the outbox.

## [2026-12-21] Files are listed with keyset pagination on (file_name, id)
Why: There was no way to list files (retro A23). `GET /files` returns pages ordered by name, continuing after the last `(file_name, id)` of the previous page, with an opaque cursor. Unlike `OFFSET`, a file added or deleted between pages can't make the next page skip or repeat one, and deep pages cost the same as the first. The ID breaks ties between same-named files.
Alternative considered: `LIMIT/OFFSET` — simpler, but shifts under concurrent changes and scans every skipped row. Returning everything — unbounded responses.
Would flip if: clients need to jump to page N (then offsets, accepting the drift), or sort by something without a unique tiebreaker.

## [2026-12-23] CI is three parallel GitHub Actions jobs, and the commands live in the Makefile
Why: Every check that "runs on every change" only ran when someone remembered (TESTING.md item 18). `.github/workflows/ci.yml` runs `lint` (gofmt, go vet, staticcheck, gosec), `vuln` (govulncheck) and `test` (build, then unit and integration tests with `-race`; GitHub's Linux runners have Docker and gcc) on pushes to `main`, pull requests, a weekly schedule and manual runs. Each step calls a `make` target, so `make lint`, `make vuln` and `make test-integration` run locally exactly what CI runs. The old `make lint` called golangci-lint, which was never installed or configured.
Alternative considered: one job, which is simpler, but a format error then waits behind the two-minute test run and hides its results. golangci-lint, which bundles all the linters, but needs a config and another pinned version, and every audit so far used staticcheck and gosec directly.
Would flip if: more linters are wanted than the three, then golangci-lint with a committed config.

## [2026-12-23] CI runs on pushes to main, on pull requests, weekly and on demand; never on pull_request_target
Why: Pull requests are where a red result can still stop a change; pushes to `main` give every commit there its own result and drive the badge. A weekly run (Mondays 03:00 UTC) lets govulncheck report advisories published since the last push. Other branches run only through a pull request, so a pushed branch costs nothing until it's proposed. A newer push to a pull request cancels its older run; runs on `main` always finish. The workflow needs no secrets, so a fork's pull request runs it with a read-only token.
Alternative considered: `push` on every branch, which gives results before a pull request exists, but runs twice once one does. `pull_request_target`, which runs with the base repository's secrets and write token while checking out the fork's code: the classic way to leak secrets to a stranger's pull request.
Would flip if: a check needs a secret (deploys, a private registry). Then that job runs only on `main` or after approval, never on fork code.

## [2026-12-23] Tools and actions are pinned; actions by commit SHA
Why: With `@latest`, a new linter release can turn `main` red without a code change. (The one finding while setting CI up was not that: G124 has existed since gosec v2.26.0, April 2026, and the cookie it flagged was added on 2026-12-21, after the last gosec run on 2026-11-08. That's the other reason for CI: checks run only when remembered miss new code.) Tool versions now sit in the Makefile (staticcheck v0.8.2, gosec v2.31.0, govulncheck v1.11.0) and are bumped on purpose. Actions are referenced by commit (`checkout` v7.0.1, `setup-go` v7.1.0), because a tag can be moved by whoever controls the action's repository. Go itself comes from `go.mod` through `go-version-file`.
Alternative considered: `@latest` everywhere, which always runs the newest checks but makes red builds that aren't about the change. Major-version tags (`@v7`), the common default, which trusts the action's owner never to move them.
Would flip if: Dependabot or Renovate is set up to propose version bumps as pull requests. The pins stay; only the bumping is automated.

## [2026-12-23] Go files and shell scripts keep LF line endings in every checkout
Why: With `core.autocrlf=true`, Windows checkouts get CRLF. `gofmt -l` then listed 52 of the 58 Go files (every one with CRLF in the working copy), so it couldn't show what CI (LF, on Linux) would flag. And Linux bash kept the `\r` in values read from `security/e2e/env.sh` (a 15-character Redis password). `.gitattributes` now has `*.sh text eol=lf` and `*.go text eol=lf`. With that, the real format list was 6 files, which were formatted so CI starts green.
Alternative considered: `core.autocrlf=input` on this machine, which fixes only this machine; `.gitattributes` applies to every clone.
Would flip if: a Windows-only tool needed CRLF in one of these files (none does).

## [2026-12-23] gosec G124 on the OAuth state cookie is suppressed with a reason, not "fixed"
Why: gosec can't prove `Secure: h.secureCookies` is true. It is on in every environment except `development` (`main.go`), and `TestGoogleRedirect_SetsStateCookie` checks both values. Development serves plain HTTP, and the e2e probes (Python `requests`) don't send a Secure cookie over HTTP, so forcing it on would break the A13 probe. The `#nosec G124` comment says this.
Alternative considered: `Secure: true` always, which the scanner would accept, but it breaks local plain-HTTP runs and the probes.
Would flip if: development gets HTTPS (a local TLS proxy). Then Secure is always on and the suppression goes.

## [2026-11-08] Object keys are opaque — HMAC(S3_KEY_SECRET, checksum), not the checksum itself
Why: The presigned upload PUT can’t forbid headers it does not sign, so a client could add `x-amz-copy-source: /hashvault/objects/{hash}` and make the store server-side-copy another user’s bytes into its own staging key, then confirm (the SHA-256 matches, because it is the real content) and download them (retro A33 — the A2 theft through the upload path). The bytes lived at a key the attacker could compute from the hash. Now the object key is `objects/{HMAC-SHA256(S3_KEY_SECRET, checksum)}`: a client that knows only a hash can’t name the object, so the copy source does not exist. Still deterministic, so identical content shares one object and dedup is unchanged.
Alternative considered: presign with a down-scoped storage credential (PutObject on `staging/*`, no GetObject on `objects/*`) so a copy fails even if a key is guessed — the stronger, class-level fix, but it needs a separate MinIO/IAM service account and policy (infra). Server-side re-hashing at confirm — doesn’t help, the copied bytes are the real content and hash correctly. A random per-object key stored in the DB — equivalent, but loses content-addressing.
Would flip if: the scoped-credential fix lands (then the HMAC key is defence-in-depth), or object keys ever need to be client-derivable. Caveat: objects written at the old `objects/{hash}` keys are orphaned by this change — harmless for the ephemeral dev MinIO.

## [2026-11-08] Bumped vulnerable dependencies; stdlib CVEs await a Go 1.26.10 toolchain
Why: govulncheck reported 18 reachable advisories (retro A34). Bumping `amqp091-go 1.12.0→1.14.0`, `golang.org/x/net 0.56.0→0.60.0` and `golang.org/x/text 0.40.0→0.42.0` clears the module-side set (amqp091 DoS/desync/overflow, HTTP/2 crash/DoS, precis panic) with no code change. The remainder are standard-library CVEs (net/http, crypto/tls, crypto/x509, mime/multipart) that a module bump can’t touch.
Alternative considered: pin older deps and accept the risk — rejected, the bumps are free and build clean. Vendoring — unnecessary here.
Would flip if: a bump broke the build or behaviour (it didn’t). Action owed: upgrade the Go toolchain to 1.26.10+ and add govulncheck to CI (Phase 10).
