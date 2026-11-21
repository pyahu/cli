---
title: Backup and restore
description: How to generate dumps of the local PostgreSQL and restore local or S3 files.
---

Back up the local PostgreSQL to a dump file on your machine and restore it with two commands, no YAML needed.

## Local backup

```bash
pyahu backup postgres app --dir ./backups
```

The CLI runs `pg_dump --format=custom --no-owner --no-acl` on the primary PostgreSQL pod and writes a `.dump` file to the provided directory.

## Local restore

Pass the file your backup command printed to `--source`; the name below is an example.

```bash
pyahu restore postgres app --source ./backups/pyahu-local-app-20260622-131500.dump --yes
```

The restore uses `pg_restore`. By default `--clean` is on: matching database objects are dropped before the
restore. Interactive runs ask for confirmation first; `--yes` skips it, so pass it in scripts only on purpose.

## Restore from S3

```bash
pyahu restore postgres app --source s3://my-bucket/dev/app.dump --yes
```

For S3-compatible providers, provide the endpoint:

```bash
pyahu restore postgres app \
  --source s3://bucket/app.dump \
  --s3-endpoint-url http://localhost:9000 \
  --yes
```

The download uses `aws s3 cp` on the host when the source starts with `s3://`.

## Quick test

```bash
pyahu backup postgres app --dir ./backups
pyahu restore postgres app --source "$(ls -t ./backups/*.dump | head -1)" --yes
```

Keep dumps outside `.pyahu/local`. The `.pyahu/local` directory is generated state and can be removed together with local tests.
