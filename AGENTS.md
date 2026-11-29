# Working in this repository

Pyahu CLI (`pyahu`) is a Go command line tool that runs the services an application needs (PostgreSQL, ZITADEL,
RabbitMQ, Valkey, Kafka, Kafka Connect, Kafka UI, Grafana LGTM) in a local k3d cluster, from one `pyahu.yaml`.
It is for local development and validation. [CONTRIBUTING.md](CONTRIBUTING.md) has the full conventions.

## Map

| Path | What |
| ---- | ---- |
| `cmd/pyahu/` | Binary entry point, the only package that calls `os.Exit` |
| `internal/cli/` | Cobra commands, output rendering, styling; exit codes in `errors.go` and `app.go` |
| `internal/config/`, `pkg/schema/` | Stack discovery, strict YAML load, presets; the public v1alpha1 stack schema |
| `internal/kube/`, `internal/runtime/k3d/` | client-go reconciliation (one file per service); k3d config and lifecycle |
| `internal/doctor/`, `internal/certs/`, `internal/update/` | Dependency and port checks, local CA, release check and upgrade |
| `examples/` | `minimal.yaml` and `platform.yaml` stack files |
| `docs/specs/` | Product and implementation specs |
| `website/` | https://cli.pyahu.io: custom Astro landing page (`src/pages/index.astro`) and Starlight docs (`src/content/docs/docs/*.md`); `public/install.sh` is the installer |

## Commands

```sh
mise trust && mise install
mise run build      # ./bin/pyahu
mise run test       # go test ./...
mise run lint       # golangci-lint run ./...
mise run fmt        # gofmt -s -w cmd internal pkg
mise run smoke      # offline CLI smoke checks
mise run smoke-k3d  # real cluster lifecycle; needs Docker
mise run test-install
cd website && npm ci && npm run check && npm run build
```

CI (`.github/workflows/ci.yml`) runs `gofmt -l`, `go vet`, golangci-lint, `go test ./...`,
`./scripts/test-install.sh` and `goreleaser check`. `website.yml` runs `npm ci`, `npm run check` and `npm run build`.

## Rules

- Unit tests must not require Docker, k3d or Kubernetes: use the existing fakes.
- Normal operation may shell out to `k3d` but must not require `kubectl` or `helm`. Reconcile through client-go.
- Strict config: unknown fields in the stack file are errors.
- Every long-running operation takes a `context.Context`. Ctrl-C cancels and exits with code 130.
- A second `pyahu up` converges or does nothing.
- Keep stdout clean for machines. With `--output json` stdout carries only the JSON document, and
  `eval "$(pyahu env)"` reads stdout; notices, hints and errors go to stderr. Color and spinners only on a TTY.
- Exit codes are a contract with scripts. They are implemented in `internal/cli/errors.go`, documented in the
  "Exit codes" section of `website/src/content/docs/docs/commands.md`, listed in `docs/specs/pyahu-cli-v1.md`
  and asserted in `internal/cli/commands_test.go`. The spec says 2 for every usage error, but Cobra's own errors
  (unknown command or flag, wrong number of arguments) exit 1; the docs follow the code.
- `--yes` is a flag of `down --purge-data`, `restore postgres` (with its default `--clean`) and `upgrade`, not a
  global flag. Under `--no-input`, JSON output or a stdin that is not a terminal, those commands require it.
- A new docs page goes in the `sections` list in `website/astro.config.mjs`, with a one-line summary: that list
  builds the sidebar and `llms.txt`. Every docs page is also served as Markdown at `<path>.md`.

## Commits and releases

Conventional Commits on `main` (trunk-based). `.github/workflows/release.yml` tests every push to `main` and cuts
a release from the commit types since the last tag: `feat:` minor, `fix:` patch, `feat!:` or `BREAKING CHANGE`
major. `docs:`, `chore:`, `refactor:`, `style:`, `test:` and `ci:` do not release. GoReleaser builds the
binaries (`.goreleaser.yaml`). Keep subjects short and imperative.

Part of [Pyahu Community](https://pyahu.io/docs).
