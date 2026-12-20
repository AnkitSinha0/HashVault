[← A20](A20-login-timing-signup-race.md) · [All findings](../README.md) · [A22 →](A22-google-profile-status.md)

# A21: No recovery after a RabbitMQ restart

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Queue | Fault audit, 2026-10-19 | Reproduced | 2026-12-21 | 6306969 | local branch `fixes/remaining-audit`, not pushed yet |

## The flaw

After a broker restart, the publisher and the email consumer stayed dead until the API itself restarted, and `/health` still said ok.

## How it was found

By the fault audit of 2026-10-19: reproduced against a running stack. The original record is in [`retro.md`](../../retro.md).

## The fix

- `queue.Broker` replaces the bare connection. Startup still fails if RabbitMQ is unreachable.
- A supervisor watches for the connection to close, redials with backoff (100 ms doubling to 30 s), and redeclares the exchange, queue, binding and consumer.
- Publishing stays fire-and-forget: while the broker is down, events are logged and dropped, as before.
- A new `GET /ready` checks Postgres, Redis and RabbitMQ. A 503 names what's failing; the reasons go to the log only.
- On shutdown, the broker closes after HTTP has drained, so a signup in flight can still publish its email.
- The worker no longer logs email addresses.

## How the fix was proven

- `TestBroker_RecoversFromAConnectionLoss` makes RabbitMQ close every connection three times with `rabbitmqctl close_all_connections`, which is what a client sees in a restart. Messages flow again after each.
- With the supervisor disabled, the test times out.
- Live API: `/ready` returned 503 `{"failing":["rabbitmq"]}` for about 190 ms, then 200, and a signup after the reconnect had its welcome email handled.

## Still open

Events published during the gap are lost. An outbox would fix that (`Decisions.md`, 2026-12-21).

---

[← A20](A20-login-timing-signup-race.md) · [All findings](../README.md) · [A22 →](A22-google-profile-status.md)
