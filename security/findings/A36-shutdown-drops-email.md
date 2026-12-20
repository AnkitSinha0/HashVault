[← A35](A35-rename-resurrects-folder.md) · [All findings](../README.md) · [A37 →](A37-worker-logs-emails.md)

# A36: Shutdown closed RabbitMQ before the last requests finished

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Low | Queue | Found while fixing A21 | Code read | 2026-12-21 | 6306969 | local branch `fixes/remaining-audit`, not pushed yet |

## The flaw

On shutdown, `main.go` cancelled the RabbitMQ worker before draining the HTTP server. A signup still being handled during those 30 seconds would find the broker gone, and its welcome email was dropped.

## How it was found

By reading `main.go` while wiring in the new broker for [A21](A21-rabbitmq-no-reconnect.md).

## The fix

The HTTP server drains first (`srv.Shutdown`). Only then is the broker's context cancelled, followed by `broker.Wait()` until it has closed. Code: the end of `cmd/api/main.go`.

## How the fix was proven

By reading the code only: there is no automated test, because the order lives in `main`. To cover it, the shutdown sequence would need to move into a function a test can call.

---

[← A35](A35-rename-resurrects-folder.md) · [All findings](../README.md) · [A37 →](A37-worker-logs-emails.md)
