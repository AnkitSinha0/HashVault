[← A08](A08-size-overflow.md) · [All findings](../README.md) · [A10 →](A10-stored-xss.md)

# A09: One refresh token accepted many times

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| High | Auth | Fault audit, 2026-10-19 | Reproduced | 2026-12-21 | 200a7eb | merged into `main`, pushed |

## The flaw

`Refresh` read the token with `GET` and removed it with a separate `DEL`. Every request that read before the first `DEL` landed was accepted, so one stolen refresh token could be turned into several independent sessions. Rotation is supposed to prevent exactly that.

## How it was found

By the 2026-10-19 audit (up to 5 of 10 requests accepted at the time).

## The fix

`GETDEL` reads and removes the token in one Redis command, so exactly one of any number of concurrent requests gets the user ID. The OAuth state got the same change. A Redis error still means "refused" (refresh fails closed). Code: `Refresh` in `internal/services/auth_service.go`.

## How the fix was proven

`TestRefresh_ConcurrentUseSucceedsOnce` warms the connection pool, then fires 10 refreshes with the same token at the same moment, for 50 rounds.

- Old code: **10 of 10 accepted** in the first round. That's worse than the audit measured, because the pool was already warm.
- Fixed code: exactly 1 per round, in all 50 rounds.

Other tests: replaying a used token returns 401 while the rotated token still works, and Redis down returns 401. Live API: replay gave `[200, 401]`.

---

[← A08](A08-size-overflow.md) · [All findings](../README.md) · [A10 →](A10-stored-xss.md)
