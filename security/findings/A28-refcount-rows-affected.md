[← A27](A27-body-limit-trusted-proxies.md) · [All findings](../README.md) · [A29 →](A29-sql-log-prints-values.md)

# A28: IncrementRefCount ignored RowsAffected

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Uploads | Fault audit, 2026-10-19 | Code read | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

`IncrementRefCount` ignored `RowsAffected`. On a row that had just been deleted, it silently updated nothing, and confirm went on to link a file to it.

## How it was found

Code read during the audit.

## The fix

The method is gone. Confirm uses the `Upsert` from [A14](A14-concurrent-first-confirm.md), which always returns the row it touched and says whether it created it.

## How the fix was proven

Covered by the A14 evidence and by `TestConfirmUpload_ConcurrentDedup`.

---

[← A27](A27-body-limit-trusted-proxies.md) · [All findings](../README.md) · [A29 →](A29-sql-log-prints-values.md)
