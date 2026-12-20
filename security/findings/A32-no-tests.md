[← A31](A31-share-links-unscoped.md) · [All findings](../README.md) · [A33 →](A33-copy-source-theft.md)

# A32: No automated tests for uploads and deletes

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Test gap | Tests | Fault audit, 2026-10-19 | Code read | 2026-12-21 | cfbcaf8 | local branch `fixes/remaining-audit`, not pushed yet |

## The flaw

Uploads and deletes had no automated tests; the October fixes were verified once, by a probe script.

## How it was found

By the fault audit of 2026-10-19: found by reading the code. The original record is in [`retro.md`](../../retro.md).

## The fix

`internal/services/file_integration_test.go` and `keys_test.go` cover the five tests your `CLAUDE.md` plan lists, plus two:

| Test | What it proves |
|---|---|
| `TestConfirmUpload_ConcurrentDedup` | 50 users confirming the same content at once make one object with `ref_count` 50 |
| `TestDelete_PurgesExactlyOnceAtZero`, `TestDelete_LastTwoRacing` | the bytes are deleted exactly once, by the last reference |
| `TestDelete_StoreFailureRollsBack` | a failed byte delete undoes the whole delete |
| `TestConfirmUpload_CrossTenantHashClaim` | a hash alone confirms nothing and reveals nothing |
| `TestQuota_ConcurrentUploadsCannotExceedLimit` | 12 racing 30-byte uploads against a 100-byte quota: exactly 3 succeed |
| `TestOwnership_AnotherUsersIDsGetNotFound` | every file and folder call is owner-scoped |
| `keys_test.go` | checksum normalisation, the HMAC object key, per-user staging keys |

## How the fix was proven

Each original bug was put back in a scratch copy, one at a time, and each made at least one test fail:

| Original bug put back | Tests that failed |
|---|---|
| upsert without `ON CONFLICT` (A14) | 4 |
| delete without a transaction (A3) | 1 |
| global dedup (A2) | 1 |
| unconditional quota (A7) | 1 |
| unscoped file lookup | 1 |
| hash-named object keys (A33) | 1 |

The first run of "delete without a transaction" **passed**: the atomic decrement still made the purge exactly-once. What the transaction really guarantees is rollback when the store fails, which no test checked, so `TestDelete_StoreFailureRollsBack` was added, and it fails on that copy.

---

[← A31](A31-share-links-unscoped.md) · [All findings](../README.md) · [A33 →](A33-copy-source-theft.md)
