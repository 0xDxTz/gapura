# The landing page

One page in English (`/`) and Indonesian (`/id/`), static, made with [Astro](https://astro.build). It is readable without
JavaScript, loads nothing from other hosts and sets no cookies. The demo of the panel is part of it, at `/demo/`.

```sh
make site-dev   # on :4321 with hot reload; links to the demo lead nowhere here
make site       # check and build everything into site/dist
cd site && npm run preview
```

## Where things are

| | |
|---|---|
| `src/i18n/en.ts`, `id.ts` | every word. Both files have the same keys, or `npm run check` fails |
| `src/components/` | one file for each section, in the order of `Landing.astro` |
| `src/lib/` | the only JavaScript: theme, copy buttons, the demo inside the page, and the emblem one can type |
| `src/data/platforms.ts` | where Gapura runs: the row under the headline, the comparison and the description for search engines. A finished port is one word here, then a look over `install` in the copy |
| `src/data/compare.ts` | who is in the comparison. The words are in `compare` of the copy, one cell for each aspect; the page shows one panel beside Gapura at a time |
| `src/data/benchmark.json` | measured numbers; the text around the charts is computed from them |
| `src/data/shots.json`, `public/shots/` | screenshots `<name>-<dark or light>-<en or id>.avif` and `.webp` |
| `scripts/` | cuts the fonts, draws the social image, adds the demo, allows only our own scripts, checks links and size |

Colours, the gate and the emblems are not copied: they are imported from `web/src`, and templates are read from `templates/`.
[docs/design.md](../docs/design.md) applies here too, only with more room.

**Rules.** Every claim needs a source in `README.md` or `docs/`, with the same limits. Numbers about resources come only from
`benchmark.json`; the one exception stands in `benchmark.ts` with its source. Facts about other projects carry a link and the date they were checked, first in `docs/comparison.md`, then here.

**New numbers.** Run the benchmark (`docs/benchmarks.md`) and replace `benchmark.json`. If Gapura does not win a row, the page says so by itself.

**New screenshots.** `node scripts/shots.mjs [names]` takes them from the demo, with Chrome. Sizes and alternative texts are in `shots.json`.

## Settings of a build

| Variable | |
|---|---|
| `SITE_URL` | origin, such as `https://gapura.example`. Without it there is no canonical address, social image or sitemap |
| `SITE_BASE` | path, if the site is not at the root of the host, such as `/gapura` |
| `SITE_PUBLIC=1` | the launch: lets search engines in, and drops the notice that the repository is not public yet. Fails while numbers are a sample, or a screenshot or `docs/benchmarks.md` is missing |

## Hosting

The site runs at https://gapura.dxtz.dev: nginx on a server of ours, behind Cloudflare. Whoever has access to it updates it with

```sh
SITE_URL=https://gapura.dxtz.dev make site    # with SITE_PUBLIC=1 from the launch on
sh site/deploy/deploy.sh SSH_HOST             # keeps the last five versions
```

`deploy/nginx.conf` is the configuration there. Any other host for static files will do too; copy `site/dist` there. For a project page on GitHub Pages:

```sh
SITE_URL=https://0xdxtz.github.io SITE_BASE=/gapura SITE_PUBLIC=1 make site
```

- `404.html` should answer unknown paths. It also forwards deep links into the demo, on hosts that know only one such page.
- Files in `_astro/` and `demo/assets/` have a hash in their name and may be cached forever; everything else should be revalidated.
- The page and the demo share the storage of the browser: keys of the demo start with `gapura.`, ours with `site.`.

## Before the launch

- [ ] The repository is public. The install commands, *Source code* and all links to the documentation depend on it.
- [ ] The newest release is not marked as a pre-release and has `install.sh`: `curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sh -s -- --dry-run` works without signing in.
- [ ] The commands of the page were run once on a fresh machine, as a user and with `sudo`.
- [ ] `benchmark.json` has `"sample": false`, and `docs/benchmarks.md` is on `main`.
- [ ] All screenshots exist and show the current interface.
- [ ] `docs/comparison.md` was checked again, and the dates on the page (`29 December 2026` and `31 December 2026`) were updated.
- [ ] After the first release from the public repository: the package `gapura` on ghcr.io is public, and `docs/install.md` no longer says to build the image.
- [ ] The *Status* section says the same as the README.
- [ ] Private vulnerability reporting is switched on, as `SECURITY.md` promises.
- [ ] `SITE_URL=… SITE_PUBLIC=1 make site` succeeds, and the social image shows up when the address is pasted into a chat.
