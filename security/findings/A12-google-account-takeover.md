[← A11](A11-dev-stack-exposed.md) · [All findings](../README.md) · [A13 →](A13-oauth-login-csrf.md)

# A12: Google sign-in could take over an account by email

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| High | OAuth | Fault audit, 2026-10-19 | Code read | 2026-12-21 | 200a7eb | merged into `main`, pushed |

## The flaw

A Google login was matched to an existing account by email alone, and two things were never checked:

- **Whether Google had verified the address.** An unverified email claim could sign in as anyone.
- **Whether the account had a password.** Registration doesn't verify addresses, so an attacker can register `victim@gmail.com` with a password before the victim ever arrives. The victim's later Google login then joins that account, and both people share it.

## How it was found

By the 2026-10-19 audit, from reading the code.

## The fix

- Google's `verified_email` must be true. A missing field counts as false.
- A Google login never joins an account that has a password. It answers `409` ("this email uses a password, sign in with it instead").
- Google-only accounts (no password) are still found by email.

Code: `GoogleCallback` in `internal/services/oauth_service.go`.

**Trade-off.** There's no account-linking flow yet, so someone who registered with a password can't add Google sign-in. The reasoning is in `Decisions.md` (2026-12-21).

## How the fix was proven

A fake Google server answers the token exchange and the profile request. Both of these tests failed on the old code and pass now:

- `TestGoogleCallback_RejectsUnverifiedEmail`, with `verified_email` false and with it missing
- `TestGoogleCallback_DoesNotLinkToPasswordAccount`

`TestGoogleCallback_CreatesThenReusesGoogleAccount` checks the normal path still works.

---

[← A11](A11-dev-stack-exposed.md) · [All findings](../README.md) · [A13 →](A13-oauth-login-csrf.md)
