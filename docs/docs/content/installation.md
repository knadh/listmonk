# Installation

listmonk is a simple binary application that requires a Postgres database instance to run. The binary can be downloaded and run manually, or it can be run as a container with Docker compose.

## Binary
1. Download the [latest release](https://github.com/knadh/listmonk/releases) and extract the listmonk binary. `amd64` is the main one. It works for Intel and x86 CPUs.
1. `./listmonk --new-config` to generate config.toml. Edit the file.
1. `./listmonk --install` to install the tables in the Postgres DB (⩾ 12).
1. Run `./listmonk` and visit `http://localhost:9000` to create the Super Admin user and login.

!!! Tip
    To set the Super Admin username and password during installation, set the environment variables:
    `LISTMONK_ADMIN_USER=myuser LISTMONK_ADMIN_PASSWORD=xxxxx ./listmonk --install`

    To also create a Super Admin API user, for automation, add `LISTMONK_ADMIN_API_USER=myapiuser`. Its API token is written to stderr as `export LISTMONK_ADMIN_API_TOKEN="..."`.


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

!!! Tip
    To set the Super Admin username and password during setup, set the environment variables (only the first time):
    `LISTMONK_ADMIN_USER=myuser LISTMONK_ADMIN_PASSWORD=xxxxx docker compose up -d`


### Mounting a custom config.toml
The docker-compose file includes all necessary listmonk configuration as environment variables, `LISTMONK_*`.
If you would like to remove those and mount a config.toml instead:

#### 1. Save the config.toml file on the host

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

#### 2. Mount the config file in docker-compose.yml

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

!!! Warning
    Nightly releases are untested and may have bugs. Use at your own risk. Always take a backup of your Postgres database before using a nightly release.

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

## 3rd party hosting

<a href="https://www.nodion.com/en/deploy/listmonk/"><img loading="lazy" src="https://listmonk.app/static/images/host-nodion.svg" alt="Deploy to Nodion" style="max-width: 150px;" /></a>
<br />
<a href="https://www.kloudbean.com/listmonk-self-hosted"><img loading="lazy" src="https://listmonk.app/static/images/host-kloudbean.svg" alt="One-click deploy on Kloudbean" style="max-width: 150px;" /></a>
<br />
<a href="https://northflank.com/stacks/deploy-listmonk"><img loading="lazy" src="https://listmonk.app/static/images/host-northflank.webp" alt="One-click deploy on Northflank" style="max-width: 150px;" /></a>
<br />
<a href="https://railway.app/new/template/listmonk"><img loading="lazy" src="https://listmonk.app/static/images/host-railway.svg" alt="One-click deploy on Railway" style="max-width: 150px;" /></a>
<br />
<a href="https://zenith.hosting/host/listmonk"><img loading="lazy" src="https://listmonk.app/static/images/host-zenith.svg" alt="Deploy with Zenith" style="max-width: 150px;" /></a>
<br />
<a href="https://www.pikapods.com/pods?run=listmonk"><img loading="lazy" src="https://listmonk.app/static/images/host-pikapods.svg" alt="Deploy on PikaPod" style="max-width: 150px;" /></a>
<br />
<a href="https://elest.io/open-source/listmonk"><img loading="lazy" src="https://listmonk.app/static/images/host-elestio.webp" alt="Deploy on Elestio" style="max-width: 150px;" /></a>
<br />
<a href="https://zeabur.com/templates/5EDMN6"><img loading="lazy" src="https://listmonk.app/static/images/host-zeabur.svg" alt="Deploy on Zeabur" style="max-width: 150px;" /></a>
<br />
<a href="https://cloudzy.com/marketplace/listmonk/"><img loading="lazy" src="https://listmonk.app/static/images/host-cloudzy.svg" alt="Deploy to Cloudzy" style="max-width: 150px;" /></a>
<br />
<a href="https://lumadock.com/vps-hosting/listmonk"><img loading="lazy" src="https://listmonk.app/static/images/host-lumadock.svg" alt="Runs faster on LumaDock" style="max-width: 150px;" /></a>
<br />
<a href="https://pethost.dev/templates/listmonk/"><img loading="lazy" src="https://listmonk.app/static/images/host-pethost.svg" alt="Deploy on Pethost" style="max-width: 150px;" /></a>
<br />
<a href="https://weeny.cloud/deploy/listmonk"><img loading="lazy" src="/static/images/host-weeny-cloud.svg" alt="Deploy on Weeny.Cloud" style="max-width: 150px;" /></a>
<br />
<a href="https://podway.io/start?app=listmonk&ref=docs-listmonk"><img loading="lazy" src="https://listmonk.app/static/images/host-podway.svg" alt="Deploy on podway" style="max-width: 150px;" /></a>
<br />
<a href="https://www.simafri.com/en/guides/self-host-listmonk/"><img loading="lazy" src="https://listmonk.app/static/images/host-simafri.svg" alt="Self-host on Simafri" style="max-width: 150px;" /></a>
<br />
<a href="https://www.hostg.xyz/aff_c?offer_id=815&aff_id=249561&url_id=7169" title="One-click deployment on Hostinger. Sets up a listmonk instance with Docker in a few minutes, with full root access."><img loading="lazy" src="https://listmonk.app/static/images/host-hostinger.svg" alt="Deploy on Hostinger" style="max-width: 150px;" /></a>
<br />
<a href="https://zop.dev/zopday/app/deploy?image=listmonk%2Flistmonk%3Av6.2.0&port=9000&db=postgres&env=LISTMONK_db__host%3D%7Bpostgres.host%7D&env=LISTMONK_db__port%3D%7Bpostgres.port%7D&env=LISTMONK_db__user%3D%7Bpostgres.user%7D&env=LISTMONK_db__password%3D%7Bpostgres.password%7D&env=LISTMONK_db__database%3D%7Bpostgres.name%7D&env=LISTMONK_db__ssl_mode%3Ddisable&env=LISTMONK_app__address%3D0.0.0.0%3A9000&cmd=.%2Flistmonk+--install+--idempotent+--yes+--config+%27%27+%26%26+.%2Flistmonk+--config+%27%27&utm_source=github&utm_medium=one_click&utm_content=listmonk"><img loading="lazy" src="https://listmonk.app/static/images/host-zopday.svg" alt="Deploy to ZopDay" style="max-width: 150px;" /></a>
<br />
<a href="https://docs.controlplane.com/template-catalog/templates/listmonk?utm_source=listmonk&utm_medium=homepage&utm_campaign=upstream-listmonk"><img loading="lazy" src="https://listmonk.app/static/images/host-controlplane.svg" alt="Deploy on Control Plane" style="max-width: 150px;" /></a>
<br />
<a href="https://noderings.com/deploy/listmonk"><img loading="lazy" src="https://listmonk.app/static/images/host-noderings.svg" alt="Deploy on NodeRings" style="max-width: 150px;" /></a>
<br />
<a href="https://selfhost.dev/deploy/listmonk/?utm_source=listmonk&utm_medium=site&utm_campaign=oss_partnerships"><img loading="lazy" src="https://listmonk.app/static/images/host-selfhost.svg" alt="Deploy on Selfhost.dev" style="max-width: 150px;" /></a>

<a href="https://appdonia.com/self-host/listmonk"><img loading="lazy" src="https://listmonk.app/static/images/host-appdonia.svg" alt="Deploy on Appdonia" style="max-width: 150px;" /></a>
<br />
<a href="https://nocthost.com/apps/listmonk"><img loading="lazy" src="https://listmonk.app/static/images/host-nocthost.svg" alt="Deploy on NoctHost" style="max-width: 150px;" /></a>

<a href="https://corehost.io/p/listmonk?utm_source=github&utm_medium=readme"><picture><source media="(prefers-color-scheme: dark)" srcset="https://api.corehost.io/public/v1/apps/listmonk/badge/price?theme=dark"><img loading="lazy" alt="listmonk on CoreHost: from US$1.50/mo" src="https://api.corehost.io/public/v1/apps/listmonk/badge/price?theme=light" style="max-width: 150px;"></picture></a>

## Tutorials
* [Listmonk with Forward Email for Secure Newsletter Delivery](https://forwardemail.net/en/guides/newsletter-with-listmonk)
* [Informal step-by-step on how to get started with listmonk using *Railway*](https://github.com/knadh/listmonk/issues/120#issuecomment-1421838533)
* [Step-by-step tutorial for installation and all basic functions. *Amazon EC2, SES, docker & binary*](https://gist.github.com/MaximilianKohler/e5158fcfe6de80a9069926a67afcae11)
* [Step-by-step guide on how to install and set up listmonk on *AWS Lightsail with docker* (rameerez)](https://github.com/knadh/listmonk/issues/1208)
* [Quick setup on any cloud server using *docker and caddy*](https://github.com/samyogdhital/listmonk-caddy-reverse-proxy)
* [*Binary* install on Ubuntu 22.04 as a service](https://mumaritc.hashnode.dev/how-to-install-listmonk-using-binary-on-ubuntu-2204)
* [*Binary* install on Ubuntu 18.04 as a service (Apache & Plesk)](https://devgypsy.com/post/2020-08-18-installing-listmonk-newsletter-manager/)
* [*Binary and docker* on linux (techviewleo)](https://techviewleo.com/manage-mailing-list-and-newsletter-using-listmonk/)
* [*Binary* install on your PC](https://www.youtube.com/watch?v=fAOBqgR9Yfo). Discussions of limitations: [[1](https://github.com/knadh/listmonk/issues/862#issuecomment-1307328228)][[2](https://github.com/knadh/listmonk/issues/248#issuecomment-1320806990)].
* [*Docker on Rocky Linux 8* (nginx, Let's Encrypt SSL)](https://wiki.crowncloud.net/?How_to_Install_Listmonk_with_Docker_on_Rocky_Linux_8)
* [*Docker* with nginx reverse proxy, certbot SSL, and Gmail SMTP](https://www.maketecheasier.com/create-own-newsletter-with-listmonk/)
* [Install Listmonk on Self-hosting with *Pre-Configured AMI Package at AWS* by Single Click](https://meetrix.io/articles/how-to-install-llama-2-on-aws-with-pre-configured-ami-package/)
* [*Fly.io* working example](https://gitlab.com/votelog/apps/newsletter)
* [*Docker via Ansible* with the MASH playbook](https://github.com/mother-of-all-self-hosting/mash-playbook/blob/main/components/listmonk/README.md)
* [*Docker Compose* on a managed VPS, with Caddy or Nginx (Simafri)](https://www.simafri.com/en/guides/self-host-listmonk/)
