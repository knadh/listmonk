+++
title = "Developer setup"
weight = 310
extra.group = "Contributions"
+++

# Developer setup

The app is a Go backend that server-renders the admin UI (HTML templates with JS, built with [bun](https://bun.sh)).

## Pre-requisites

- Go and Make
- Bun and Python 3 to build the frontend
- Postgres database. If there is no local installation, the Docker DB can be used for development (`docker compose up -d db`)

## First time setup

1. The project uses go.mod, so it's best to clone it outside the Go src path.

   ```shell
   git clone https://github.com/knadh/listmonk.git
   cd listmonk
   ```

2. Copy `config.toml.sample` as `config.toml` and add your config.

   ```shell
   cp config.toml.sample config.toml
   ```
3. Build the frontend and the binary: `make dist` (builds the SSR admin and the Go binary, embedding the assets). Once the binary is built, run `./listmonk --install` to run the DB setup.

   ```shell
   make dist
   ./listmonk --install
   make run
   ```

For subsequent dev runs, use `make run`.

> [mailhog](https://github.com/mailhog/MailHog) is an excellent standalone mock SMTP server (with a UI) for testing and dev.

## Running the Docker dev environment

1. Run `make build-dev-docker` once to build the dev container which bundles Go, Postgres, Bun etc.
2. Run `make run-dev-docker` to start it and enter its shell.
3. Inside the shell, run `make run` which builds static assets, initializes a fresh DB, and starts listmonk on `:9000`.
4. For subsequent changes, simply Ctrl-C and re-run `make run` for changes to Go and static files to be picked up.

Run `make stop-dev-docker` to stop the container and `make rm-dev-docker` to completely remove it.

---

## Frontend tests

listmonk maintains a Playwright suite in `tests/` for end-to-end testing the admin UI. It runs in the Docker dev environment that bundles all the necessary dependencies (Postgres, Mailhog, Bun etc.).

### Running

<div role="alert" data-variant="warning" class="flex-col gap-1 mb-4">
  <strong>Use a disposable database</strong>

The test suite wipes and reinstalls the configured database schema.

</div>

Follow the steps described above to run and enter the Docker dev environment.

Inside the dev container shell at `/app`:

```sh
make dist
cd tests
bun install
bun playwright install --with-deps chromium
bun run test
```

## Production build

Run `make dist` to build the SSR admin frontend and the Go binary, embedding the static assets into a single self-contained binary, `listmonk`.
