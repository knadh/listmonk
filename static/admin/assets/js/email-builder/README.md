# listmonk visual email editor

This is listmonk's customized EmailBuilder.js editor, embedded by the admin's
`<visual-editor>` component.

From the repository root, build the editor and admin assets with:

```sh
make build-frontend
```

`make dist` and `make run` also build the editor automatically. Make installs
locked dependencies and rebuilds when source or build configuration changes.
The UMD bundle is generated in `static/admin/assets/js/email-builder/dist/`, then copied and
compressed into `static/admin/dist/email-builder/` by the admin build. Generated
bundles are ignored by Git; commit source changes only.

Use `make build-email-builder` to build just the editor. Before running the admin's
`bun run build` or `bun run watch` directly, run that target once.

For interactive development, run `bun run dev` in this directory.
