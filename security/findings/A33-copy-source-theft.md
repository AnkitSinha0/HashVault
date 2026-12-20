[← A32](A32-no-tests.md) · [All findings](../README.md) · [A34 →](A34-vulnerable-dependencies.md)

# A33: Another user's file copied through the upload URL

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| High | Uploads | Follow-up audit, 2026-11-08 | Reproduced | 2026-11-08 | 3cc8752 | merged into `main`, pushed |

## The flaw

The upload URL signs only the size and the checksum, so a client can add headers the signature doesn't cover. One of them, `x-amz-copy-source`, makes the store copy an existing object instead of taking the request body. Stored files lived at `objects/{sha256}`, a key anyone can compute from a file's hash. An attacker who knew a hash could:

1. Start an upload for that hash.
2. Send the upload with `x-amz-copy-source: /hashvault/objects/{hash}`, so MinIO copies the victim's bytes into the attacker's staging key.
3. Confirm the upload. The bytes really do hash to the checksum, so verification passes.
4. Download the victim's file.

## How it was found

By the 2026-11-08 follow-up audit, which attacked the upload path from new angles.

## The fix

Object keys are now `objects/{HMAC-SHA256(S3_KEY_SECRET, checksum)}`. Without the server's secret, a hash no longer names an object, so the copy source doesn't exist. Identical content still maps to one key, so deduplication is unchanged. `S3_KEY_SECRET` is a new required setting. Code: `contentKey` in `internal/services/file_service.go`.

## How the fix was proven

Both builds ran against the same throwaway stack, with 3 attack variants each:

| Build | Upload response | Confirm | Files stolen |
|---|---|---|---|
| Old `main` | 200 | 201 | 3 of 3 |
| Fixed branch | 404 NoSuchKey | 422 | 0 of 3 |

The first attempt got 403 on the fixed build. The attack had sent an empty body under a signed length, so the store rejected the request for that reason alone, which proved nothing about the fix. The attack was corrected, and old `main` was added as a control. A 9-step probe of the normal flow also passed: upload, download, dedup, and a second user's copy surviving the first user's delete.

## Status

Merged into `main` as `4bd4bd6` and pushed. A second layer is still owed: an upload credential that can only write `staging/` and can never read `objects/`.

---

[← A32](A32-no-tests.md) · [All findings](../README.md) · [A34 →](A34-vulnerable-dependencies.md)
