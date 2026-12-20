[← A13](A13-oauth-login-csrf.md) · [All findings](../README.md) · [A15 →](A15-refcount-decrement-race.md)

# A14: Concurrent first uploads of new content gave a 500

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Uploads | Fault audit, 2026-10-19 | Reproduced | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

Two concurrent first uploads of the same new content both found no object and both `INSERT`ed. The loser hit the unique index on `checksum` and got a 500.

## How it was found

Reproduced: 1 of 10 concurrent confirms failed.

## The fix

One statement: `INSERT … ON CONFLICT (checksum) DO UPDATE SET ref_count = ref_count + 1 RETURNING …, (xmax = 0) AS inserted`. `xmax = 0` tells the caller whether this statement created the row, and so whether it must copy the bytes into place.

## How the fix was proven

- **Live probe:** 10 concurrent confirms returned 201 ten times, and `ref_count` 10 matched 10 file rows.
- **Regression test (2026-12-21):** `TestConfirmUpload_ConcurrentDedup` (50 users, one object, `ref_count` 50). Without `ON CONFLICT` in a scratch copy, 4 tests fail.

---

[← A13](A13-oauth-login-csrf.md) · [All findings](../README.md) · [A15 →](A15-refcount-decrement-race.md)
