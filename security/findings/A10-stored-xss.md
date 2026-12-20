[← A09](A09-refresh-token-reuse.md) · [All findings](../README.md) · [A11 →](A11-dev-stack-exposed.md)

# A10: Stored XSS through the uploader's Content-Type

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| High | Downloads | Fault audit, 2026-10-19 | Reproduced | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

The uploader controlled the stored object's `Content-Type`. HTML uploaded as `pic.png` with `Content-Type: text/html` was served back as `text/html`: stored XSS on the storage origin.

## How it was found

Reproduced against a running stack.

## The fix

- When an upload is promoted, the bytes are copied with their metadata replaced by `application/octet-stream`.
- The presigned GET forces `ResponseContentType: application/octet-stream` and `Content-Disposition: attachment; filename*=UTF-8''<name>`.

## How the fix was proven

Live probe after the fix: the same file downloads as `application/octet-stream`, as an attachment.

---

[← A09](A09-refresh-token-reuse.md) · [All findings](../README.md) · [A11 →](A11-dev-stack-exposed.md)
