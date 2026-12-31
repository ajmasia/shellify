# Shellify

Session manager for terminal multiplexers (tmux and zellij). It defines, saves and launches layouts of windows and panes, grouped by project. One Go binary, `sfy`, gives the CLI and an HTTP API; a React GUI edits sessions visually and can be embedded in the binary.

## Commands

Needs Go 1.24 and Node 22. `nix develop` opens a shell with both.

| Task | Command |
|---|---|
| Install dependencies | `go mod download && cd gui && npm ci` |
| Run the CLI without building | `./dev <sfy args>` |
| Run the API (port 3777) | `./dev server` |
| Run the GUI dev server (port 5173, proxies `/api` to 3777) | `make gui-dev` |
| Build the CLI | `make build` |
| Build with the GUI embedded | `make build-with-gui` |
| Test | `make test`, or `make test-race` as CI does |
| Lint Go | `make lint` |
| Lint the GUI | `make gui-lint` |
| Type-check the GUI | `cd gui && npx tsc -b` |
| Format Go | `make fmt` |
| Format the GUI | `cd gui && npm run lint:fix` |

- `npm run typecheck` checks no files: the root `tsconfig.json` only holds references. Use `npx tsc -b`.
- The GUI has no tests yet.
- `sfy` reads and writes `~/.config/shellify`. Set `SHELLIFY_CONFIG_DIR` to a scratch folder when trying things out.

## Layout

- `cmd/sfy/`: entry point.
- `internal/domain/`: entities and repository interfaces.
- `internal/application/`: services for projects, sessions, generation and launching.
- `internal/infrastructure/`: file storage, tmux and zellij generators, multiplexer detection and launching.
- `internal/interfaces/`: `cli/` (Cobra commands), `http/` (chi router and handlers), `tui/` (prompts).
- `gui/src/`: `features/` (projects, sessions, editor), `components/` (shared UI), `stores/` (MobX), `api/` (HTTP client), `domain/` (types).
- `gui/embed.go`, `gui/embed_stub.go`: embed `gui/dist` only with the `embed_gui` build tag.

## Conventions

- Commits follow Conventional Commits with a scope: `fix(cli): ...`, `feat(gui): ...`.
- Go: format with `gofmt` and `goimports` (local prefix `github.com/ajmasia/shellify`), handle errors explicitly, and keep tests beside the code in `_test.go` files.
- GUI: strict TypeScript, CSS Modules for styles, and the `@/` alias for `gui/src`.
- Add tests for new behaviour, and update `CHANGELOG.md` when a change affects users.
- Releases follow `RELEASING.md`; the version lives in `VERSION`.
