[← A29](A29-sql-log-prints-values.md) · [All findings](../README.md) · [A31 →](A31-share-links-unscoped.md)

# A30: Unpinned Docker images

| Severity | Area | Found by | How found | Fixed | Commit | Where |
|---|---|---|---|---|---|---|
| Low | Docker Compose | Fault audit, 2026-10-19 | Code read | 2026-12-21 | be8c8a8 | local branch `fixes/remaining-audit`, not pushed yet |

## The flaw

`minio/minio:latest` can no longer be pulled, because MinIO stopped publishing community images, and `redis/redisinsight:latest` floats. Tags like `postgres:16-alpine` change underneath you.

## How it was found

By the fault audit of 2026-10-19: found by reading the code. The original record is in [`retro.md`](../../retro.md).

## The fix

Every image is pinned:

| Service | Image |
|---|---|
| Postgres | `postgres:16.14-alpine` |
| Redis | `redis:7.4.9-alpine` |
| RabbitMQ | `rabbitmq:3.13.7-management-alpine` |
| RedisInsight | pinned by digest (no trustworthy version tags) |
| MinIO | `pgsty/minio:RELEASE.2026-08-04T00-00-00Z`, the same release ForgeOps uses |

MinIO's healthcheck is now `mc ready local`, since that image has no `curl`. Each exact tag was pulled to confirm it exists.

## How the fix was proven

The compose file, run as a separate project (host ports removed, because your own stack holds them), brought all 5 services up healthy, and MinIO reported `RELEASE.2026-08-04T00-00-00Z`.

## To do on your side

Your running stack still uses the old images. Run `docker compose up -d` in HashVault to switch. The MinIO volume should carry over, since `pgsty/minio` rebuilds the same source, but it hasn't been tested against your data.

---

[← A29](A29-sql-log-prints-values.md) · [All findings](../README.md) · [A31 →](A31-share-links-unscoped.md)
