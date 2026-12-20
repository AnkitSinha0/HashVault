[← A04](A04-confirm-without-upload.md) · [All findings](../README.md) · [A06 →](A06-quota-underflow.md)

# A05: The stored size was whatever the client claimed

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Uploads | Fault audit, 2026-10-19 | Reproduced | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

The presigned PUT wasn't bound to a size, and confirm trusted the size in the request. A client could claim 1 byte and upload 5 GB.

## How it was found

Reproduced: a 1 MiB upload claimed as 1 byte was confirmed (201) and charged 1 byte.

## The fix

The presigned PUT signs `Content-Length`. Confirm compares the size the store recorded, and quota is charged with the object's real size.

## How the fix was proven

Live probe after the fix: a 1 MiB PUT to a URL signed for 1 byte got `403 SignatureDoesNotMatch`, and confirm got 422.

---

[← A04](A04-confirm-without-upload.md) · [All findings](../README.md) · [A06 →](A06-quota-underflow.md)
