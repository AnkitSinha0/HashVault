[← A03](A03-last-delete-breaks-content.md) · [All findings](../README.md) · [A05 →](A05-client-claimed-size.md)

# A04: Confirm succeeded without any upload

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Uploads | Fault audit, 2026-10-19 | Reproduced | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

Confirm never checked the object store. A client could confirm a file it never uploaded, and the server recorded a `StorageObject` for bytes that didn't exist.

## How it was found

Reproduced: confirm with no PUT returned 201.

## The fix

Confirm calls `StatObject` (a `HEAD` with checksum mode) on the caller's staging key. No object, or no checksum the store verified, gives `422 upload missing or does not match its checksum`.

## How the fix was proven

Live probe after the fix: confirm with no PUT returned 422 (was 201). The 2026-12-21 tests rely on it: `TestConfirmUpload_CrossTenantHashClaim` confirms without uploading and expects `ErrUploadNotVerified`.

---

[← A03](A03-last-delete-breaks-content.md) · [All findings](../README.md) · [A05 →](A05-client-claimed-size.md)
