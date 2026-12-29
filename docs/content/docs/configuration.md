+++
title = "Configuration"
weight = 30
+++

# Configuration

## TOML configuration file

To generate a new sample configuration file, run:

```shell
./listmonk --new-config
```

One or more TOML files can be read by passing `--config config.toml` multiple times. Apart from a few low level configuration variables and the database configuration, all other settings can be managed from the `Settings` dashboard on the admin UI.

## Environment variables

Variables defined in `config.toml` can also be provided as environment variables prefixed by `LISTMONK_` with periods replaced by `__` (double underscore). To start listmonk purely with environment variables without a configuration file, set the environment variables and pass the config flag as `--config=""`.

Supported variables:

| Environment variable       | Example value  |
| ------------------------------ | -------------- |
| `LISTMONK_app__address`        | "0.0.0.0:9000" |
| `LISTMONK_db__host`            | db             |
| `LISTMONK_db__port`            | 5432           |
| `LISTMONK_db__user`            | listmonk       |
| `LISTMONK_db__password`        | listmonk       |
| `LISTMONK_db__database`        | listmonk       |
| `LISTMONK_db__ssl_mode`        | disable        |
| `LISTMONK_db__max_open`        | 25             |
| `LISTMONK_db__max_idle`        | 25             |
| `LISTMONK_db__max_lifetime`    | 300s           |
| `LISTMONK_db__params`          | "application_name=listmonk" |

## Customizing system templates

See [system templates](@/docs/templating.md#system-templates).

---

## Hosting under a subpath
Set **Settings → General → Root URL** to the full public URL, for example `https://example.com/apps/listmonk`. After restart, sign in at `/apps/listmonk/admin`. The API is at `/apps/listmonk/api` and the public health check is at `/apps/listmonk/health`.

Configure the reverse proxy **before** changing the root URL. It must forward the full request path, including `/apps/listmonk`. For example, an nginx location inside an existing server block can use `proxy_pass` without a trailing slash to preserve the path.

```nginx
location /apps/listmonk/ {
    proxy_pass http://127.0.0.1:9000;
    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

listmonk returns 404 for requests outside the configured path. Include the prefix on all routes below, including static files and uploads. Update integrations and OIDC callbacks when moving an existing instance. To keep links in previously sent emails working, forward the old public routes to the new ones, preserving the query string.

Use `{% raw %}{{ URI "/admin" }}{% endraw %}` in custom web templates to generate a path under the configured root.

## HTTP routes

When configuring auth proxies and web application firewalls, use this table.

### Private admin endpoints

| Methods | Route              | Description             |
| ------- | ------------------ | ----------------------- |
| `*`     | `/api/*`           | Admin APIs, excluding the public routes below |
| `GET`   | `/admin/*`         | Admin UI and HTML pages |
| `POST`  | `/webhooks/bounce` | Admin bounce webhook    |

### Public endpoints {#public-endpoints-to-expose-to-the-internet}

| Methods     | Route                        | Description                                   |
| ----------- | ---------------------------- | --------------------------------------------- |
| `GET, POST` | `/subscription/*`            | HTML subscription pages                       |
| `GET`       | `/link/*`                    | Tracked link redirection                      |
| `GET`       | `/campaign/*`                | Pixel tracking image                          |
| `GET`       | `/public/*`                  | Static files for HTML subscription pages      |
| `POST`      | `/webhooks/service/*`        | Bounce webhook endpoints for SES, Azure ACS, Sendgrid, and other supported providers |
| `GET`       | `/uploads/*`                 | The file upload path configured in media settings |
| `GET`       | `/api/public/lists`          | Active public lists                           |
| `POST`      | `/api/public/subscription`   | Public signups, if enabled                    |
| `GET`       | `/api/public/archive`        | Public campaign archive, if enabled           |
| `GET`       | `/api/public/captcha/altcha` | CAPTCHA challenge when using ALTCHA           |

## Secret key

listmonk generates and stores a secret key in the settings table (`internal.secret_key`) when it's first set up. This secret is used to sign links.

To rotate the key, run the following SQL and restart listmonk. **This invalidates all previously sent signed links.**

```sql
UPDATE settings SET value = TO_JSONB(ENCODE(GEN_RANDOM_BYTES(32), 'hex')) WHERE key = 'internal.secret_key';
```

---

## Media uploads

### Using filesystem

When configuring Docker volume mounts for using filesystem media uploads, you can follow either of two approaches. [The second option may be necessary if](https://github.com/knadh/listmonk/issues/1169#issuecomment-1674475945) your setup requires you to use `sudo` for docker commands.

After making any changes you will need to run `docker compose up -d`.

And under **Settings → Media** you put `/listmonk/uploads`.

### Using volumes

Using `docker volumes`, you can specify the name of volume and destination for the files to be uploaded inside the container.

```yaml
services:
  app:
    volumes:
      - listmonk-uploads:/listmonk/uploads

volumes:
  listmonk-uploads:
```

This volume is managed by `docker` itself, and you can find the host path with `docker volume inspect listmonk_listmonk-uploads`.

### Using bind mounts

```yaml
services:
  app:
    volumes:
      - ./data/uploads:/listmonk/uploads
```

The files will be available inside `./data/uploads` directory on the host machine.

To use the default `uploads` directory, change the mapping to `./uploads:/listmonk/uploads`.

---

## Logs

**Settings → Logs** in admin shows the last 5000 lines of the standard log output but gets erased when listmonk is restarted.

### Docker

Use [Docker logs](https://docs.docker.com/engine/reference/commandline/logs/) to follow the app or inspect database output. These commands use the container names in the sample Compose file.

```shell
docker logs -f listmonk_app
docker logs -t listmonk_db
```

Container info: `sudo docker inspect listmonk_app`

Docker logs to `/dev/stdout` and `/dev/stderr`. The logs are collected by the docker daemon and stored in your node's host path (by default). The same can be configured (/etc/docker/daemon.json) in your docker daemon settings to setup other logging drivers, logrotate policy and more, which you can read about [here](https://docs.docker.com/config/containers/logging/configure/).

### Binary

listmonk logs to `stdout`, which is usually not saved to any file. To save listmonk logs to a file use:

```shell
./listmonk > listmonk.log
```

For the [service file](https://github.com/knadh/listmonk/blob/master/listmonk%40.service), you can use the following to create a log file that persists after restarts. [More info](https://github.com/knadh/listmonk/issues/1462#issuecomment-1868501606).

```ini
ExecStart=/bin/bash -ce "exec /usr/bin/listmonk --config /etc/listmonk/config.toml --static-dir /etc/listmonk/static >>/etc/listmonk/listmonk.log 2>&1"
```

## Time zone

To change listmonk's time zone (logs, etc.) edit `docker-compose.yml` with any time zone listed [here](https://en.wikipedia.org/wiki/List_of_tz_database_time_zones). Then run `docker compose up -d` after making changes.

```yaml
environment:
  TZ: Etc/UTC
```

---

## SMTP

### Retries

The **Settings → SMTP → Retries** denotes the number of times a message that fails at the moment of sending is retried silently using different connections from the SMTP pool. The messages that fail even after retries are the ones that are logged as errors and ignored.

### SMTP ports

Some server hosts block outgoing SMTP ports (25, 465). You may have to contact your host to unblock them before being able to send e-mails. Eg: [Hetzner](https://docs.hetzner.com/cloud/servers/faq/#why-can-i-not-send-any-mails-from-my-server).

### HELO hostname

By default, listmonk will auto-generate a hostname and advertise that to the SMTP server. Certain hosts such as Google Workspace SMTP and relay require it to be set to a valid hostname (FQDN).

---

## Performance

### Batch size

The batch size parameter is useful when working with very large lists with millions of subscribers for maximising throughput. It is the number of subscribers that are fetched from the database sequentially in a single cycle (~5 seconds) when a campaign is running. Increasing the batch size uses more memory, but reduces the round trip to the database.

For slow dashboards or subscriber counts, see [Performance](@/docs/maintenance/performance.md).
