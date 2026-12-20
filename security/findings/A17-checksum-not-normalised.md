[← A16](A16-existence-oracle.md) · [All findings](../README.md) · [A18 →](A18-folder-delete-no-cascade.md)

# A17: Checksums weren't normalised

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Low | Uploads | Fault audit, 2026-10-19 | Reproduced | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

The same bytes with an uppercase hash became a second object, and the `hexadecimal` validator also accepted a `0x` prefix.

## How it was found

Reproduced against a running stack.

## The fix

`normalizeChecksum` lowercases the hash and requires `^[0-9a-f]{64}$`.

## How the fix was proven

- **Live probe:** an uppercase hash gave `deduplicated: true` for the file's owner, and `0x…` got 400.
- **Regression test (2026-12-21):** `TestNormalizeChecksum` in `keys_test.go`.

---

[← A16](A16-existence-oracle.md) · [All findings](../README.md) · [A18 →](A18-folder-delete-no-cascade.md)
