[← A24](A24-internal-presign-host.md) · [All findings](../README.md) · [A26 →](A26-500s-not-logged.md)

# A25: Example secrets accepted at startup

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Config | Fault audit, 2026-10-19 | Code read | 2026-12-21 | e21d49d | merged into `main`, pushed |

## The flaw

The app started happily with the published `.env.example` values, such as `JWT_ACCESS_SECRET=change-me-access-secret`. Anyone could forge access tokens with them. Two settings also did nothing: `JWT_REFRESH_SECRET` was required but never read, and `s3.use_ssl` was read but never used.

## How it was found

By the 2026-10-19 audit. Your local `.env` still had the placeholder JWT secret.

## The fix

A new `checkSecret` rejects a value for `JWT_ACCESS_SECRET` or `S3_KEY_SECRET` that is:

- empty
- starting with `change-me`
- shorter than 32 characters, the output size of the HMAC-SHA256 they key

The error never prints the value, and it says how to make a new one (`openssl rand -hex 32`). `JWT_REFRESH_SECRET` and `use_ssl` were removed, and the README quickstart now generates the secrets. Code: `internal/config/config.go`.

## How the fix was proven

- `TestValidate_RejectsWeakSecrets` and `TestValidate_AcceptsStrongSecrets`.
- `TestValidate_RejectsTheExampleFile` reads `.env.example` itself, so the check can't drift from the file.
- The real binary with the placeholder stops at startup: `JWT_ACCESS_SECRET is still the .env.example placeholder: generate one with openssl rand -hex 32`.

**Your local `.env`.** `JWT_ACCESS_SECRET` got a fresh random value, `REDIS_PASSWORD` got one, and `JWT_REFRESH_SECRET` was removed. `S3_KEY_SECRET` already passed and is unchanged.

---

[← A24](A24-internal-presign-host.md) · [All findings](../README.md) · [A26 →](A26-500s-not-logged.md)
