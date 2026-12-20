[← A05](A05-client-claimed-size.md) · [All findings](../README.md) · [A07 →](A07-quota-race.md)

# A06: Quota could be driven negative

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Quota | Fault audit, 2026-10-19 | Reproduced | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

Confirm charged the size the client claimed, while delete refunded the object's real size. The two numbers could differ, so `used_storage` could be driven negative, giving unlimited quota.

## How it was found

Reproduced: `used_storage` ended at −1,048,575 after one upload and its delete.

## The fix

Confirm charges `StorageObject.Size`, the same number delete refunds, and a mismatched size claim fails verification (see [A05](A05-client-claimed-size.md)).

## How the fix was proven

Live probe after the fix:

- Claiming 1 byte for a 1 MiB object got 422.
- An honest upload charged 1,048,576 bytes, and its delete brought `used_storage` back to 0 (it had ended at −1,048,575).

---

[← A05](A05-client-claimed-size.md) · [All findings](../README.md) · [A07 →](A07-quota-race.md)
