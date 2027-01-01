# The landing page

One page in English (`/`) and Indonesian (`/id/`), and a second one for whoever compares (`/compare/`, `/id/compare/`), static, made with
[Astro](https://astro.build). They are complete without JavaScript, load nothing from other hosts and set no cookies. The demo of the panel is part
of the site, at `/demo/`.

```sh
make site-dev   # on :4321 with hot reload; links to the demo lead nowhere here
make site       # check and build everything into site/dist
cd site && npm run preview
```

## Where things are

| | |
|---|---|
| `src/i18n/en.ts`, `id.ts` | every word. Both files have the same keys, or `npm run check` fails |
| `src/components/` | one file for each section, in the order of `Landing.astro` and `ComparePage.astro` |
| `src/lib/` | the only JavaScript: `common.ts` on every page (theme, copy buttons), `page.ts` on the first (motion, the demo inside the page), `console.ts` (the console that answers), `cloth.ts` (the emblem one can type) |
| `src/data/platforms.ts` | where Gapura runs, for the data that search engines read. After a change here, look over `install`, `why` and `compare` in the copy |
| `src/data/compare.ts` | who is in the comparison, and the order of its rows. The words are in `compare` of the copy, one cell for each aspect |
| `src/data/benchmark.json` | measured numbers; the text around the charts is computed from them |
| `src/data/shots.json`, `public/shots/` | screenshots `<name>-<dark or light>-<en or id>.avif` and `.webp` |
| `scripts/` | cuts the fonts, draws the social image, adds the demo, allows only our own scripts, checks links and size |

Colours, the gate and the emblems are not copied: they are imported from `web/src`, and templates are read from `templates/`.
How far each game was tested comes from there too, from the field `evidence`; [docs/status.md](../docs/status.md#games) explains the levels.
[docs/design.md](../docs/design.md) applies here too, only with more room.

**What it says.** Gapura is a complete game server panel, for a VPS, a home server or a PC alike. First what is different, each with its proof, then the daily work. Other panels are described with facts and
sources, never as advice to take one or the other; what Gapura lacks stands in one list, *Not in Gapura yet*.

**Short.** The first page has at most eight sections, 1,050 words with those in its pictures, and 9,000 px at a width of 1440. Each section makes one
point and shows it. What needs more words goes to `/compare/` or into `docs/`. There is one width (`.wrap`) and one grid; only the gate at the
beginning and the one at the end reach the edges of the window.

**Phones.** Nobody hosts on one. A script in `InstallBox.astro` recognises phones and tablets; there the demo comes first, and the box with the command moves below it and begins with a
way to take the page to a computer. Without JavaScript the order is the same everywhere.

**Motion.** Every scene is drawn in its final state, and begins somewhere else only when JavaScript runs and nobody asked for less motion. Animate
`transform` and `opacity`, nothing else. A scene has `data-scene`, so it stands still off screen, and also after *Pause*. The gate follows the
scrolling with a view timeline in CSS; a browser without it shows the picture below the gate.

**Rules.** Every claim needs a source in `README.md` or `docs/`, with the same limits. Numbers about resources come only from
`benchmark.json`; the one exception stands in `benchmark.ts` with its source. Facts about other projects carry a link and the date they were checked, first in `docs/comparison.md`, then here.

**New numbers.** Run the benchmark (`docs/benchmarks.md`) and replace `benchmark.json`.

**New screenshots.** `node scripts/shots.mjs [names]` takes them from the demo, with Chrome, and those of the README too. Sizes and alternative texts are in the script.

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
- [ ] `honest` in the copy says the same as `docs/status.md`, and the exception for that file in `scripts/verify.mjs` is gone.
- [ ] The command for Docker works: `compose.yaml` can be fetched and starts the image.
- [ ] Private vulnerability reporting is switched on, as `SECURITY.md` promises.
- [ ] `SITE_URL=… SITE_PUBLIC=1 make site` succeeds, and the social image shows up when the address is pasted into a chat.
