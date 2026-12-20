[← A06](A06-quota-underflow.md) · [All findings](../README.md) · [A08 →](A08-size-overflow.md)

# A07: Racing uploads could exceed the quota

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Quota | Fault audit, 2026-10-19 | Reproduced | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

The quota check was check-then-act: read `used_storage`, compare, then add. Racing uploads all passed the check before any of them added.

## How it was found

Reproduced: 10 concurrent 50-byte confirms against a 100-byte limit left `300 / 100` used.

## The fix

`ReserveStorage`: `UPDATE users SET used_storage = used_storage + ? WHERE id = ? AND used_storage + ? <= storage_limit`, inside the confirm transaction. 0 rows affected means over quota. The early check in init-upload stays only as an advisory answer.

## How the fix was proven

- **Live probe:** `{"201":2,"422":8}`, and `100 / 100` used.
- **Regression test (2026-12-21):** `TestQuota_ConcurrentUploadsCannotExceedLimit`. 12 racing 30-byte uploads against 100 bytes: exactly 3 succeed. With the condition removed in a scratch copy, it fails.

---

[← A06](A06-quota-underflow.md) · [All findings](../README.md) · [A08 →](A08-size-overflow.md)
