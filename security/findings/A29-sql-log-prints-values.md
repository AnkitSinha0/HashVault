[← A28](A28-refcount-rows-affected.md) · [All findings](../README.md) · [A30 →](A30-unpinned-images.md)

# A29: SQL log printed password hashes and emails

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Logging | Fault audit, 2026-10-19 | Code read | 2026-12-21 | 3194c19 | local branch `fixes/remaining-audit`, not pushed yet |

## The flaw

In development, GORM logged every statement with its values inlined. Each signup printed the bcrypt hash, and each lookup printed the email it searched for.

## How it was found

By the fault audit of 2026-10-19: found by reading the code. The original record is in [`retro.md`](../../retro.md).

## The fix

`database.NewSQLLogger`: GORM's default logger (same output and slow-query threshold) with `ParameterizedQueries` on, so statements show `$1`, `$2`, ... instead of values.

## How the fix was proven

- `TestSQLLogger_NeverPrintsValues` checks that the `INSERT` is still logged but the hash and email are not.
- With the option turned off, the test fails and its output shows the hash and the email in full.
- Live run: 2 `INSERT INTO "users"` lines in the log, with 0 bcrypt hashes and 0 copies of the probe's email.

---

[← A28](A28-refcount-rows-affected.md) · [All findings](../README.md) · [A30 →](A30-unpinned-images.md)
