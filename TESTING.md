# Testing

What HashVault runs to find bugs, how to run each check, what counts as a pass, and when in the phase plan each one runs. The model is the testing production storage teams use: real dependencies instead of mocks (Google's medium tests), invariants checked over random sequences of operations (Dropbox's CanopyCheck, AWS's ShardStore), fuzzing, race and leak detection, mutation testing, and checks against the deployed system once it exists.

Every finding gets its own page in [`security/findings/`](security/findings/) (the flaw, how it was found, the fix, how the fix was proven) and a row in [`security/README.md`](security/README.md) and the `retro.md` index. How earlier fixes were verified, with real output, is in [`security/readnext.md`](security/readnext.md).

Status: **done** = runs today; **planned** = not built yet.

---

## Summary

| # | Check | Tool | Status | Runs |
|---|---|---|---|---|
| 1 | Unit and integration tests | `go test`, testcontainers | done | every change |
| 2 | Race detector | `go test -race` (Linux) | done | every change |
| 3 | Static analysis | `go vet`, gofmt, staticcheck, gosec | done | every change |
| 4 | Dependency vulnerabilities | govulncheck | done | every change, and at each phase boundary |
| 5 | Regression test seen red before each fix | `go test` | done | every fix |
| 6 | End-to-end probes against the real binary | Python probes in `security/e2e/` | done | after each phase; every merge that changes the API |
| 7 | Store contract tests on real MinIO | testcontainers MinIO module | planned | every change |
| 8 | Model-based tests of dedup, ref counts and quota | rapid | planned | short run on every change; long run nightly |
| 9 | Fuzz tests on untrusted input | Go fuzzing | planned | seed corpus on every change; long run nightly |
| 10 | Goroutine leak check | goleak | planned | every change |
| 11 | Fake-clock tests for time logic | `testing/synctest` | planned | every change |
| 12 | Mutation testing | gremlins | planned | weekly, and after each phase |
| 13 | Migration round trip | Go test, golang-migrate | planned (Phase 12) | every change to migrations |
| 14 | API schema fuzzing | Schemathesis | planned (needs `openapi.yaml`) | after each phase that changes the API |
| 15 | Load test with thresholds | k6, `go test -bench` | planned (Phase 15) | before publishing any number |
| 16 | Differential chunker test | Go test, rapid | planned (Phase 13) | every change to `pkg/chunker` |
| 17 | Synthetic checks against the deployed stack | the e2e probes, on a schedule | planned (Phase 11) | after every deploy, and on a schedule |
| 18 | Run all of the above in CI | GitHub Actions | done for 1-4 (`ci.yml`); planned for the rest | every pull request and push to `main`; weekly |

Deliberately not used: deterministic simulation testing (FoundationDB, TigerBeetle, Antithesis) and Jepsen-style linearizability checking (Porcupine). Both are built for systems that run their own replication or consensus; HashVault leaves consistency to Postgres, and checks 1, 2 and 8 cover the part it owns. Toxiproxy waits until there are timeouts or circuit breakers to test (Phase 7); until then, stopping a container covers an outage. No coverage percentage targets.

Not covered here yet: the security scanners ForgeOps runs (gitleaks, Trivy, CodeQL or semgrep, OWASP ZAP).

---

## When to run

Three schedules: a one-time catch-up now, a gate after every phase, and extra tests tied to specific phases.

### Now, once (catch-up)

Phases 0-4e were built and tested without these. Each is a one-time cost; after that, most become permanent tests or CI jobs.

| Order | Check | Reason |
|---|---|---|
| 1 | CI (18): **done 2026-12-23** (Phase 10a) | Every "runs on every change" item depends on someone remembering until CI exists. CLAUDE.md's build order already puts Phase 10 right after the README; the test job landed as Phase 10a, and the image build and push stay in Phase 10b. |
| 2 | Fix the download file name, with a fuzz test (9) | A real bug found on 2026-12-23 while writing this file, logged as [A38](security/findings/A38-download-filename-header.md) (details in 9). |
| 3 | Store contract tests on real MinIO (7) | FakeStore can't behave like S3, so a bug in how the store treats a request can't fail any current test. A33 (copy-source theft) was that kind of bug, and today only `keys_test.go` checks it indirectly; this suite is also the `TestCrossTenantCopySource` case CLAUDE.md still lists as owed. |
| 4 | Model-based dedup tests (8) | Dedup, ref counts and quota are where the high-severity findings A01-A03 and A15 were. The current tests check the cases someone thought of; this generates the sequences nobody thought of. |
| 5 | Pin the test images (1) | `internal/testutil/containers.go` starts `postgres:16-alpine` and `redis:7-alpine`, while `docker-compose.yml` pins `postgres:16.14-alpine` and `redis:7.4.9-alpine` (A30). Tests should run on the versions the app runs on. |
| 6 | Goroutine leak check (10) | The A21 reconnect supervisor and the A36 shutdown order are goroutine lifetime code, and nothing checks that those goroutines stop. |
| 7 | Fake-clock tests (11) | Token expiry and the reconnect backoff are untested today, because testing them with real time means waiting minutes. |
| 8 | One mutation testing run on `internal/services` and `internal/repositories` (12) | Gives a baseline score, and automates the "put the original bug back in a scratch copy" checks done by hand on 2026-12-21. |

### After every phase (the gate before merging)

This works like a release checklist. A phase doesn't merge until every item is green or recorded with a reason, the same way the brief and `JIT/PhaseX.md` are required.

| Check | Reason to repeat it every phase |
|---|---|
| Full suite, plus the Linux race detector (1, 2) | The baseline. New concurrency code (multipart uploads, the worker, the rate limiter) is where races appear. |
| govulncheck, staticcheck, gosec, gofmt on changed files (3, 4) | Go and its libraries get patched often, and each phase adds dependencies and code. |
| Store contract cases for every new store call (7) | Phase 4c adds multipart calls; Phase 11 moves to real S3. |
| Model test extended with the phase's new operations (8) | Every new way to create, share or remove a file can break a ref count or a quota. |
| Fuzz targets for every new input parser, plus a long fuzz run (9) | Each phase adds input: part numbers, share tokens, chunk sizes. |
| Mutation testing on the packages the phase touched (12) | Proves the new tests guard what they claim. |
| End-to-end probes, plus one new probe for the phase's main flow (6) | Tests call functions; only the probes exercise the assembled binary against real MinIO and RabbitMQ. |
| Security audit of the phase's diff, every finding logged in `security/findings/` | Tools miss design flaws. A33 was found by an audit that attacked the upload path from new angles, not by a scanner. |

### Tied to specific phases

Some tests only make sense once the feature they protect exists. Listed by phase number; the order they run in follows CLAUDE.md's suggested build order.

| Phase | Extra tests | Reason |
|---|---|---|
| 4c: multipart upload | Contract cases (7) for create, part upload, complete and abort on MinIO; model test (8) gains init, part, complete and abort; stop the API between the store's complete and the database row, restart, and check nothing is orphaned or counted twice | A multipart upload commits in two systems, and a crash between them is the bug to look for. |
| 4d: adaptive chunking | Property tests (rapid) and a fuzz target for `calculateNextChunkSize`: the size always stays between 5 MB and 100 MB, including for zero, negative and absurd throughput | It's a pure function fed by measured network numbers, which can be zero or nonsense. |
| 5: file sharing | Share link isolation: another user's link, an expired link, a revoked link and an unknown link all get the same response; expiry tested against real Redis with a short TTL in the test config (the plan keeps anonymous links in Redis, whose clock a fake Go clock can't move), or with a fake clock (11) wherever Go code compares times; storage never holds the raw token once tokens are stored hashed; schema fuzzing (14) once `openapi.yaml` exists | The first read path that works without logging in. A31 (share links not scoped to their owner) shows how this goes wrong. |
| 6: email worker | Leak check (10) on the worker; a message that keeps failing goes retry1, retry2, then the dead-letter queue after 3 failures (short TTLs in the test config); a redelivered message sends one email; an event published while RabbitMQ is down is delivered after it comes back; no email addresses in the logs (A37) | `Publish` drops events while the broker is down (see its comment), so the "delivered later" test fails until an outbox exists. Write it now with `t.Skip` and a pointer to the gap, so it shows in every run. |
| 7: rate limiting | Against real Redis: N concurrent requests over the limit, and exactly the limit succeed; the window resets after its TTL (a short window in the test config); with Redis stopped, requests pass and the error is logged (fail-open, as CLAUDE.md decides); Toxiproxy if Redis calls get timeouts | Limits mix concurrency and time, and both make tests flaky unless the test controls them. The window lives in Redis (`INCR` + `EXPIRE`), so the test controls it through the TTL, not a fake clock. |
| 8: audit log | A table-driven test over every route that changes data: exactly one audit row per successful change; a failed or rolled-back action leaves no row claiming success; `GET /api/v1/audit` shows a user only their own entries; the app's database user can't change or delete audit rows | An audit log that can miss, invent or lose entries proves nothing. |
| 9: observability | `/metrics` isn't exposed on the public listener (or sits behind auth); no user IDs or emails in metric labels; each counter moves in the test that exercises it | Labels with user data leak it to whoever can scrape, and blow up cardinality. |
| 10: Docker + CI/CD | The image builds in CI; the end-to-end probes (6) run against the built image; the image refuses to boot with placeholder secrets (A25) | Proves the shipped artifact works, not just the source tree. |
| 11: Terraform + AWS | Synthetic checks (17); the store contract suite (7) once against real S3; the down-scoped upload credential can `PutObject` under `staging/` and can't `GetObject` under `objects/`; `terraform validate` and `terraform plan` in CI | MinIO only imitates S3. The down-scoped credential is the defence in depth still owed from A33. |
| 12: go-migrate | Migration round trip (13); the migrated schema matches what `AutoMigrate` produced at the switch-over | The switch must change nothing, and a down migration that never ran won't work when it's needed. |
| 13: content-defined chunking | Differential chunker test (16); a fuzz target for the chunker | The phase's whole claim is "better dedup across modified files", so it has to be measured against fixed-size chunks. |
| 15: performance numbers | Load test with thresholds (15); `go test -bench` on SHA-256 throughput | A number published without a reproducible test is worse than none. |

---

## Setup

```bash
# Go 1.26.12 and Docker Desktop running. Checks 1, 7, 8 and 10 start their own containers.

# Only for checks 6, 14 and 15: a throwaway stack on 127.0.0.1 (project hvfix,
# ports 25432, 26379, 25672, 29000), plus the server pointed at it on :28080.
docker compose -f security/e2e/compose.yml up -d --wait
. security/e2e/env.sh
```

---

## 1. Unit and integration tests (done)

```bash
make test                                   # go test ./... -count=1: no Docker, skips files tagged integration
go test -tags integration -count=1 ./...    # everything, on Windows (no -race without gcc)
make test-integration                       # the same with -race, on Linux
```
- **Pass:** every package `ok`.
- **How it works:** each package's `TestMain` calls `testutil.Start`, which starts one Postgres and one Redis container through testcontainers and migrates the schema. Every test calls `env.Reset(t)` first, so tests can't see each other's data.
- **The database is never mocked.** Every bug worth catching here lives in the SQL. S3 is replaced by `testutil.FakeStore` in service tests; check 7 covers what that hides.
- **To do:** pin the container images to the versions in `docker-compose.yml` (catch-up step 5).

## 2. Race detector (done)

Windows needs cgo and gcc for `-race`, so it runs in the official Go image. Full explanation of each flag: [`security/readnext.md` section 2](security/readnext.md#2-tests-on-linux-with-the-race-detector).
```bash
SRC=$(mktemp -d)
git ls-files -z -c -o --exclude-standard -- cmd internal pkg go.mod go.sum .env.example config.yaml \
  | xargs -0 tar -c | tar -x -C "$SRC"
MSYS_NO_PATHCONV=1 docker run --rm \
  -v "$(cygpath -m "$SRC"):/src" -w /src \
  -v hv_gomod:/go/pkg/mod -v hv_gocache:/root/.cache/go-build \
  -v /var/run/docker.sock:/var/run/docker.sock \
  --add-host host.docker.internal:host-gateway \
  -e TESTCONTAINERS_HOST_OVERRIDE=host.docker.internal \
  golang:1.26.12 \
  go test -race -tags integration -count=1 ./...
```
- **Pass:** every package `ok`, and no `WARNING: DATA RACE`.
- **In CI** (18) none of this is needed: Linux runners have gcc, so `make test-integration` runs as it is.

## 3. Static analysis (done)

```bash
make lint      # fmt-check, vet, staticcheck, gosec: the same four steps as CI's lint job
```
- **What it runs:** `gofmt -l` turned into a failure when it lists anything (`fmt-check`), `go vet`, staticcheck v0.8.2 and gosec v2.31.0, all with `-tags integration` so the Docker tests are read too. The versions are pinned in the `Makefile`; bump them on purpose.
- **Pass:** exit 0. Every file is formatted (the last six were, on 2026-12-23), so any listed file fails.
- **Line endings:** `.gitattributes` keeps `.go` files on LF, so `make fmt-check` on Windows reports the same as CI on Linux.
- **Suppressions:** a `#nosec` names its rule and says why. One exists: G124 on the OAuth state cookie (`internal/handlers/oauth.go`).
- **Runs:** in CI on every pull request and push to `main` (18).

## 4. Dependency vulnerabilities (done)

```bash
make vuln      # govulncheck v1.11.0, pinned in the Makefile
```
- **Pass:** `No vulnerabilities found.`
- **Runs:** in CI on every pull request and push to `main`, and every Monday at 03:00 UTC, because new advisories appear without any code change.
- **What it reports:** only vulnerabilities the code actually calls. Anything reported is fixed by upgrading, never by waiting (A34 needed a toolchain bump).

## 5. Regression test seen red before each fix (done)

The rule for every fix:
1. Write a test that shows the bug.
2. Run it against the unchanged code and copy the failing output into the finding's page.
3. Fix the code.
4. Run the test again and see it pass.

Every test also includes a control case, so a fix can't pass by refusing everything. The other ways a fix was proven (deliberately broken copies, attacks against a control) are in [`security/methods.md`](security/methods.md).

## 6. End-to-end probes against the real binary (done)

Tests call functions. The probes drive the real `hashvault` binary over HTTP, against real Postgres, Redis, RabbitMQ and MinIO, and cause outages on purpose. Full walkthrough with output: [`security/readnext.md` section 3](security/readnext.md#3-the-real-api-end-to-end).
```bash
go build -o /tmp/hashvault ./cmd/api
/tmp/hashvault > /tmp/hashvault.log 2>&1 &
timeout 60 sh -c 'until curl -sf http://127.0.0.1:28080/health >/dev/null; do sleep 0.3; done'
python security/e2e/probe_upload.py
python security/e2e/probe_fixes.py
python security/e2e/probe_round2.py
docker compose -f security/e2e/compose.yml down -v
```
- **Pass:** every line `PASS`, every script exits 0, and the server log contains no password hashes or email addresses.

---

## 7. Store contract tests on real MinIO (planned)

`FakeStore` keeps the service tests fast, but it only does what its author thought S3 does. A33 lived in the store's behaviour: a presigned PUT honoured `x-amz-copy-source`. No FakeStore test could have failed on it.

Start MinIO with the testcontainers module (same version as the other testcontainers modules in `go.mod`, v0.45.0) and the image `docker-compose.yml` pins:
```go
ctr, err := minio.Run(ctx, "pgsty/minio:RELEASE.2026-08-04T00-00-00Z",
	minio.WithUsername("hashvault"), minio.WithPassword("hashvault-test"))
endpoint, err := ctr.ConnectionString(ctx) // host:port of the S3 API
```
The module's docs use a `minio/minio` image; confirm on the first run that it works with the `pgsty` build.

| Case | Runs against |
|---|---|
| A presigned PUT with bytes that don't match the signed checksum is rejected | MinIO |
| A presigned PUT with a different `Content-Length` is rejected | MinIO |
| A PUT without the checksum header leaves no checksum for `StatObject`, so confirm refuses it | MinIO |
| A presigned PUT carrying `x-amz-copy-source` doesn't copy another key (A33) | MinIO |
| A presigned GET forces `application/octet-stream` and an attachment | MinIO |
| The staging expiry rule exists after `ensureBucket` | MinIO |
| `CopyObject` with a stale ETag fails | FakeStore and MinIO |
| `StatObject` reports the size and checksum that were stored | FakeStore and MinIO |
| `DeleteObject` of a missing key behaves the same | FakeStore and MinIO |

- **Pass:** every case passes on every implementation it lists.
- **Shared cases are one function** (`runStoreContract(t, store)`) called once per implementation, so FakeStore can't drift from the real store without a test going red. This is the ShardStore idea at HashVault's size: a simple reference model checked against the real thing.
- **Phase 11:** the same suite runs once against real S3.

## 8. Model-based tests of dedup, ref counts and quota (planned)

A state machine test with `pgregory.net/rapid` (v1.3.0), against real Postgres and FakeStore. rapid generates random sequences of actions, runs the invariant check before and after every action (the `""` key of `T.Repeat`), and when a check fails, shrinks the sequence to the shortest one that still fails.

**Actions,** over 2-3 users and a pool of 3 contents, so dedup hits happen often:
- init, upload and confirm (honest);
- confirm without uploading, or with the wrong bytes (must fail);
- init with a checksum of content another user owns (must still require an upload);
- delete;
- rename or move.

**Invariants:**
- every `storage_objects.ref_count` equals the number of live files pointing at that object;
- every user's `used_storage` equals the total size of their live files, and never exceeds `storage_limit`;
- an object is in the store if and only if its row exists with `ref_count > 0`;
- no user can get a download URL for content they never uploaded.

```bash
go test -tags integration ./internal/services -run TestDedupModel                        # default 100 runs, every change
go test -tags integration ./internal/services -run TestDedupModel -rapid.checks=2000     # nightly
```
- **Pass:** no failing sequence.
- **When it fails:** rapid prints the shrunk sequence and saves it under `testdata/rapid/`. Turn each one into an ordinary named test, then fix.
- **Not a replacement for the goroutine tests:** rapid runs actions one after another. `TestConfirmUpload_ConcurrentDedup` and the other racing tests stay.

## 9. Fuzz tests on untrusted input (planned)

Fuzzing feeds generated inputs to a function to find the cases nobody writes by hand. Each target is a `FuzzXxx` next to the code, in a file without the `integration` tag, so it runs without Docker.

| Target | Untrusted input | Property that must hold |
|---|---|---|
| download file name (`S3Client.PresignGetURL`, moved into a `contentDisposition` helper) | `file_name` from the upload request | `mime.ParseMediaType` on the header gives back the same name |
| `services.normalizeChecksum` | `checksum` | no panic; 64 lowercase hex digits or `ErrInvalidChecksum`; idempotent |
| `services.decodeCursor` and `encodeCursor` | `?cursor=` | no panic; garbage gives `ErrInvalidCursor` (400, never 500); decoding an encoded cursor gives it back for any name |
| `services.normalizeEmail` | email at register and login | idempotent; two emails that normalize the same are one account (A20) |
| `jwt.(*Manager).ValidateAccessToken` | `Authorization` header | no panic; only tokens signed with the access secret pass; any non-HMAC algorithm is refused |

**The bug the first target finds** ([A38](security/findings/A38-download-filename-header.md), open). [`internal/storage/s3.go:154`](internal/storage/s3.go#L154) builds the header as `"attachment; filename*=UTF-8''" + url.PathEscape(filename)`. `PathEscape` leaves `=`, `:` and `@` as they are, and that header form doesn't allow them. Checked on 2026-12-23 with Go's parser:

| File name | Today | With `mime.FormatMediaType` |
|---|---|---|
| `report.pdf`, `résumé.pdf`, `日本.txt` | parses | parses |
| `a=b.txt` | `mime: invalid media parameter` | parses |
| `x:y@z.txt` | `mime: invalid media parameter` | parses |

`mime.FormatMediaType("attachment", map[string]string{"filename": name})` round-tripped all 13 names tried, including quotes, a NUL byte and invalid UTF-8. Browsers weren't tested and may be more lenient, so the impact is at worst a download saved under the wrong name. CLAUDE.md's Phase 4e note used to rule fuzzing out because there was "no parser in this codebase"; this target is why that changed (note dated 2026-12-23).

```bash
go test ./internal/services -run '^$' -fuzz FuzzDecodeCursor -fuzztime 60s   # one target at a time
go test ./... -run 'Fuzz'                                                    # seed corpus only, on every change
```
- **Pass:** no failure during the time budget.
- **Corpus:** each failing input Go saves under `testdata/fuzz/` is committed, so it stays a regression test.

## 10. Goroutine leak check (planned)

`go.uber.org/goleak` (v1.3.0) fails a test if goroutines it started are still running when it ends. The targets are the broker's reconnect supervisor and consumer in `internal/queue`, and the worker from Phase 6.
```go
func TestBroker_RecoversFromAConnectionLoss(t *testing.T) {
	// Registered first, so it runs last: after the broker and the container are gone.
	t.Cleanup(func() { goleak.VerifyNone(t, goleak.IgnoreCurrent()) })
	...
}
```
- **Pass:** no leaked goroutine.
- **Ignores:** testcontainers keeps goroutines of its own. Ignore each one with `goleak.IgnoreTopFunction("<function the first run names>")` and a comment saying whose it is. Never ignore a HashVault function.

## 11. Fake-clock tests for time logic (planned)

`testing/synctest` (generally available since Go 1.25) runs a test in a bubble with a fake clock that jumps ahead whenever every goroutine in it is blocked. A 15-minute expiry test takes milliseconds and can't flake.
```go
func TestAccessToken_Expires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := NewManager(secret, 15*time.Minute, 7*24*time.Hour)
		tok, err := m.GenerateAccessToken(uuid.New(), "a@example.com")
		require.NoError(t, err)
		time.Sleep(15*time.Minute + time.Second) // returns at once: the clock jumps
		_, err = m.ValidateAccessToken(tok)
		require.ErrorIs(t, err, ErrExpiredToken)
	})
}
```
| Target | Change needed first |
|---|---|
| Access token expiry (`pkg/jwt`) | none |
| Broker reconnect backoff: waits double from 100 ms up to 30 s, and cancelling stops the loop | move the loop in `supervise` behind a `dial func(context.Context) error`, so the bubble needs no network |
| Share link expiry (Phase 5), wherever Go code compares times | arrives with that phase |

- **Pass:** every case passes; no real `time.Sleep` in these tests.
- **Limits:** no real network inside a bubble, and Redis TTLs run on Redis's own clock. So Phase 5's Redis-kept links and Phase 7's rate limit windows are tested against real Redis with short TTLs instead. The polling `eventually` helper in `broker_integration_test.go` talks to a real broker, which is correct; it stays as it is.

## 12. Mutation testing (planned)

The tool breaks the code in many small ways, such as flipping a condition or deleting a check, and reports every break no test catches. It automates the scratch-copy checks done by hand on 2026-12-21 ("each original bug, put back in, fails a test"). Google runs mutation testing on the lines each change touches, during code review.
```bash
go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.10.1
gremlins unleash --tags integration ./internal/services ./internal/repositories ./internal/middleware
```
- **Pass:** every surviving mutant in security code is either killed by a new test or recorded as harmless, with the reason.
- **Security code means:** ownership filters, the possession check, the conditional quota update, the `RETURNING ref_count` decrement, refresh token rotation, and the staging and promote checks.
- **Slow by design:** each mutant reruns tests that start containers. That's why it runs weekly and at phase boundaries, not on every change.
- **Track:** the mutation score per package over time.

---

## 13. Migration round trip (planned, Phase 12)

Phase 12 replaces `AutoMigrate` with versioned SQL files.
- **For every version:** apply all migrations up, then one down, then up again, on a database that holds rows.
- **At the switch-over:** `pg_dump --schema-only` of the migrated database equals the dump of the schema `AutoMigrate` produced.
- **A failed migration:** golang-migrate marks the database dirty and refuses to continue. Test that, and write the recovery steps down.
- **Optional:** `atlas migrate lint` flags destructive and locking changes, but it needs an Atlas Pro login.

**Pass:** each up, down, up cycle ends with the same schema dump, and the seeded rows survive every step that isn't meant to delete them.

## 14. API schema fuzzing (planned, needs `openapi.yaml`)

Schemathesis reads an OpenAPI spec and generates requests from it, looking for 5xx responses and responses the spec doesn't describe. HashVault has no spec yet. Writing one pays off twice: API docs for readers, and generated tests.
```bash
MSYS_NO_PATHCONV=1 docker run --rm -v "$PWD/openapi.yaml:/app/openapi.yaml" \
  ghcr.io/schemathesis/schemathesis:stable \
  run /app/openapi.yaml --url http://host.docker.internal:28080 --header "Authorization: Bearer $TOKEN"
```
- **Pass:** no 5xx, and every response matches the spec. Each failure is a finding or a spec fix.

## 15. Load test with thresholds (planned, Phase 15)

One experiment, as CLAUDE.md's Phase 15 describes: init-upload on a dedup hit against a dedup miss. It's a controlled A/B test, so the laptop's speed cancels out.
```bash
k6 run loadtest/dedup.js
go test -run '^$' -bench=. -benchmem ./...     # SHA-256 throughput benchmark, once it exists
```
- **Thresholds** in the script (for example a p95 latency and an error rate) make k6 exit with code 99 when one is breached, so the run can fail CI.
- **Pass:** thresholds hold. Every published number carries its environment: "N req/s at p95 X ms, local Docker Compose, 8-core, MinIO".
- **Skipped on purpose:** soak, spike and stress tests on a laptop measure the laptop.

## 16. Differential chunker test (planned, Phase 13)

Run the same files through the fixed-size chunker and the content-defined one.
- **Properties for both, with rapid and a fuzz target:** the chunks put back together equal the input; the same input always gives the same boundaries; every chunk is within the minimum and maximum size.
- **The measurement:** insert one byte near the start of a file and count how many chunks change. Content-defined chunking should change a few; fixed-size changes nearly all of them. This number is the phase's deliverable.
- **Before switching:** run old and new on the same corpus and compare stored bytes. This is the idea behind GitHub's Scientist library, done offline.

**Pass:** the properties hold, and the measurement is recorded with its corpus.

## 17. Synthetic checks against the deployed stack (planned, Phase 11)

Testing doesn't stop at merge. Once HashVault runs on AWS:
- **The probes become a scheduled job:** `probe_upload.py`'s flow (register, log in, upload, download, dedup, delete) runs against the deployed stack with a dedicated test account. A failure alerts.
- **After every deploy:** the same probes run first against the new version, before it takes all traffic, and a failure stops the rollout.
- **Once against real S3:** the store contract suite (7), because MinIO only imitates S3.

**Pass:** probes green after every deploy and on every scheduled run.

## 18. Continuous integration (done for checks 1-4)

A one-off check isn't enough. [`.github/workflows/ci.yml`](.github/workflows/ci.yml) runs on every pull request, every push to `main`, every Monday at 03:00 UTC, and on demand. Three jobs run in parallel on `ubuntu-24.04`, and each step is a `make` target, so running the target locally is running the CI step:

| Job (the check's name on a pull request) | Runs |
|---|---|
| `Lint (gofmt, vet, staticcheck, gosec)` | `make fmt-check`, `make vet`, `make staticcheck`, `make gosec` (check 3) |
| `Known vulnerabilities (govulncheck)` | `make vuln` (check 4) |
| `Tests (unit + integration, race detector)` | `go build ./...`, then `make test-integration`: every test, on real Postgres, Redis and RabbitMQ, with `-race` (checks 1 and 2) |

GitHub's Linux runners have Docker and gcc, so testcontainers and `-race` work without the container workaround in 2. The workflow's token is read-only, and actions are pinned by commit.

**How the gate was proven (2026-12-23).** Two pull requests against `main`:
- [Run #1](https://github.com/AnkitSinha0/HashVault/actions/runs/51288638862), branch `phase-10a-ci`: all three jobs green (lint 2m59s, govulncheck 0m39s, tests 2m29s).
- [Run #2](https://github.com/AnkitSinha0/HashVault/actions/runs/51288716938), branch `ci-red-demo`: the same code plus one test, `TestCIRedDemo`, whose only line is `t.Fatal("deliberate failure: proves CI turns a pull request red")`. Lint and govulncheck green, Tests red. The branches differ only by that file, so the red is that test. The demo was a separate throwaway branch so the failing test could never be merged; its pull request was closed unmerged.
- [Run #3](https://github.com/AnkitSinha0/HashVault/actions/runs/51290606745), `main` after pull request #1 merged (`bbda733`): green. That's the run the README badge shows.

**Not yet:**
- **Branch protection.** CI reports, but nothing blocks a red merge until a ruleset on `main` requires the three checks above by name.
- **Two more workflows:** `e2e.yml` (check 6 against the compose services, on pull requests that touch `cmd/` or `internal/`) and `nightly.yml` (long fuzz and rapid runs from 8 and 9, and check 12), once those checks exist. Checks 7, 10 and 11 join `ci.yml` when they're written.

---

## When a check finds something

1. Prove it with a failing test (5).
2. Write its page in `security/findings/` with the next ID: what was wrong, how it was found, the fix, how the fix was proven, what's still open. Add its row to `security/README.md` and the `retro.md` index.
3. Fix it, or accept it with a named owner phase and a reason. Nothing is dropped silently.
4. Record the decision in `Decisions.md`.
