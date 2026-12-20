[← A02](A02-hash-grants-access.md) · [All findings](../README.md) · [A04 →](A04-confirm-without-upload.md)

# A03: Deleting the last copy broke that content for everyone

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| High | Deletes | Fault audit, 2026-10-19 | Reproduced | 2026-10-21 | 6174d76 | merged into `main`, pushed |

## The flaw

Deleting the last copy ran in this order: soft-delete the file row, delete the S3 bytes, then delete the `storage_objects` row. The last step always failed with `violates foreign key constraint "fk_files_storage_object"`, because the soft-deleted file row still referenced the object. The result:

- a 500, with the bytes gone and the quota not refunded
- a dead `ref_count 0` row left behind
- every later upload of the same content linked to that dead row, so its downloads failed with `NoSuchKey`

## How it was found

Reproduced against a running stack.

## The fix

`Delete` is one transaction, in this order:

1. Soft-delete the file row, scoped to the owner.
2. Refund the object's size.
3. Decrement the reference count with `UPDATE … RETURNING`, which locks the row.
4. At zero: hard-delete the soft-deleted rows that still point at the object.
5. Delete the object row.
6. Delete the S3 bytes, **last**.

If any step fails, everything rolls back.

## How the fix was proven

- **Live probe after the fix:**
  - The last-reference delete returned 204 (was 500), and no rows were left.
  - `used_storage` went from 23 to 0 (it had stayed at 23).
  - A later upload of the same bytes downloaded correctly.
  - 10 concurrent deletes returned 204 ten times.
- **Regression test (2026-12-21):** `TestDelete_StoreFailureRollsBack`. A delete without a transaction, put back in a scratch copy, fails it.

---

[← A02](A02-hash-grants-access.md) · [All findings](../README.md) · [A04 →](A04-confirm-without-upload.md)
