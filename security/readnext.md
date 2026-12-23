[All findings](README.md) · [Methods](methods.md)

# How the fixes were verified

Every fix was checked three ways before it was merged, because each answers a different question:

| Check | Question it answers |
|---|---|
| [1. Tests on Windows](#1-tests-on-windows) | Is the logic right? |
| [2. Tests on Linux with the race detector](#2-tests-on-linux-with-the-race-detector) | Is it safe when requests run at the same time? |
| [3. The real API end to end](#3-the-real-api-end-to-end) | Does the assembled program actually work? |

Below, each check is explained, followed by exactly how it was run, with the real output from the final run on 2026-12-21. All commands run from the `HashVault` folder in Git Bash. The scripts used in step 3 are in [`e2e/`](e2e/).

---

## 1. Tests on Windows

I ran HashVault's automated test suite (57 test functions) on your machine. Most start a real throwaway Postgres and Redis in Docker, so they test the actual SQL and Redis behaviour, not imitations. This shows the code is correct in the normal case, for example that a refresh token works only once.

### How it was run

**Prerequisites:** Go 1.26.12 and Docker Desktop running. Nothing else: the tests start their own containers.

1. Build and run the static checks. `-tags integration` makes `go vet` also check the files that need Docker, which are behind that build tag.

   ```bash
   go build ./...
   go vet -tags integration ./...
   ```

2. Run the whole suite. `-count=1` disables Go's test cache, so every test really runs.

   ```bash
   go test -tags integration -count=1 ./...
   # same thing: make test-integration (which also adds -race; see step 2)
   ```

   Each package's `TestMain` calls `testutil.Start` (in `internal/testutil/containers.go`). Through testcontainers, it starts one `postgres:16-alpine` and one `redis:7-alpine` container for that package, migrates the schema, and removes both when the package finishes. Every test calls `env.Reset(t)` first, which empties all tables and Redis, so tests can't see each other's data.

3. Count the test functions, to state the number honestly:

   ```bash
   grep -rhoE '^func Test[A-Za-z0-9_]+' --include=*_test.go internal | grep -vc TestMain
   # 57
   ```

### Result

```
ok  	github.com/AnkitSinha0/HashVault/internal/config	1.840s
ok  	github.com/AnkitSinha0/HashVault/internal/database	17.989s
ok  	github.com/AnkitSinha0/HashVault/internal/handlers	0.334s
ok  	github.com/AnkitSinha0/HashVault/internal/queue	60.636s
ok  	github.com/AnkitSinha0/HashVault/internal/repositories	17.936s
ok  	github.com/AnkitSinha0/HashVault/internal/routes	0.416s
ok  	github.com/AnkitSinha0/HashVault/internal/services	34.793s
ok  	github.com/AnkitSinha0/HashVault/internal/storage	1.179s
```

### How we know the tests themselves work

A test that passes proves nothing unless it would fail on broken code. So, for each fix, either:

- the test was run against the old code first and had to fail, or
- the fix was broken on purpose in a scratch copy of the code, and the test had to fail there.

Each finding's page in [`findings/`](findings/) says which, and [methods.md](methods.md) explains both.

---

## 2. Tests on Linux with the race detector

The same suite again, inside a Linux container, with Go's race detector switched on (`go test -race`). The race detector watches for two goroutines touching the same memory at the same time without proper locking. Such bugs show up only occasionally, so an ordinary test run can pass even when one is there.

It needs a C compiler, which your Windows setup doesn't have, so I ran it in the official Go Docker image instead. Running it on Linux also checks the code isn't accidentally relying on Windows behaviour. Production would run on Linux.

### How it was run

1. Copy the source into a scratch folder, so the container can't write anything into your checkout. Only the files git knows about are copied (`git ls-files`), so `.env` and other local files stay out.

   ```bash
   SRC=$(mktemp -d)
   git ls-files -z -c -o --exclude-standard -- cmd internal pkg go.mod go.sum .env.example config.yaml \
     | xargs -0 tar -c | tar -x -C "$SRC"
   ```

2. Run the suite in the official Go image with `-race`:

   ```bash
   MSYS_NO_PATHCONV=1 docker run --rm \
     -v "$(cygpath -m "$SRC"):/src" -w /src \
     -v hv_gomod:/go/pkg/mod -v hv_gocache:/root/.cache/go-build \
     -v /var/run/docker.sock:/var/run/docker.sock \
     --add-host host.docker.internal:host-gateway \
     -e TESTCONTAINERS_HOST_OVERRIDE=host.docker.internal \
     golang:1.26.12 \
     go test -race -tags integration -count=1 ./...
   ```

   What each part does:

   | Part | Why |
   |---|---|
   | `MSYS_NO_PATHCONV=1` | Stops Git Bash on Windows from rewriting `/src` and the other container paths into Windows paths. |
   | `-v "$(cygpath -m "$SRC"):/src" -w /src` | Mounts the copied source and runs from it. `cygpath -m` turns Git Bash's `/tmp/…` into `C:/Users/…/Temp/…`, the form Docker Desktop understands. Passed as `/tmp/…`, Docker mounts an empty folder, and Go fails with `directory prefix . does not contain main module` (that happened while checking this page). On Linux or macOS, use `"$SRC"` directly. |
   | `-v hv_gomod:… -v hv_gocache:…` | Named volumes for Go's module and build caches, so a second run doesn't download and compile everything again. |
   | `-v /var/run/docker.sock:…` | Gives the tests inside the container access to Docker, so testcontainers can still start Postgres and Redis. Those become sibling containers on the host, not containers inside this one. |
   | `--add-host …` and `TESTCONTAINERS_HOST_OVERRIDE` | Those sibling containers publish their ports on the host, not inside this container. This tells testcontainers to reach them at `host.docker.internal`. |
   | `golang:1.26.12` | The official Go image for the same Go version as `go.mod`. It includes the C compiler `-race` needs. |

3. Clean up the caches afterwards if you don't want to keep them:

   ```bash
   docker volume rm hv_gomod hv_gocache
   rm -rf "$SRC"
   ```

### Result

```
ok  	github.com/AnkitSinha0/HashVault/internal/config	1.086s
ok  	github.com/AnkitSinha0/HashVault/internal/database	12.346s
ok  	github.com/AnkitSinha0/HashVault/internal/handlers	1.113s
ok  	github.com/AnkitSinha0/HashVault/internal/queue	37.126s
ok  	github.com/AnkitSinha0/HashVault/internal/repositories	11.214s
ok  	github.com/AnkitSinha0/HashVault/internal/routes	1.337s
ok  	github.com/AnkitSinha0/HashVault/internal/services	76.162s
ok  	github.com/AnkitSinha0/HashVault/internal/storage	1.093s
```

A data race would have printed `WARNING: DATA RACE` with both stack traces, and failed the test.

---

## 3. The real API end to end

Tests call functions directly. This step tests the whole program the way a user would hit it:

- I started a throwaway stack (Postgres, Redis, RabbitMQ, MinIO), reachable only from your machine, on separate ports so it didn't touch yours.
- I built and ran the actual `hashvault` server.
- A Python script made real HTTP requests to it: registering, logging in, uploading to MinIO, listing files, deleting folders.
- I also caused failures on purpose, such as stopping Redis or making RabbitMQ drop its connections, to see how the server reacted.
- Finally I searched the server's log for things that must not be there, such as password hashes or email addresses.

### How it was run

**Prerequisites:** Docker Desktop, Go, Python 3 with `requests` (`pip install requests`), and `openssl` (included in Git Bash).

#### a. Start the throwaway stack

[`e2e/compose.yml`](e2e/compose.yml) defines the same services as the real `docker-compose.yml`, with three differences:

- **Project name:** `hvfix`, so its containers and volumes never mix with yours.
- **Ports:** 25432, 26379, 25672 and 29000, published on `127.0.0.1` only.
- **Health checks:** the server isn't started until every service is healthy.

```bash
docker compose -f security/e2e/compose.yml up -d --wait
```

```
 Container hvfix-redis-1 Healthy
 Container hvfix-minio-1 Healthy
 Container hvfix-postgres-1 Healthy
 Container hvfix-rabbitmq-1 Healthy
```

#### b. Configure, build and start the server

[`e2e/env.sh`](e2e/env.sh) points the server at the throwaway stack. The JWT and object-key secrets are freshly random on every run (`openssl rand -hex 32`), so nothing real is ever used. `S3_PUBLIC_ENDPOINT` deliberately differs from `S3_ENDPOINT` (`127.0.0.1` vs `localhost`), so the A24 fix is actually exercised.

The server is the real binary, built from `cmd/api`, not a test harness. It reads `config.yaml` from the folder it runs in, so it runs from `HashVault`.

```bash
. security/e2e/env.sh
go build -o /tmp/hashvault ./cmd/api
/tmp/hashvault > /tmp/hashvault.log 2>&1 &
API_PID=$!

# wait until it answers instead of sleeping a fixed time
timeout 60 sh -c 'until curl -sf http://127.0.0.1:28080/health >/dev/null; do sleep 0.3; done'
```

Before that, the opposite check for A25: started with the example secret, the server must refuse to boot.

```bash
JWT_ACCESS_SECRET=change-me-access-secret /tmp/hashvault
# panic: failed to load config: JWT_ACCESS_SECRET is still the .env.example placeholder: generate one with `openssl rand -hex 32`
```

#### c. Drive it with real HTTP requests

Each probe prints `PASS` or `FAIL` per check, and exits non-zero if anything failed.

| Script | What it checks |
|---|---|
| [`e2e/probe_upload.py`](e2e/probe_upload.py) | The normal flow (upload to MinIO through the presigned URL, confirm, download, dedup, delete), another user can't open the file, and the A33 copy attack is refused |
| [`e2e/probe_a33.py`](e2e/probe_a33.py) | The A33 attack, 3 variants, against the port given as argument; see step e |
| [`e2e/probe_fixes.py`](e2e/probe_fixes.py) | First batch: A18 folder delete, A13 state cookie, A9 token replay, A19 logout during a Redis outage |
| [`e2e/probe_round2.py`](e2e/probe_round2.py) | Second batch: A20, A23, A24, A26, A27 and A21 |

```bash
python security/e2e/probe_upload.py
python security/e2e/probe_fixes.py
python security/e2e/probe_round2.py | tee /tmp/probe2.out
```

Final run of `probe_round2.py`. The "/ready names the broker" line is printed once for each time `/ready` was checked during the outage, so it can appear more than once.

```
PASS A20 register 201
PASS A20 same email in other case is taken 409
PASS A20 login in any case 200
PASS A20 74-byte password is 400, not 500 {"error":"password must be at most 72 bytes"}
PASS A20 unknown email costs as much as a wrong password known 128 ms, unknown 128 ms
PASS A27 2 MiB body is 413 413
PASS A26 request id returned f39f6cf1be5a6943
PASS A24 upload URL signed for the public host (b.txt) http://127.0.0.1:29000/hashvault/staging
PASS A24 upload URL signed for the public host (a.txt) http://127.0.0.1:29000/hashvault/staging
PASS A24 upload URL signed for the public host (c.txt) http://127.0.0.1:29000/hashvault/staging
PASS A23 list pages in name order ['a.txt', 'b.txt', 'c.txt']
PASS A24 download works through the public host
PASS A21 ready {"status":"ready"}
PASS A21 /ready names the broker while it is down {"failing":["rabbitmq"],"status":"unavailable"}
PASS A21 broker loss was visible
PASS A21 ready again after reconnect
PASS A21 register after reconnect 201
```

#### d. Failures caused on purpose

The probes cause these failures themselves, with plain Docker commands, while the server keeps running:

| Failure | Command the probe runs | What must happen |
|---|---|---|
| Redis goes down ([A19](findings/A19-logout-fails-open.md)) | `docker stop -t 1 hvfix-redis-1`, later `docker start hvfix-redis-1` | Logout answers 503 while Redis is down, 200 once it's back, and the token no longer works |
| RabbitMQ drops every connection ([A21](findings/A21-rabbitmq-no-reconnect.md)) | `docker exec hvfix-rabbitmq-1 rabbitmqctl close_all_connections e2e` | `/ready` reports `rabbitmq` as failing, the server reconnects by itself, and a later signup's welcome email is handled |

`close_all_connections` is what a client sees when RabbitMQ restarts. Restarting the container itself would give it a new port, which a real broker restart doesn't do.

#### e. The A33 attack against a control

A blocked attack only proves something if the same attack succeeds against the vulnerable code. So the old `main` (before A33 was merged) was built from git and run next to the fixed build, against the same stack:

```bash
OLD=$(mktemp -d)
git archive 637b123 | tar -x -C "$OLD"            # main before the A33 fix
(cd "$OLD" && go build -o /tmp/hashvault-old ./cmd/api)
# The old code still requires JWT_REFRESH_SECRET (removed by the A25 fix), so it gets one here.
(cd "$OLD" && SERVER_PORT=28081 JWT_REFRESH_SECRET=$(openssl rand -hex 32) exec /tmp/hashvault-old) > /tmp/old.log 2>&1 &
OLD_PID=$!
timeout 60 sh -c 'until curl -sf http://127.0.0.1:28081/health >/dev/null; do sleep 0.3; done'

python security/e2e/probe_a33.py 28081   # old main
python security/e2e/probe_a33.py 28080   # fixed build
kill $OLD_PID
```

```
28081 junk-body put= 200  confirm= 201 STOLEN
28081 junk-body+alg put= 200  confirm= 201 STOLEN
28081 empty-body-declared-length request error ReadTimeout
28081 empty-body-declared-length put= None  confirm= 201 STOLEN
28081 stolen: 3
28080 junk-body put= 404 NoSuchKey confirm= 422 blocked
28080 junk-body+alg put= 404 NoSuchKey confirm= 422 blocked
28080 empty-body-declared-length request error ReadTimeout
28080 empty-body-declared-length put= None  confirm= 422 blocked
28080 stolen: 0
```

The `ReadTimeout` lines are expected. The third variant declares a 5000-byte body and sends none, so MinIO waits for bytes that never come and the probe gives up after 4 seconds. That variant's confirm still decides the outcome.

#### f. Search the server's log for what must not be there

After the probes, the server's own log was searched. The probe prints the email it registered (`PROBE_EMAIL …`) so it can be searched for.

```bash
EMAIL=$(grep PROBE_EMAIL /tmp/probe2.out | cut -d' ' -f2)
grep -c 'INSERT INTO "users"' /tmp/hashvault.log   # above 0 -> SQL is still logged in development
grep -c '\$2a\$' /tmp/hashvault.log                # must be 0 -> no bcrypt hash (A29)
grep -ci "$EMAIL" /tmp/hashvault.log               # must be 0 -> no email address (A29, A37)
grep -c '6.6.6.6' /tmp/hashvault.log               # must be 0 -> the forged X-Forwarded-For was ignored (A27)
grep -c 'sending welcome email' /tmp/hashvault.log # above 0 -> emails handled, including after the reconnect (A21)
```

The two "above 0" counts depend on how many probes ran: 2 when only `probe_round2.py` ran, 11 after all three. The three "must be 0" counts were 0 in every run.

One request line from that log. It has the request ID, and the client IP is the real one, not the forged `6.6.6.6`:

```
INFO	middleware/requestlog.go:56	request	{"request_id": "6d031c14ec8dbc28", "method": "GET", "path": "/health", "status": 200, "latency": "0s", "client_ip": "127.0.0.1"}
```

#### g. Tear everything down

`down -v` removes the containers and their volumes, so no data from the run is left.

```bash
kill $API_PID
docker compose -f security/e2e/compose.yml down -v
```

---

## Also run before each merge

| Check | Command | Result on 2026-12-21 |
|---|---|---|
| Known vulnerabilities | `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` | No vulnerabilities found |
| Formatting of changed files | `gofmt -l <files>` | Clean (7 older files nobody touched still aren't) |
| Committed secrets | a search of the diff for private keys and access-token patterns, and `git ls-files` for `.env` | Nothing found |
| Merge result | `git diff --quiet HEAD <tested branch>` after the merge | Identical to what was tested |
