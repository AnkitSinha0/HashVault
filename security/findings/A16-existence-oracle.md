[← A15](A15-refcount-decrement-race.md) · [All findings](../README.md) · [A17 →](A17-checksum-not-normalised.md)

# A16: init-upload revealed whether anyone stored a file

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Uploads | Fault audit, 2026-10-19 | Reproduced | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

`init-upload` answered `deduplicated: true` whenever *any* user stored the content, so it told anyone whether a given file existed on the service.

## How it was found

Reproduced against a running stack.

## The fix

Fixed together with [A02](A02-hash-grants-access.md): `deduplicated: true` now reflects only the caller's own files.

## How the fix was proven

- **Live probe:** another user's hash gives `deduplicated: false`.
- **Regression test (2026-12-21):** `TestConfirmUpload_CrossTenantHashClaim` asserts `init.Deduplicated == false` for a hash only someone else stores.

---

[← A15](A15-refcount-decrement-race.md) · [All findings](../README.md) · [A17 →](A17-checksum-not-normalised.md)
