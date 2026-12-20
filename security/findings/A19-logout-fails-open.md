[← A18](A18-folder-delete-no-cascade.md) · [All findings](../README.md) · [A20 →](A20-login-timing-signup-race.md)

# A19: Logout reported success while Redis was down

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Auth | Fault audit, 2026-10-19 | Reproduced | 2026-12-21 | 200a7eb | merged into `main`, pushed |

## The flaw

`Logout` ignored the error from `DEL`. During a Redis outage it answered `200 logged out`, but the token still refreshed once Redis came back. Users think they're signed out when they aren't.

## How it was found

By the 2026-10-19 audit.

## The fix

`Logout` returns the error, wrapped in a new `ErrUnavailable`, and the handler maps that to `503`. Only the generic message goes out, because the underlying error names internal hosts. Logging out twice is still fine. Code: `internal/services/auth_service.go`, `internal/handlers/auth.go`, `internal/handlers/response.go`.

## How the fix was proven

- `TestLogout_ReportsRedisOutage` failed on the old code ("An error is expected but got nil") and passes now.
- `TestRespondServiceError_HidesTheCauseOfAnOutage` checks the 503 and that the internal address never reaches the body.
- Live API: with Redis stopped, logout returned `503 {"error":"service temporarily unavailable, try again"}`. After Redis restarted, logout returned 200, and the token no longer refreshed.

---

[← A18](A18-folder-delete-no-cascade.md) · [All findings](../README.md) · [A20 →](A20-login-timing-signup-race.md)
