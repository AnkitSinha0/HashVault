[← A25](A25-weak-secrets-accepted.md) · [All findings](../README.md) · [A27 →](A27-body-limit-trusted-proxies.md)

# A26: 500 errors were never logged

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Low | Logging | Fault audit, 2026-10-19 | Reproduced | 2026-12-21 | a6e4b2d | local branch `fixes/remaining-audit`, not pushed yet |

## The flaw

`respondServiceError`'s default branch answered 500 and dropped the error, and there was no request log at all. A 500 could never be explained.

## How it was found

By the fault audit of 2026-10-19: reproduced against a running stack. The original record is in [`retro.md`](../../retro.md).

## The fix

- `middleware.RequestLog` gives every request an `X-Request-ID` (a plain incoming ID is kept; anything else is replaced, so headers can't inject log lines).
- It writes one line per request: method, path, status, latency, client IP and user. The query string is left out on purpose, because the OAuth callback carries the authorization code there.
- The 500 branch logs the error with the same request ID, and the client still sees only "internal server error".

## How the fix was proven

- 3 tests: the 500's cause is logged under the response's request ID, the query string never reaches the log, and odd incoming IDs are replaced.
- With the log call removed, the first test fails.

---

[← A25](A25-weak-secrets-accepted.md) · [All findings](../README.md) · [A27 →](A27-body-limit-trusted-proxies.md)
