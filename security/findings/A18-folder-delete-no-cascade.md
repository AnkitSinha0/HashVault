[← A17](A17-checksum-not-normalised.md) · [All findings](../README.md) · [A19 →](A19-logout-fails-open.md)

# A18: A deleted folder left its files downloadable

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Folders | Fault audit, 2026-10-19 | Reproduced | 2026-12-21 | e21d49d | merged into `main`, pushed |

## The flaw

`DELETE /folders/:id` soft-deleted only that one row. The files inside stayed downloadable, the subfolders stayed readable by ID, and the quota was never refunded.

## How it was found

By the 2026-10-19 audit, reproduced against a running stack.

## The fix

Folder delete now removes everything below it, but **not in one transaction**. Stored bytes can't be rolled back: if the third of five byte deletes failed, a rollback would bring back two file rows whose bytes are already gone. So:

1. Find the folder and every subfolder below it, with a recursive SQL query.
2. Delete each file through the existing single-file delete. Each runs in its own transaction, refunds the quota, and deletes the bytes last, only when no other file shares them.
3. In a final transaction, lock the whole subtree (`FOR UPDATE`, in ID order so overlapping deletes can't deadlock). Soft-delete the folders only if no file is left and no subfolder appeared; otherwise start over, at most 5 times.
4. Uploads and new subfolders take `FOR SHARE` on their folder inside their own transaction. They either commit first and get deleted on the next pass, or wait and then get 404. Nothing can land in a folder being deleted.

If a step fails, what's left is a smaller, consistent folder, and retrying finishes the job. Code: `internal/services/folder_service.go` and `internal/repositories/folder.go`, plus the `LockForInsert` call in `ConfirmUpload`. The design and the alternatives are in `Decisions.md` (2026-12-21).

## How the fix was proven

5 tests:

| Test | Checks |
|---|---|
| `TestDeleteFolder_RemovesTheWholeSubtree` | 3 nested folders gone. Their files are 404, quota is refunded, and bytes are kept where another folder or another user still uses them. |
| `TestDeleteFolder_OtherUsersCannot` | Another user gets 404, and nothing is deleted. |
| `TestDeleteFolder_StoreFailureLeavesNoBrokenFiles` | The store fails on the third byte delete. Every file still listed has its bytes, quota matches, and a retry finishes. |
| `TestDeleteFolder_RacingInsertsLeaveNoOrphans` | 40 rounds of uploads and new subfolders racing the delete. No live file or folder ever sits under a deleted one. |
| `TestRenameFolder_DoesNotBringBackADeletedFolder` | See [A35](A35-rename-resurrects-folder.md). |

Mutation checks, each of which made a test fail:

- removing the `FOR SHARE` lock (race test)
- skipping the second look at the subtree (race test)
- the old one-row delete (4 tests)
- `Save` in rename (rename test)

Live API: after deleting a parent folder, the nested file got 404, its old download URL got 404 (the bytes were deleted), the subfolder got 404, and `used_storage` was back to 0.

## Still open

Files orphaned by the old bug before this fix are still reachable. They're dev data only; a one-off cleanup query would remove them.

---

[← A17](A17-checksum-not-normalised.md) · [All findings](../README.md) · [A19 →](A19-logout-fails-open.md)
