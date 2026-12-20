[← A22](A22-google-profile-status.md) · [All findings](../README.md) · [A24 →](A24-internal-presign-host.md)

# A23: No endpoint listed files

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Missing feature | Files | Fault audit, 2026-10-19 | Code read | 2026-12-21 | a40d9b4 | local branch `fixes/remaining-audit`, not pushed yet |

## The flaw

No endpoint listed files, so a client couldn't show a folder's contents.

## How it was found

By the fault audit of 2026-10-19: found by reading the code. The original record is in [`retro.md`](../../retro.md).

## The fix

`GET /api/v1/files?folder_id=&limit=&cursor=`. With no `folder_id` it lists the root. The default page is 100 and the maximum 500.

- **Keyset pagination.** Each page continues after the last `(file_name, id)` of the previous one, so files added or deleted between pages can't cause skips or repeats, and the ID keeps same-named files apart.
- **Cursor.** Opaque. The owner check runs on every page, so a forged cursor reaches nothing.
- **Another user's folder** gets 404, the same as opening it.

`ListByFolder`, which was unbounded and unused, is replaced by `ListPage`.

## How the fix was proven

- 5 tests: paging in name order, page sizes, deleted files hidden, owner scoping and bad cursors.
- A mutant that pages by name alone **survived** the first version of the test: the two same-named files happened to land on the same page. The test now puts them across a page boundary, and the mutant fails.
- Live API: three files came back across two pages as a, b, c.

---

[← A22](A22-google-profile-status.md) · [All findings](../README.md) · [A24 →](A24-internal-presign-host.md)
