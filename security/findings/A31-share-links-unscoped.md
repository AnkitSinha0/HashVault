[← A30](A30-unpinned-images.md) · [All findings](../README.md) · [A32 →](A32-no-tests.md)

# A31: Share links not scoped to their owner

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Share links | Fault audit, 2026-10-19 | Code read | 2026-12-21 | 1c8d5cb | local branch `fixes/remaining-audit`, not pushed yet |

## The flaw

`ShareLinkRepository` had no notion of ownership. Anyone could create a link on someone else's file, or list or delete another user's links, by ID. No route uses it yet, but Phase 5 would have built on it.

## How it was found

By the fault audit of 2026-10-19: found by reading the code. The original record is in [`retro.md`](../../retro.md).

## The fix

Every method that names a link or a file now takes the caller's `userID`:

- `Create` is one `INSERT … SELECT … WHERE EXISTS` on the caller's live file, so ownership can't change between a check and the insert.
- `List` and `Delete` join on `files.user_id`.
- `FindByToken` returns only unexpired links to live files.

Code: `internal/repositories/share_link.go`.

## How the fix was proven

- 2 tests: another user can't create, list or delete; an expired link stops working, and so does a deleted file's link.
- 4 mutants, one per rule (create, list, delete, expiry), each fail a test.

## Still open

store share tokens hashed, the way refresh tokens are.

---

[← A30](A30-unpinned-images.md) · [All findings](../README.md) · [A32 →](A32-no-tests.md)
