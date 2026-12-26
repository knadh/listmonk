+++
title = "Introduction"
template = "docs.html"
page_template = "docs.html"
sort_by = "weight"
+++

# Introduction

listmonk is a self-hosted, high performance one-way mailing list and newsletter manager. It comes as a standalone binary and the only dependency is a Postgres database.

- [Install listmonk](@/docs/installation.md) with Docker or a binary, or choose a [hosting provider](@/docs/hosting.md).
- [Configure your instance](@/docs/configuration.md) and learn how [subscribers, lists and campaigns](@/docs/concepts.md) fit together.
- [Connect an application](@/docs/apis/apis.md) to manage subscribers or send messages over HTTP.

[![listmonk dashboard showing subscriber and campaign activity](/static/images/splash.webp)](/)

## Developers

listmonk is a free and open source software licensed under AGPLv3. If you are interested in contributing, check out the [GitHub repository](https://github.com/knadh/listmonk) and refer to the [developer setup](@/docs/developer-setup.md). The backend is written in Go and serves the admin UI as HTML.
