[← A34](A34-vulnerable-dependencies.md) · [All findings](../README.md) · [A36 →](A36-shutdown-drops-email.md)

# A35: Renaming could bring a deleted folder back

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Low | Folders | Found while fixing A18 | Code read | 2026-12-21 | e21d49d | merged into `main`, pushed |

## The flaw

Rename used GORM's `Save`. When its `UPDATE` matches no row, `Save` falls back to `INSERT ... ON CONFLICT DO UPDATE`. A rename that read the folder just before someone else deleted it would write the whole row back, `deleted_at` included, and revive the folder.

## How it was found

While designing the A18 fix, by reading what `Save` does when the row has disappeared.

## The fix

A one-column `UPDATE folders SET name = ? WHERE id = ? AND user_id = ?` that returns `ErrNotFound` when it matches nothing. Code: `Rename` in `internal/repositories/folder.go`.

## How the fix was proven

`TestRenameFolder_DoesNotBringBackADeletedFolder` reads a folder, deletes it, then renames the stale copy. It expects `ErrNotFound` and a folder that stays deleted. Put back as `Save`, the test fails.

---

[← A34](A34-vulnerable-dependencies.md) · [All findings](../README.md) · [A36 →](A36-shutdown-drops-email.md)
