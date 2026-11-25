# Contributing to LocalDevTool

Thanks for your interest. This page covers what it takes to get a change merged.
[docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) has more on the architecture and conventions (简体中文).

English | [简体中文](CONTRIBUTING.zh-CN.md)

## Before you start

- For a bug, [open an issue](../../issues/new/choose) first if none exists, so the fix is
  discussed before code is written.
- For a larger change, outline the approach in an issue or a draft pull request first.
- Security problems go through [SECURITY.md](SECURITY.md), not through public issues.

## Development setup

You need Go 1.26 or newer, Node.js 22 or newer, the Wails v3 CLI and Task; see
[Development](README.md#development) in the README. The checks that CI runs:

```sh
go test -race ./internal/...
golangci-lint run ./internal/...
cd frontend && npm run build
```

## Conventions

- **Bindings.** After changing a Go service under `internal/`, run
  `wails3 task common:generate:bindings` and commit the result under `frontend/bindings`. The
  frontend calls Go only through these generated functions.
- **Connection state.** The active connection of each service lives in `frontend/src/lib/state.ts`.
  Views watch it instead of keeping their own copy.
- **Empty connections.** Service methods take the connection name as their first argument. An
  empty name means that no connection is selected: the backend returns an error and the view
  shows its empty state rather than a message box.
- **Errors.** Go errors wrap their context with `fmt.Errorf("...: %w", err)`.
- **UI.** `<script setup>` with Naive UI. Lists have loading and empty states, and destructive
  actions ask for confirmation. Let layout and field names explain themselves; put rules into
  validation messages instead of helper text.
- **Tests.** Add a test when a change fixes a bug or adds logic under `internal/`. Integration
  tests use LocalStack on port 4566 and skip themselves when it is not running.
- **Changelog.** Add a line under `Unreleased` in [CHANGELOG.md](CHANGELOG.md) for anything a
  user can notice. `npm run release:version -- <version>` turns that section into the release's
  notes.

## Pull requests

1. Fork the repository and create a branch from `main`.
2. Keep the pull request to one change.
3. Fill in the pull request template. CI has to pass.

Contributions are accepted under the [Apache License 2.0](LICENSE): the license covers
intentional submissions without a separate agreement.

## Code of conduct

Everyone taking part in this project is expected to follow the
[Code of Conduct](CODE_OF_CONDUCT.md).
