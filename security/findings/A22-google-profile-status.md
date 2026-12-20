[← A21](A21-rabbitmq-no-reconnect.md) · [All findings](../README.md) · [A23 →](A23-no-file-listing.md)

# A22: A Google error page could create a user with no email

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Low | OAuth | Fault audit, 2026-10-19 | Code read | 2026-12-21 | 200a7eb | merged into `main`, pushed |

## The flaw

`fetchGoogleProfile` never checked the HTTP status. An error response is also JSON, so it decoded into an empty profile, and a user with `email = ""` could be created.

## How it was found

By the 2026-10-19 audit, from reading the code.

## The fix

A non-200 status is an error, a profile without an email is an error, and the response body is capped at 1 MiB. Code: `fetchGoogleProfile` in `internal/services/oauth_service.go`.

## How the fix was proven

`TestGoogleCallback_RejectsBadProfile` (a 401 from Google, and a 200 with no email) failed on the old code, where a user was created. It passes now, and the users table stays empty.

---

[← A21](A21-rabbitmq-no-reconnect.md) · [All findings](../README.md) · [A23 →](A23-no-file-listing.md)
