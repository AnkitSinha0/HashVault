[← A01](A01-content-poisoning.md) · [All findings](../README.md) · [A03 →](A03-last-delete-breaks-content.md)

# A02: Knowing a hash was enough to download the file

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| High | Uploads | Fault audit, 2026-10-19 | Reproduced | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

A dedup hit skipped the upload entirely. Anyone who knew a file's SHA-256 could confirm it and download bytes they never had: the classic Dropbox hash attack.

## How it was found

Reproduced: Bob, holding only the hash of Asha's private notes, confirmed it and downloaded them.

## The fix

Possession-scoped dedup. The upload may be skipped only if the caller already owns a live file with that checksum (`files.UserHasLiveCopy`). Everyone else uploads; a verified upload of existing content just adds a reference, so storage is still shared.

## How the fix was proven

- **Live probe after the fix:** Bob got `deduplicated: false`, and his confirm without bytes got 422.
- **Owner's re-upload:** Asha re-uploading her own file got `deduplicated: true`.
- **Real bytes:** Bob uploading the real bytes got 201, and there was still one object row (`ref_count` 3).
- **Regression test (2026-12-21):** `TestConfirmUpload_CrossTenantHashClaim`. With global dedup put back in a scratch copy, it fails.

---

[← A01](A01-content-poisoning.md) · [All findings](../README.md) · [A03 →](A03-last-delete-breaks-content.md)
