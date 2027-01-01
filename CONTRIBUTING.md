# Contributing

## Get it running

Go 1.26.12+ (older 1.26 releases have an `os.Root` symlink escape) and Node 22+.

```sh
make dev     # panel on :8420 with a local node, UI with hot reload on :5173
make check   # gofmt, vet, tests, type check, web tests, build, size of the first page load
```
CI also runs shellcheck, govulncheck and a root node on a real systemd (`.github/scripts/e2e.sh`). What reaches `main` is also tested on
Windows and macOS (`.github/workflows/desktop.yml`); `GOOS=windows go vet ./...` and `GOOS=darwin go vet ./...` find most trouble before.
Working only on Go? `go run ./cmd/gapura serve` is enough; without a built UI the panel serves a note.
The landing page is a project of its own: `make site-dev`, and [site/README.md](site/README.md).
Adding a game? You only need a YAML file, see [docs/templates.md](docs/templates.md).

## Reporting a problem

Paste what *Report a problem* in the panel or `gapura report` writes into the [form](https://github.com/0xDxTz/gapura/issues/new?template=bug.yml). It holds nothing private;
[more about it](docs/install.md#when-something-is-wrong). [How your installation went](https://github.com/0xDxTz/gapura/issues/new?template=install.yml) is worth a minute too, above all when it just worked.

## Where things go

[docs/architecture.md](docs/architecture.md) maps the packages and lists every route.
[docs/design.md](docs/design.md) is the visual language.

## Rules of the house

- Change `internal/api/types.go` first, run `make types`, then write both sides.
- Handlers return errors (`httpx`), they do not write them. SQL lives in `internal/panel/store`.
- Paths from users go through `os.Root`. Processes are started with argument lists; the only shell is
  the sandboxed one that runs a template.
- Contexts everywhere, no `init()` side effects, no global state, `log/slog` for logs.
- Tests sit next to the code and use the real thing (temp dirs, real SQLite, real processes) over mocks.
  A bug fix comes with a test that fails without it.
- Comments say why, not what.
- New dependencies need a reason in the pull request.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org): `fix(backup): skip folders that vanish`. Types are
  `feat`, `fix`, `docs`, `test`, `perf`, `refactor`, `style`, `build`, `ci` and `chore`; the scope is the part you touched. Pull requests are
  squashed, so their title has to read like that too.
