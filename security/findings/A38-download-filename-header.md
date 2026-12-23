[← A37](A37-worker-logs-emails.md) · [All findings](../README.md)

# A38: Download file names with `=`, `:` or `@` gave an invalid header

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Low | Downloads | Research for [TESTING.md](../../TESTING.md) | Code read | Open | not fixed | introduced in `bf742cd` (the A10 fix) |

## The flaw

`PresignGetURL` in `internal/storage/s3.go` (line 154) asks the store to send this header with every download:

```go
ResponseContentDisposition: aws.String("attachment; filename*=UTF-8''" + url.PathEscape(filename)),
```

The `filename*=UTF-8''...` form allows only letters, digits and ``!#$&+-.^_`|~`` unescaped; every other byte must be percent-encoded. `url.PathEscape` escapes for a URL path segment instead, and that rule leaves `=`, `:` and `@` as they are. So a file named `a=b.txt` gets `filename*=UTF-8''a=b.txt`, which a strict parser rejects.

The file name comes from the uploader (`file_name` in init-upload, any 1-255 characters), so any user can name a file this way, usually by accident.

**Impact:** at worst the download is saved under a different name. It isn't a security problem: the response is also forced to `application/octet-stream`, so even a client that ignores the whole header downloads the file rather than rendering it, and the A10 protection still holds.

## How it was found

On 2026-12-23, while researching fuzz targets for [TESTING.md](../../TESTING.md) (check 9), by looking for places where user input reaches a format with its own parsing rules. CLAUDE.md said the codebase had no parser; this header is one.

It was confirmed with a standalone Go program that ran the exact expression from `s3.go:154` and parsed the result with Go's `mime.ParseMediaType`:

| File name | Result |
|---|---|
| `report.pdf`, `résumé.pdf`, `日本.txt`, `it's.txt`, `a b;c.txt`, `a"b.txt`, `100%.txt`, `a+b&c$d.txt` | parses back to the same name |
| `a=b.txt` | `mime: invalid media parameter` |
| `x:y@z.txt` | `mime: invalid media parameter` |

Not tested: how browsers handle the invalid header (they may be more lenient than Go), and a real download from MinIO.

## The fix

**Proposed, not applied.** Build the header with the standard library, which picks plain, quoted or `filename*=utf-8''` encoding as each name needs:

```go
mime.FormatMediaType("attachment", map[string]string{"filename": name})
```

The same program ran 13 names through it, the two failures above plus a NUL byte, a tab and invalid UTF-8 included, and every one parsed back to the same name. `FormatMediaType` returns an empty string when its input would break the standard, so the helper should fall back to a plain `attachment` in that case.

Put it in a small `contentDisposition(name string) string` helper in `internal/storage`, so it can be tested on its own.

## How the fix will be proven

1. A fuzz test, `FuzzContentDisposition`: for any name, `mime.ParseMediaType` on the helper's output gives `attachment` and the same file name, and the output is never empty. Seeded with `a=b.txt` and `x:y@z.txt`.
2. Run it against today's expression first and copy the failure here, then against the helper.
3. One end-to-end check: upload `a=b.txt`, request the download URL, and confirm the header MinIO sends parses back to the name.

## Still open

- The fix itself.
- Browser behaviour with today's header, if it's ever worth knowing.

---

[← A37](A37-worker-logs-emails.md) · [All findings](../README.md)
