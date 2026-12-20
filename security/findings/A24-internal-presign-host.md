[← A23](A23-no-file-listing.md) · [All findings](../README.md) · [A25 →](A25-weak-secrets-accepted.md)

# A24: Download links pointed at an internal host

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Missing feature | Storage | Fault audit, 2026-10-19 | Code read | 2026-12-21 | b086a78 | local branch `fixes/remaining-audit`, not pushed yet |

## The flaw

Presigned upload and download URLs used the address the API uses to reach MinIO. Inside Docker that's `http://minio:9000`, a name browsers can't resolve.

## How it was found

By the fault audit of 2026-10-19: found by reading the code. The original record is in [`retro.md`](../../retro.md).

## The fix

A new setting, `S3_PUBLIC_ENDPOINT`. The API still talks to `S3_ENDPOINT`, but URLs are signed for the public address. The host is part of the signature, so a URL can't be rewritten after signing; it has to be signed for the right host. Empty keeps the old behaviour. Code: `newPresigner` in `internal/storage/s3.go`.

## How the fix was proven

- 2 unit tests (no network needed).
- A mutant ignoring the setting signed for `http://minio:9000` and failed.
- Live API: with the API on `localhost:29000`, every URL was on `127.0.0.1:29000`, and the download through it returned 200.

---

[← A23](A23-no-file-listing.md) · [All findings](../README.md) · [A25 →](A25-weak-secrets-accepted.md)
