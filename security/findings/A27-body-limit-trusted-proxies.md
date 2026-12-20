[← A26](A26-500s-not-logged.md) · [All findings](../README.md) · [A28 →](A28-refcount-rows-affected.md)

# A27: Unbounded request bodies, spoofable client IP

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | HTTP | Fault audit, 2026-10-19 | Code read | 2026-12-21 | 5e63cff | local branch `fixes/remaining-audit`, not pushed yet |

## The flaw

- **Bodies:** a client could make the server read an arbitrarily large JSON body into memory.
- **Client IP:** Gin trusts every proxy by default, so anyone could set `X-Forwarded-For` and choose what `c.ClientIP()` returns. That would make Phase 7's per-IP rate limiting worthless.

## How it was found

By the fault audit of 2026-10-19: found by reading the code. The original record is in [`retro.md`](../../retro.md).

## The fix

- `middleware.BodyLimit` caps bodies at 1 MiB; the API only receives small JSON, and file bytes go straight to the store. A declared length over the cap gets 413 at once; a chunked body is cut off by `http.MaxBytesReader`, and the new `bindJSON` helper turns that into 413 too.
- `routes.NewEngine` calls `SetTrustedProxies` with `server.trusted_proxies` (env `SERVER_TRUSTED_PROXIES`, comma-separated), empty by default, which trusts none.

## How the fix was proven

- Tests in `internal/routes/engine_test.go` and `internal/handlers/oauth_test.go`.
- A mutant with Gin's defaults fails them: the client IP came out as the spoofed `1.2.3.4`, and a 1 MiB+ body got 200.
- Live API: a 2 MiB body got 413, and the access log showed the real client IP, never the forged `6.6.6.6`.

---

[← A26](A26-500s-not-logged.md) · [All findings](../README.md) · [A28 →](A28-refcount-rows-affected.md)
