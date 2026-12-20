[← A19](A19-logout-fails-open.md) · [All findings](../README.md) · [A21 →](A21-rabbitmq-no-reconnect.md)

# A20: Login timing, signup race, long passwords, email case

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | Auth | Fault audit, 2026-10-19 | Reproduced | 2026-12-21 | a93fbc1 | local branch `fixes/remaining-audit`, not pushed yet |

## The flaw

Four account-handling problems:

- **Timing:** a login for an unknown email answered in about 1 ms, a wrong password in about 110 ms (bcrypt), so anyone could test which addresses have accounts.
- **Signup race:** two signups for one address both passed the "is it taken?" check, and the loser got a 500 from the unique index.
- **Long passwords:** bcrypt reads only 72 bytes, and a longer password gave a 500.
- **Email case:** `Alice@Example.com` and `alice@example.com` could be two accounts.

## How it was found

By the 2026-10-19 audit, reproduced against a running stack.

## The fix

- Every failed login pays for exactly one bcrypt comparison. With no real hash to check (unknown email, Google-only account, over-long password), it compares against a dummy hash made once at startup.
- `users.Create` turns Postgres' unique-violation code (23505) into `ErrDuplicate`, and the service answers 409.
- More than 72 **bytes** is a clear 400. Bytes, not characters: 37 × `é` is 37 characters but 74 bytes.
- Emails are lowercased and trimmed, and a unique index on `lower(email)` covers rows stored before this change. `AutoMigrate` creates the index, and fails loudly if two existing users differ only in case.

Code: `internal/services/auth_service.go`, `internal/repositories/errors.go`, `internal/database/postgres.go`.

## How the fix was proven

All four tests failed on the old code first:

| Test | On the old code |
|---|---|
| `TestRegister_ConcurrentSameEmail` | errors other than "email taken" |
| `TestRegister_EmailIsCaseInsensitive` | the second case was accepted |
| `TestRegister_PasswordLimitIsInBytes` | not `ErrPasswordTooLong` |
| `TestLogin_TimingDoesNotRevealAccounts` | unknown 1.1 ms vs known 107 ms |

Live API: unknown and known logins both took a median of 128 ms. The other case was refused with 409, login worked in upper case, and a 74-byte password got `400 password must be at most 72 bytes`.

---

[← A19](A19-logout-fails-open.md) · [All findings](../README.md) · [A21 →](A21-rabbitmq-no-reconnect.md)
