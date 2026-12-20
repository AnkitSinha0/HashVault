[← A12](A12-google-account-takeover.md) · [All findings](../README.md) · [A14 →](A14-concurrent-first-confirm.md)

# A13: OAuth login not tied to the browser (login CSRF)

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Medium | OAuth | Fault audit, 2026-10-19 | Code read | 2026-12-21 | 200a7eb | merged into `main`, pushed |

## The flaw

The OAuth `state` lived only in Redis, so any valid state worked from any browser. An attacker could start a Google login, stop before the callback, and send the victim the callback link. The victim would end up signed in to the attacker's account, and anything they then uploaded would land there.

## How it was found

By the 2026-10-19 audit, from reading the code.

## The fix

The redirect endpoint also sets a cookie, `hv_oauth_state`:

- HttpOnly, so scripts can't read it
- SameSite=Lax: the callback is a navigation coming from Google, and Strict would withhold the cookie
- Path `/api/v1/auth/google`, lifetime 10 minutes, and `Secure` outside development

The callback requires the cookie to equal the URL's state (a constant-time comparison), returns `401` otherwise, and clears the cookie after use. Code: `internal/handlers/oauth.go`.

## How the fix was proven

- `TestGoogleCallback_RequiresTheBrowserThatStartedIt`: no cookie gives 401, a wrong cookie gives 401, and the service is never called. The right cookie gives 200, and the cookie is cleared.
- `TestGoogleRedirect_SetsStateCookie` checks every cookie attribute.
- Mutation check: with the comparison disabled, the test fails.
- Live API: the header came back as `hv_oauth_state=<state>; Path=/api/v1/auth/google; Max-Age=600; HttpOnly; SameSite=Lax`, and a callback without the cookie got 401.

---

[← A12](A12-google-account-takeover.md) · [All findings](../README.md) · [A14 →](A14-concurrent-first-confirm.md)
