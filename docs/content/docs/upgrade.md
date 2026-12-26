+++
title = "Upgrade"
weight = 40
+++

# Upgrade

Choose the instructions for your [binary](#binary) or [Docker](#docker) installation.

<div role="alert" data-variant="warning" class="flex-col gap-1 mb-4">
  <strong>Warning</strong>

Always take a backup of the Postgres database before upgrading listmonk.

</div>

## Binary

1. Stop the running instance of listmonk.
2. Download the [latest release](https://github.com/knadh/listmonk/releases) and extract the listmonk binary and overwrite the previous version.
3. `./listmonk --upgrade` to upgrade an existing database schema. Upgrades are idempotent and running them multiple times has no side effects.
4. Run `./listmonk` again.

If you installed listmonk as a service, you will need to stop it before overwriting the binary. Something like `sudo systemctl stop listmonk` or `sudo service listmonk stop` should work. Then overwrite the binary with the new version, then run `./listmonk --upgrade`, and `start` it back with the same commands.

## Docker

**Important:** The following instructions are for the new [docker-compose.yml](https://github.com/knadh/listmonk/blob/master/docker-compose.yml) file. The `--upgrade` step runs automatically.

```shell
docker compose stop app
docker compose pull
docker compose up -d app
```

### Older Compose files

If you are using an older docker-compose.yml file, you have to run the `--upgrade` step manually.

```shell
docker-compose down
docker-compose pull && docker-compose run --rm app ./listmonk --upgrade
docker-compose up -d app db
```

## Nightly

See [here](@/docs/installation.md#nightly) for instructions on how to access the nightly builds.

---

## Downgrade

To restore a previous version, you have to restore the DB for that particular version. DBs that have been upgraded with a particular version shouldn't be used with older versions. There may be DB changes that a new version brings that are incompatible with previous versions.

**General steps:**

1. Stop listmonk.
2. Restore your pre-upgrade database.
3. If you're using `docker compose`, edit `docker-compose.yml` and change `listmonk/listmonk:latest` to `listmonk/listmonk:v2.4.0` _(for example)_.
4. Restart.

### Docker example

The following example assumes a database and user named `listmonk`. Adjust the connection details, backup path and version for your installation.

<div role="alert" data-variant="warning" class="flex-col gap-1 mb-4">
  <strong>Restoring replaces the current data</strong>

Restore your pre-upgrade DB (required) _(be careful, this will wipe your existing DB)_. Verify the target database and backup before dropping the `public` schema.

</div>

1. Stop the app and connect to Postgres.

   ```shell
   docker stop listmonk_app
   psql -h 127.0.0.1 -p 5432 -U listmonk -W listmonk
   ```

2. In `psql`, recreate the schema. Then enter `\q` to return to the shell.

   ```sql
   DROP SCHEMA public CASCADE;
   CREATE SCHEMA public;
   ```

3. Restore the backup from the shell.

   ```shell
   psql -v ON_ERROR_STOP=1 -h 127.0.0.1 -p 5432 -U listmonk -W listmonk < listmonk-preupgrade-db.sql
   ```

4. Set the app image in `docker-compose.yml` to the matching release, for example `listmonk/listmonk:v2.4.0`.
5. Run `docker compose up -d` to restart the services.
