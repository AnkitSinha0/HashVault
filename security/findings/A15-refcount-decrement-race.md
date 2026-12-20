[← A14](A14-concurrent-first-confirm.md) · [All findings](../README.md) · [A16 →](A16-existence-oracle.md)

# A15: Two deletes could both see the last reference

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| High | Deletes | Fault audit, 2026-10-19 | Reproduced | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

`DecrementRefCount` ran an `UPDATE`, then a separate `SELECT` to read the new count. Two concurrent deletes from `ref_count` 2 could both read 0, and both purge the S3 bytes.

## How it was found

Reproduced with the database pool at 1 connection: 100 out of 100 runs (about 1 in 200–1000 without it).

## The fix

One statement, `UPDATE storage_objects SET ref_count = ref_count - 1 WHERE id = ? RETURNING ref_count`, inside the delete transaction. Its row lock serialises concurrent deletes.

## How the fix was proven

- **Live probe:** 10 owners deleting their 10 references at once returned 204 ten times, and the object was purged exactly once.
- **Regression tests (2026-12-21):** `TestDelete_PurgesExactlyOnceAtZero` and `TestDelete_LastTwoRacing` count the store's deletes per key.

---

[← A14](A14-concurrent-first-confirm.md) · [All findings](../README.md) · [A16 →](A16-existence-oracle.md)
