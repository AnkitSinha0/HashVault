[All findings](README.md)

# How flaws are found and fixes are proven

A fix counts only if something showed the flaw before it and stopped showing it after. Five methods were used:

1. **Red first.** The regression test was written and run against the old code, where it had to fail. Then the fix went in, and the same test had to pass. Used for A9, A12, A19 and A22.
2. **Mutation checks.** Where the test was written together with the fix, the fix was broken on purpose in a scratch copy of the code. Each broken copy had to make a test fail, and all 5 did. Used for A13, A18 and A35.
3. **Attack against a control.** For A33, the same attack ran against the old, vulnerable `main` and the fixed branch side by side. A result on the fixed code alone could have come from a badly written attack.
4. **End to end on the real binary.** A throwaway stack (Postgres, Redis, RabbitMQ, MinIO) with random secrets and its own ports, published on `127.0.0.1` only. Python probes drove the HTTP API the way a client would, including stopping Redis mid-test.
5. **Race detector.** The full integration suite ran under `go test -race` in a Linux container, because this Windows machine has no C compiler. Result: clean.

**Test setup.** The integration tests start a real Postgres and Redis per package with testcontainers, behind the `integration` build tag. The object store is an in-memory fake (`internal/testutil/fakestore.go`) that can be told to fail.

```bash
make test               # unit tests, no Docker
make test-integration   # real Postgres + Redis, needs Docker
```

**Final state:** 23 tests pass, on Windows and on Linux with `-race`, and govulncheck reports no vulnerabilities.

## Audits

| Date | What | Record |
|---|---|---|
| 2026-10-19 | Fault audit: code read plus probes against a fresh stack; 32 findings (A01–A32). Fixes for 14 verified 2026-10-21. | [`retro.md`](../retro.md#fault-audit-index-2026-10-19) |
| 2026-11-08 | Follow-up audit: all earlier fixes re-verified, the upload path attacked from new angles; A33 and A34 | [`security-audit-2026-11-08.txt`](../security-audit-2026-11-08.txt) |
| 2026-12-21 | Every remaining finding fixed, each with a test or a probe; A35–A37 found while fixing | [session log](sessions/2026-12-21.md) |
