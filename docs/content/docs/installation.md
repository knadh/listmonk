+++
title = "Installation"
weight = 20
extra.group = "Getting Started"
+++

# Installation

listmonk is a simple binary application that requires a Postgres database instance to run. The binary can be downloaded and run manually, or it can be run as a container with Docker compose.

## Binary
1. Download the [latest release](https://github.com/knadh/listmonk/releases) and extract the listmonk binary. `amd64` is the main one. It works for Intel and x86 CPUs.
1. `./listmonk --new-config` to generate config.toml. Edit the file.
1. `./listmonk --install` to install the tables in the Postgres DB (⩾ 12).
1. Run `./listmonk` and visit `http://localhost:9000` to create the Super Admin user and login.

<div role="alert" data-variant="success" class="flex-col gap-1 mb-4">
  <strong>Tip</strong>

To set the Super Admin username and password during installation, set the environment variables:
`LISTMONK_ADMIN_USER=myuser LISTMONK_ADMIN_PASSWORD=xxxxx ./listmonk --install`

To also create a Super Admin API user, for automation, add `LISTMONK_ADMIN_API_USER=myapiuser`. Its API token is written to stderr as `export LISTMONK_ADMIN_API_TOKEN="..."`.

</div>


## Docker

The latest image is available on DockerHub at `listmonk/listmonk:latest`

The recommended method is to download the [docker-compose.yml](https://github.com/knadh/listmonk/blob/master/docker-compose.yml) file, customize it for your environment and then to simply run `docker compose up -d`.

```shell
# Download the compose file to the current directory.
curl -LO https://github.com/knadh/listmonk/raw/master/docker-compose.yml

# To run the latest v7 beta, edit the compose file and
# change the image to: listmonk/listmonk:beta

# Run the services in the background.
docker compose up -d
```

Then, visit `http://localhost:9000` to create the Super Admin user and login.

<div role="alert" data-variant="success" class="flex-col gap-1 mb-4">
  <strong>Tip</strong>

To set the Super Admin username and password during setup, set the environment variables (only the first time):
`LISTMONK_ADMIN_USER=myuser LISTMONK_ADMIN_PASSWORD=xxxxx docker compose up -d`

</div>


### Mounting a custom config.toml {#mounting-a-custom-configtoml}
The docker-compose file includes all necessary listmonk configuration as environment variables, `LISTMONK_*`.
If you would like to remove those and mount a config.toml instead:

#### 1. Save the config.toml file on the host {#1-save-the-configtoml-file-on-the-host}

```toml
[app]
address = "0.0.0.0:9000"

# Database.
[db]
host = "listmonk_db" # Postgres container name in the compose file.
port = 5432
user = "listmonk"
password = "listmonk"
database = "listmonk"
ssl_mode = "disable"
max_open = 25
max_idle = 25
max_lifetime = "300s"
```

#### 2. Mount the config file in docker-compose.yml {#2-mount-the-config-file-in-docker-composeyml}

```yaml
  app:
    ...
    volumes:
    - /path/on/your/host/config.toml:/listmonk/config.toml
```

#### 3. Change the `--config ''` flags in the `command:` section to point to the path

```yaml
command: [sh, -c, "./listmonk --install --idempotent --yes --config /listmonk/config.toml && ./listmonk --upgrade --yes --config /listmonk/config.toml && ./listmonk --config /listmonk/config.toml"]
```

-----------

## Nightly

<div role="alert" data-variant="warning" class="flex-col gap-1 mb-4">
  <strong>Warning</strong>

Nightly releases are untested and may have bugs. Use at your own risk. Always take a backup of your Postgres database before using a nightly release.

</div>

A nightly build is automatically published with the latest changes merged to the repository. If you want to access the latest changes without waiting for versioned releases, you can obtain the nightly builds and follow the same instructions above.

- **Docker**: `listmonk/listmonk:nightly` (use this as the image name in the docker-compose file)
- **Binary**: [Download nightly release](https://github.com/knadh/listmonk/releases/nightly)


## Compiling from source

To compile the latest unreleased version (`master` branch):

1. Make sure `go` and `bun` are installed on your system.
2. `git clone git@github.com:knadh/listmonk.git`
3. `cd listmonk && make dist`. This will build the SSR admin frontend and generate the `listmonk` binary.


## Helm chart for Kubernetes

A Helm chart for installing listmonk on a Kubernetes cluster is maintained by the community in the [HelmForge charts repository](https://github.com/helmforgedev/charts/tree/main/charts/listmonk).

To use the Helm chart, configure `values.yaml` according to your needs, and then run the following command:

```shell
$ helm upgrade \
    --create-namespace \
    --install listmonk listmonk \
    --namespace listmonk \
    --repo https://repo.helmforge.dev \
    --values values.yaml
```

See also <a id="3rd-party-hosting" href="/docs/hosting/">3rd party hosting</a> and <a id="tutorials" href="/docs/tutorials/">tutorials</a>.
