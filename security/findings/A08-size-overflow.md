[← A07](A07-quota-race.md) · [All findings](../README.md) · [A09 →](A09-refresh-token-reuse.md)

# A08: A huge size overflowed the quota check

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Quota | Fault audit, 2026-10-19 | Reproduced | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

A size near the `int64` maximum made `used + size` wrap negative, so the quota check passed. Confirm then failed with `bigint out of range` after it had already created the file row, uncharged.

## How it was found

Reproduced against a running stack.

## The fix

`size` is capped at 5 GiB in the request validation (`lte=5368709120`), which is also S3's single-PUT limit, and confirm runs in one transaction.

## How the fix was proven

Live probe after the fix: such a size gets 400.

---

[← A07](A07-quota-race.md) · [All findings](../README.md) · [A09 →](A09-refresh-token-reuse.md)
