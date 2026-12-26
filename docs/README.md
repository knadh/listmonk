# listmonk.app

Run `zola serve` in this directory to preview the website and documentation.
Run `zola build` to generate `public/`. Both use [Zola](https://www.getzola.org/) 0.23.6.

- `templates/index.html` renders the homepage with release data from `data/github.json`.
- `data/hosting.yml` lists providers for the homepage and hosting page. Set `docs_only: true` to show a provider only in the docs.
- `content/docs/` contains the documentation. Set `weight` for sidebar order and
  `extra.group` on the first page of each group. Wrap Go template examples in
  `{% raw %}` and `{% endraw %}`.
- `static/i18n/` contains the translation UI.
- GitHub Actions refreshes the release data when publishing.

## API reference

Edit `static/docs/swagger/collections.yaml` and preview it at
[`/docs/swagger/`](http://127.0.0.1:1111/docs/swagger/) with `zola serve`.
[Scalar](https://github.com/scalar/scalar) renders the OpenAPI spec in the browser.

To update Scalar, replace the files in `static/docs/swagger/scalar/` with
`dist/browser/standalone.js`, `LICENSE`, and `THIRD_PARTY_NOTICES` from the
[`@scalar/api-reference` npm package](https://registry.npmjs.org/@scalar/api-reference/-/api-reference-1.89.0.tgz)
(currently 1.89.0).
