[← A33](A33-copy-source-theft.md) · [All findings](../README.md) · [A35 →](A35-rename-resurrects-folder.md)

# A34: Known-vulnerable dependencies and Go toolchain

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Dependencies | Follow-up audit, 2026-11-08 | govulncheck | 2026-12-21 | 3cc8752, 9a46cbf, ed7da5d | merged into `main`, pushed |

## The flaw

Dependencies and the Go standard library had known vulnerabilities that the code can reach. This was found three times as new advisories appeared:

| Date | What govulncheck reported |
|---|---|
| 2026-11-08 | 18 reachable advisories: amqp091 DoS/desync/overflow, HTTP/2 crash and DoS, precis panic, and standard-library issues in `net/http`, `crypto/tls`, `crypto/x509` and `mime/multipart` |
| 2026-12-07 | GO-2026-6859 (an HTTP/1 server crash and a `MaxBytesReader` header race) and GO-2026-5676 (quic-go QPACK memory exhaustion, reached through amqp091) |
| 2026-12-21 | GO-2026-7052, GO-2026-7051 and GO-2026-7049 in `net/http` (CPU exhaustion in `ReverseProxy` trailers and in IDNA processing; HTTP/2 connections pooled under the wrong proxy authority) |

## How it was found

`govulncheck ./...`, run at each audit and again before the 2026-12-21 merge.

## The fix

| Date | Commit | Change |
|---|---|---|
| 2026-11-08 | `3cc8752` | amqp091-go 1.12.0 → 1.14.0, x/net 0.56 → 0.60, x/text 0.40 → 0.42 |
| 2026-12-07 | `9a46cbf` | toolchain go1.26.11, quic-go v0.59.1 |
| 2026-12-21 | `ed7da5d` | `go 1.26.12`, x/net v0.64.0 |

## How the fix was proven

govulncheck after each step. After the last one: "No vulnerabilities found." Build and vet are clean.

## Still open

govulncheck isn't in CI yet (planned for Phase 10), so the next advisory will again only be found by running it by hand.

The 2026-12-21 step is also described in the [session log](../sessions/2026-12-21.md#toolchain).

---

[← A33](A33-copy-source-theft.md) · [All findings](../README.md) · [A35 →](A35-rename-resurrects-folder.md)
