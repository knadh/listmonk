# listmonk.app

Run `zola serve` in this directory to preview the website and documentation.
Run `zola build` to generate `public/`. Both use [Zola](https://www.getzola.org/) 0.23.6.

- `templates/index.html` renders the homepage with release data from `data/github.json`.
- `data/hosting.yml` lists providers for the homepage and hosting page. Set `docs_only: true` to show a provider only in the docs.
- `content/docs/` contains the documentation. Set `weight` for sidebar order and
  `extra.group` on the first page of each group. Wrap Go template examples in
  `{% raw %}` and `{% endraw %}`.
- `static/i18n/` contains the translation UI.
- GitHub Actions refreshes the release data and generates `/docs/swagger/` from
  `swagger/collections.yaml` when publishing.
