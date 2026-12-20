[All findings](../README.md) · [A02 →](A02-hash-grants-access.md)

# A01: Anyone could replace a file's contents for everyone

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| High | Uploads | Fault audit, 2026-10-19 | Reproduced | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

Every upload URL pointed at the shared key `objects/{sha256}`, and nothing checked the uploaded bytes against the hash. Anyone could upload different bytes under a popular file's hash.

## How it was found

Reproduced against a running stack: Mallory took an upload URL for the hash of a real installer, uploaded malware and confirmed. A victim's later upload of the real installer was deduplicated, and their download returned `MALWARE payload`.

## The fix

- Uploads go to a per-user staging key, `staging/{userID}/{sha256}`, so one user's upload can't touch shared content.
- The presigned PUT carries `x-amz-checksum-sha256`, so MinIO/S3 rejects bytes that don't match (`XAmzContentChecksumMismatch`).
- Confirm reads the checksum and size the store recorded, then copies the object into place, conditional on the ETag it checked.

## How the fix was proven

The same attack after the fix: the mismatched upload is rejected by the store, and confirm refuses an upload with no verified checksum. Re-verified in the 2026-11-08 audit. The per-user staging key is covered by `TestStagingKey_IsPerUser`.

---

[All findings](../README.md) · [A02 →](A02-hash-grants-access.md)
