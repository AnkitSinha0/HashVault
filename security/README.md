# HashVault security findings

Every security flaw and bug found in HashVault's audits, with what was wrong, how it was found, how it was fixed and how the fix was proven. **37 of 38 are fixed; [A38](findings/A38-download-filename-header.md) is open.**

**Severity:** 9 high, 18 medium, 8 low, 2 missing feature, 1 test gap.

## How to read this

- **Each finding has its own page** in [`findings/`](findings/), always with the same sections: *The flaw*, *How it was found*, *The fix*, *How the fix was proven*, and where relevant *Still open*. A table at the top gives severity, area, date and commit. Previous/next links run through them all.
- **[readnext.md](readnext.md)** shows how every fix was verified (tests on Windows, the race detector on Linux, the real API end to end), with the exact commands and output.
- **[methods.md](methods.md)** explains the ways a fix was proven (tests that failed first, deliberately broken copies, attacks against a control, end-to-end runs), and lists the audits.
- **[sessions/2026-12-21.md](sessions/2026-12-21.md)** is the narrative of the 2026-12-21 work, in the order it happened.
- **Start with the high-severity ones:** [A01](findings/A01-content-poisoning.md), [A02](findings/A02-hash-grants-access.md), [A03](findings/A03-last-delete-breaks-content.md), [A09](findings/A09-refresh-token-reuse.md), [A10](findings/A10-stored-xss.md), [A11](findings/A11-dev-stack-exposed.md), [A12](findings/A12-google-account-takeover.md), [A15](findings/A15-refcount-decrement-race.md), [A33](findings/A33-copy-source-theft.md).

## Where the fixes are

All fixes are merged into `main` and pushed. The last batch landed in merge `2af8ccb` on 2026-12-21.

## All findings

| ID | Issue | Severity | Area | How found | Fixed | Where |
|---|---|---|---|---|---|---|
| [A01](findings/A01-content-poisoning.md) | Anyone could replace a file's contents for everyone | High | Uploads | Reproduced | 2026-10-21 | `main` |
| [A02](findings/A02-hash-grants-access.md) | Knowing a hash was enough to download the file | High | Uploads | Reproduced | 2026-10-21 | `main` |
| [A03](findings/A03-last-delete-breaks-content.md) | Deleting the last copy broke that content for everyone | High | Deletes | Reproduced | 2026-10-21 | `main` |
| [A04](findings/A04-confirm-without-upload.md) | Confirm succeeded without any upload | Medium | Uploads | Reproduced | 2026-10-21 | `main` |
| [A05](findings/A05-client-claimed-size.md) | The stored size was whatever the client claimed | Medium | Uploads | Reproduced | 2026-10-21 | `main` |
| [A06](findings/A06-quota-underflow.md) | Quota could be driven negative | Medium | Quota | Reproduced | 2026-10-21 | `main` |
| [A07](findings/A07-quota-race.md) | Racing uploads could exceed the quota | Medium | Quota | Reproduced | 2026-10-21 | `main` |
| [A08](findings/A08-size-overflow.md) | A huge size overflowed the quota check | Medium | Quota | Reproduced | 2026-10-21 | `main` |
| [A09](findings/A09-refresh-token-reuse.md) | One refresh token accepted many times | High | Auth | Reproduced | 2026-12-21 | `main` |
| [A10](findings/A10-stored-xss.md) | Stored XSS through the uploader's Content-Type | High | Downloads | Reproduced | 2026-10-21 | `main` |
| [A11](findings/A11-dev-stack-exposed.md) | Dev stack open to the network, Redis without a password | High | Docker Compose | Reproduced | 2026-12-21 | `main` |
| [A12](findings/A12-google-account-takeover.md) | Google sign-in could take over an account by email | High | OAuth | Code read | 2026-12-21 | `main` |
| [A13](findings/A13-oauth-login-csrf.md) | OAuth login not tied to the browser (login CSRF) | Medium | OAuth | Code read | 2026-12-21 | `main` |
| [A14](findings/A14-concurrent-first-confirm.md) | Concurrent first uploads of new content gave a 500 | Medium | Uploads | Reproduced | 2026-10-21 | `main` |
| [A15](findings/A15-refcount-decrement-race.md) | Two deletes could both see the last reference | High | Deletes | Reproduced | 2026-10-21 | `main` |
| [A16](findings/A16-existence-oracle.md) | init-upload revealed whether anyone stored a file | Medium | Uploads | Reproduced | 2026-10-21 | `main` |
| [A17](findings/A17-checksum-not-normalised.md) | Checksums weren't normalised | Low | Uploads | Reproduced | 2026-10-21 | `main` |
| [A18](findings/A18-folder-delete-no-cascade.md) | A deleted folder left its files downloadable | Medium | Folders | Reproduced | 2026-12-21 | `main` |
| [A19](findings/A19-logout-fails-open.md) | Logout reported success while Redis was down | Medium | Auth | Reproduced | 2026-12-21 | `main` |
| [A20](findings/A20-login-timing-signup-race.md) | Login timing, signup race, long passwords, email case | Medium | Auth | Reproduced | 2026-12-21 | `main` |
| [A21](findings/A21-rabbitmq-no-reconnect.md) | No recovery after a RabbitMQ restart | Medium | Queue | Reproduced | 2026-12-21 | `main` |
| [A22](findings/A22-google-profile-status.md) | A Google error page could create a user with no email | Low | OAuth | Code read | 2026-12-21 | `main` |
| [A23](findings/A23-no-file-listing.md) | No endpoint listed files | Missing feature | Files | Code read | 2026-12-21 | `main` |
| [A24](findings/A24-internal-presign-host.md) | Download links pointed at an internal host | Missing feature | Storage | Code read | 2026-12-21 | `main` |
| [A25](findings/A25-weak-secrets-accepted.md) | Example secrets accepted at startup | Medium | Config | Code read | 2026-12-21 | `main` |
| [A26](findings/A26-500s-not-logged.md) | 500 errors were never logged | Low | Logging | Reproduced | 2026-12-21 | `main` |
| [A27](findings/A27-body-limit-trusted-proxies.md) | Unbounded request bodies, spoofable client IP | Medium | HTTP | Code read | 2026-12-21 | `main` |
| [A28](findings/A28-refcount-rows-affected.md) | IncrementRefCount ignored RowsAffected | Medium | Uploads | Code read | 2026-10-21 | `main` |
| [A29](findings/A29-sql-log-prints-values.md) | SQL log printed password hashes and emails | Medium | Logging | Code read | 2026-12-21 | `main` |
| [A30](findings/A30-unpinned-images.md) | Unpinned Docker images | Low | Docker Compose | Code read | 2026-12-21 | `main` |
| [A31](findings/A31-share-links-unscoped.md) | Share links not scoped to their owner | Medium | Share links | Code read | 2026-12-21 | `main` |
| [A32](findings/A32-no-tests.md) | No automated tests for uploads and deletes | Test gap | Tests | Code read | 2026-12-21 | `main` |
| [A33](findings/A33-copy-source-theft.md) | Another user's file copied through the upload URL | High | Uploads | Reproduced | 2026-11-08 | `main` |
| [A34](findings/A34-vulnerable-dependencies.md) | Known-vulnerable dependencies and Go toolchain | Medium | Dependencies | govulncheck | 2026-12-21 | `main` |
| [A35](findings/A35-rename-resurrects-folder.md) | Renaming could bring a deleted folder back | Low | Folders | Code read | 2026-12-21 | `main` |
| [A36](findings/A36-shutdown-drops-email.md) | Shutdown closed RabbitMQ before the last requests finished | Low | Queue | Code read | 2026-12-21 | `main` |
| [A37](findings/A37-worker-logs-emails.md) | The email worker logged users' email addresses | Low | Logging | Code read | 2026-12-21 | `main` |
| [A38](findings/A38-download-filename-header.md) | Download file names with `=`, `:` or `@` gave an invalid header | Low | Downloads | Code read | Open | not fixed |

**How found:** *Reproduced* means shown against a running system; *Code read* means found by reading the code; *govulncheck* is the Go vulnerability scanner.

## By area

| Area | Findings |
|---|---|
| Auth | [A09](findings/A09-refresh-token-reuse.md), [A19](findings/A19-logout-fails-open.md), [A20](findings/A20-login-timing-signup-race.md) |
| Config | [A25](findings/A25-weak-secrets-accepted.md) |
| Deletes | [A03](findings/A03-last-delete-breaks-content.md), [A15](findings/A15-refcount-decrement-race.md) |
| Dependencies | [A34](findings/A34-vulnerable-dependencies.md) |
| Docker Compose | [A11](findings/A11-dev-stack-exposed.md), [A30](findings/A30-unpinned-images.md) |
| Downloads | [A10](findings/A10-stored-xss.md), [A38](findings/A38-download-filename-header.md) |
| Files | [A23](findings/A23-no-file-listing.md) |
| Folders | [A18](findings/A18-folder-delete-no-cascade.md), [A35](findings/A35-rename-resurrects-folder.md) |
| HTTP | [A27](findings/A27-body-limit-trusted-proxies.md) |
| Logging | [A26](findings/A26-500s-not-logged.md), [A29](findings/A29-sql-log-prints-values.md), [A37](findings/A37-worker-logs-emails.md) |
| OAuth | [A12](findings/A12-google-account-takeover.md), [A13](findings/A13-oauth-login-csrf.md), [A22](findings/A22-google-profile-status.md) |
| Queue | [A21](findings/A21-rabbitmq-no-reconnect.md), [A36](findings/A36-shutdown-drops-email.md) |
| Quota | [A06](findings/A06-quota-underflow.md), [A07](findings/A07-quota-race.md), [A08](findings/A08-size-overflow.md) |
| Share links | [A31](findings/A31-share-links-unscoped.md) |
| Storage | [A24](findings/A24-internal-presign-host.md) |
| Tests | [A32](findings/A32-no-tests.md) |
| Uploads | [A01](findings/A01-content-poisoning.md), [A02](findings/A02-hash-grants-access.md), [A04](findings/A04-confirm-without-upload.md), [A05](findings/A05-client-claimed-size.md), [A14](findings/A14-concurrent-first-confirm.md), [A16](findings/A16-existence-oracle.md), [A17](findings/A17-checksum-not-normalised.md), [A28](findings/A28-refcount-rows-affected.md), [A33](findings/A33-copy-source-theft.md) |

## Still owed

No finding is open. Still owed as defence in depth:

- **Upload credential:** limit the presign credential to writing `staging/` and never reading `objects/` ([A33](findings/A33-copy-source-theft.md)).
- **Outbox:** keep events published while RabbitMQ is down ([A21](findings/A21-rabbitmq-no-reconnect.md)).
- **Share tokens:** store them hashed before Phase 5 uses share links ([A31](findings/A31-share-links-unscoped.md)).
- **Shutdown test:** a test for the shutdown order ([A36](findings/A36-shutdown-drops-email.md)).
- **Vulnerability scan in CI:** govulncheck ([A34](findings/A34-vulnerable-dependencies.md)).

The full audit history, with real output, is in [`retro.md`](../retro.md); the reasoning behind each design choice is in [`Decisions.md`](../Decisions.md).
