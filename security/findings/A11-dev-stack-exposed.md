[← A10](A10-stored-xss.md) · [All findings](../README.md) · [A12 →](A12-google-account-takeover.md)

# A11: Dev stack open to the network, Redis without a password

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| High | Docker Compose | Fault audit, 2026-10-19 | Reproduced | 2026-12-21 | e21d49d | merged into `main`, pushed |

## The flaw

`docker-compose.yml` published every service on `0.0.0.0` with well-known passwords, and Redis had no password at all. Anyone on the same network could write `refresh_token:{sha256(x)} = <victim id>` into Redis, then call `/auth/refresh` with `x` and receive the victim's tokens. The audit reproduced this account takeover.

## How it was found

By the 2026-10-19 audit, reproduced against a running stack.

## The fix

- Every port is published on `127.0.0.1` only.
- Redis runs with `--requirepass ${REDIS_PASSWORD}`, and compose refuses to start when the variable is empty.
- The healthcheck authenticates and looks for `PONG`, because `redis-cli ping` exits 0 even on an auth error.

`.env.example` and the README explain the new variable.

## How the fix was proven

The real compose file, run as a separate project:

- Without the password: `required variable REDIS_PASSWORD is missing a value`.
- With it: Redis is healthy on `127.0.0.1:6379`.
- An unauthenticated `SET refresh_token:x` gets `NOAUTH Authentication required`.

## To do on your side

Run `docker compose up -d` once. Your existing Redis container still runs without a password until it is recreated with the new config.

---

[← A10](A10-stored-xss.md) · [All findings](../README.md) · [A12 →](A12-google-account-takeover.md)
