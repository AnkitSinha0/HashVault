[← A36](A36-shutdown-drops-email.md) · [All findings](../README.md) · [A38 →](A38-download-filename-header.md)

# A37: The email worker logged users' email addresses

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Low | Logging | Found while fixing A21 | Code read | 2026-12-21 | 6306969 | merged into `main`, pushed |

## The flaw

The email worker logged every recipient's email address (`zap.String("to", p.Email)`) for each welcome and OTP email, so personal data went into the application log.

## How it was found

By reading `worker.go` while rewriting it for [A21](A21-rabbitmq-no-reconnect.md).

## The fix

The welcome email is logged with the user ID instead. The OTP email is logged with no identifier at all, plus a comment never to log the OTP itself. Code: `internal/queue/worker.go`.

## How the fix was proven

In the end-to-end run of 2026-12-21, two welcome emails were handled, and the API log had **0** occurrences of the probe account's email address. That check searched the whole log, worker lines included. There's no unit test for the worker's log output.

---

[← A36](A36-shutdown-drops-email.md) · [All findings](../README.md) · [A38 →](A38-download-filename-header.md)
