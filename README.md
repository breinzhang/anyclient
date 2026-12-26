<p align="center">
  <img src="assets/icon.png" alt="anyclient icon" width="96" height="96" />
</p>

<h1 align="center">anyclient</h1>

<p align="center">
  Desktop GUI for S3, DynamoDB, Redis and MySQL / AWS Aurora — for AWS, LocalStack, DynamoDB Local, MinIO and any other compatible endpoint.
</p>

<p align="center">
  <strong>English</strong> | <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="../../actions/workflows/ci.yml"><img src="https://github.com/breinzhang/anyclient/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="../../releases/latest"><img src="https://img.shields.io/github/v/release/breinzhang/anyclient" alt="Release" /></a>
  <a href="https://www.npmjs.com/package/@brein/anyclient"><img src="https://img.shields.io/npm/v/@brein/anyclient" alt="npm" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue.svg" alt="License: Apache-2.0" /></a>
  <a href="#installation"><img src="https://img.shields.io/badge/platforms-macOS%20Apple%20Silicon%20%C2%B7%20Windows%20x64-blue.svg" alt="Platforms" /></a>
</p>

---

anyclient is a native desktop application, built with Go, Wails and Vue 3. Each service keeps
its own list of connections, so a LocalStack stack, a DynamoDB Local container, a MinIO server,
a local Redis, a MySQL instance, an Amazon Aurora cluster and a real AWS account can coexist and
be switched between in one window.

> The interface is currently available in Simplified Chinese only.

## Contents

- [Features](#features)
- [Installation](#installation)
- [Quick start](#quick-start)
- [Configuration](#configuration)
- [Development](#development)
- [Releasing](#releasing)
- [Known limitations](#known-limitations)
- [License](#license)

## Features

- **Per-service connections.** DynamoDB, S3, Redis and MySQL / Aurora each have their own
  connection list and an active selection. Endpoints can be mixed freely; a connection test uses
  a native probe (ListTables, ListBuckets, PING or SELECT VERSION()), so endpoints without STS
  such as DynamoDB Local and MinIO test fine.
- **DynamoDB**
  - Tables: list, details (keys, GSIs), create (with GSIs) and delete.
  - Items: paginated Scan and Query (partition key, optional sort-key condition, GSI selection),
    get, put, update and delete.
  - An item editor that switches between JSON, DynamoDB JSON and a form without losing data.
    Large numbers are kept exact, including above 2^53.
  - Batch operations: delete many items, import JSON Lines (plain or DynamoDB JSON, with line
    numbers for bad rows), fetch by primary keys with a list of the keys that were not found.
    Unprocessed items are retried automatically, with live progress.
- **S3**
  - Buckets: list, create and delete. A bucket that is not empty cannot be deleted.
  - Objects: browse by prefix with pagination, upload (multipart above 5 MB), download to a
    native save dialog, delete, batch delete and copy across buckets.
  - Live progress for uploads and downloads.
- **Redis** (standalone and cluster)
  - Keys: browse with SCAN and a glob pattern, with type and TTL next to each key; batch delete,
    rename, set or remove a TTL.
  - Values: view and edit string, hash, list, set, sorted set and stream values, with
    field-level editing for hashes and sorted sets.
  - Command console: execute arbitrary Redis commands with quoted arguments, autocomplete,
    history and text/JSON reply views.
  - Overview: mode (and node count for clusters), version, memory usage and key count.
- **MySQL and Amazon Aurora (MySQL-Compatible)**
  - Connections: standard MySQL and Amazon Aurora modes, password or AWS IAM database token
    authentication (reusing AWS Profile / SSO or static credentials), one-click AWS Aurora
    cluster discovery, built-in AWS RDS global CA bundle for TLS, Writer / Reader endpoint
    switching, read-only protection, and SSH bastion tunneling (password or private key).
  - Explorer: categorized database object tree for tables (with inline expandable columns and
    primary keys), views, stored procedures, functions and triggers with DDL inspection.
  - Data grid & schema: paginated table browsing with server-side filtering and sorting, inline
    cell editing with atomic batch commit and SQL preview, row insert/edit/delete, visual table
    design (add/drop column, truncate), SQL/CSV/JSON export and realistic Mock data generation.
  - SQL console & ER diagram: CodeMirror 6 MySQL editor with full-database schema autocomplete,
    run current statement (`Cmd/Ctrl+Enter`) or full script (`Shift+Cmd/Ctrl+Enter`), EXPLAIN,
    SQL formatting, `.sql` file import, safety prompts for `UPDATE`/`DELETE` without `WHERE`,
    and an interactive pan/zoom SVG ER diagram generated from foreign keys.
- Dark and light themes.

## Installation

| Channel | Install |
| --- | --- |
| npm (macOS Apple Silicon, Windows x64) | `npm install -g @brein/anyclient`, then run `anyclient` |
| GitHub Releases | [Download](../../releases/latest) the macOS DMG or Windows x64 installer |

Requirements per platform:

| Platform | Architectures | Needs |
| --- | --- | --- |
| macOS 12 or newer | Apple Silicon (M-series) | — |
| Windows 10 or newer | x64 (amd64) | [Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/), preinstalled on Windows 11 |

Notes on the first launch:

- **macOS.** The app is signed ad-hoc, not with an Apple Developer certificate. If macOS refuses
  to open it, go to *System Settings → Privacy & Security* and click *Open Anyway*. If macOS 15 or
  newer reports the app as damaged, run `xattr -cr /Applications/anyclient.app` once.
- **Windows.** SmartScreen warns about an unknown publisher: choose *More info → Run anyway*.
- **npm.** Node.js 18 or newer. The program for your platform is installed as an optional
  dependency; no install script runs and nothing is downloaded besides the packages themselves.
  On macOS the app bundle is unpacked to `~/Library/Caches/anyclient/<version>` and opened
  with `open`, so the terminal is free again immediately. Windows starts the program detached
  as well.
  `anyclient --version` checks that the package for this machine is installed and intact.

## Quick start

1. Start the services you want to work with, for example:

   ```sh
   docker run -d -p 4566:4566 localstack/localstack           # DynamoDB + S3
   docker run -d -p 8000:8000 amazon/dynamodb-local           # DynamoDB only
   docker run -d -p 9000:9000 minio/minio server /data        # S3
   docker run -d -p 6379:6379 redis                           # Redis
   docker run -d -p 3306:3306 -e MYSQL_ROOT_PASSWORD=root mysql:8.4  # MySQL
   ```

2. Pick a service in the sidebar, then open **Manage connections** (管理连接) → **New connection** (新建连接).
   Give the connection a name and fill in the endpoint:

   | Field | DynamoDB and S3 | Redis |
   | --- | --- | --- |
   | Endpoint | URL of the service. Leave empty for the real AWS endpoint. | One address per line; several lines make a cluster connection. |
   | Credentials | Region, access key and secret key. The **LocalStack** switch fills in the `test` credentials. A session token is optional. | Username and password, both optional. The database number is ignored in cluster mode. |
   | Options | S3 only: path-style addressing, which MinIO needs. | — |

3. Click **Test connection** (测试连接), save, and select the connection in the drop-down at the top.

To connect with AWS SSO, run `aws sso login --profile dev` in your terminal. In the DynamoDB or S3
connection form, choose **AWS Profile** as the credential source, select `dev`, then test and save
the connection. Leave Region blank to use the AWS configuration. If the SSO session expires,
run the same login command and retry.

## Configuration

Connections are stored in a single JSON file:

| Platform | Location |
| --- | --- |
| macOS | `~/Library/Application Support/anyclient/config.json` |
| Windows | `%AppData%\anyclient\config.json` |

```json
{
  "active": { "dynamodb": "localstack", "s3": "minio", "redis": "local" },
  "dynamodb": [
    { "name": "localstack", "endpointURL": "http://localhost:4566", "region": "us-east-1",
      "accessKeyID": "test", "secretAccessKey": "test", "isLocalStack": true, "pathStyle": false }
  ],
  "s3": [
    { "name": "minio", "endpointURL": "http://localhost:9000", "region": "us-east-1",
      "accessKeyID": "minioadmin", "secretAccessKey": "minioadmin", "isLocalStack": false, "pathStyle": true }
  ],
  "redis": [
    { "name": "local", "addrs": ["127.0.0.1:6379"], "db": 0, "cluster": false }
  ]
}
```

The file is created with owner-only permissions on first save. The `active` map holds the selected
connection per service. A configuration written by an earlier version, with one shared profile
for all AWS services, is migrated on the next start.

## Development

### Prerequisites

- Go 1.26 or newer and Node.js 22 or newer.
- The Wails v3 CLI and Task:

  ```sh
  go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
  go install github.com/go-task/task/v3/cmd/task@latest
  ```

- macOS: Xcode Command Line Tools.

### Run and build

```sh
git clone https://github.com/breinzhang/anyclient.git
cd anyclient

wails3 dev                        # development mode with hot reload
wails3 task build                 # production build for this platform, written to bin/

wails3 task common:generate:bindings   # after changing a Go service
```

The frontend calls Go only through the bindings generated into `frontend/bindings`; regenerate
them whenever a service signature changes.

### Tests and checks

```sh
go test -race ./internal/...          # integration tests join in when LocalStack listens on :4566
golangci-lint run ./internal/...
cd frontend && npm run build          # type-check with vue-tsc and production bundle
```

`AWSTOOL_REAL_AWS=1 go test ./internal/...` runs a small suite against real AWS. It creates and
removes temporary resources and uses the credentials from your environment.

### Debugging in a browser

Set `AWSTOOL_HTTP_ADDR` to serve the interface and its IPC over HTTP, so ordinary browser tools
can drive it:

```sh
AWSTOOL_HTTP_ADDR=:9345 ./bin/anyclient       # then open http://localhost:9345
wails3 task build:server                       # or build a headless variant without a window
```

Native file dialogs and progress events only work inside the desktop window.

### Project layout

```
main.go                  Wails v3 entry point; registers the six services
internal/profile         per-service connection storage, CRUD and migration
internal/awscfg          aws.Config construction
internal/ddb             DynamoDB: tables, items, pagination, batches
internal/s3svc           S3: buckets, objects, transfer progress
internal/redissvc        Redis: SCAN, typed key editing, command console, TTL (standalone and cluster)
internal/mysqlsvc        MySQL & Amazon Aurora: explorer, data grid, SQL console, ER diagram, IAM auth, SSH tunnel
internal/itemedit        conversion between JSON, DynamoDB JSON and form attributes
internal/httpdev         HTTP transport for browser debugging
frontend/src             Vue 3 + in-house UI kit + CodeMirror 6
frontend/bindings        generated TypeScript bindings; do not edit
build/                   Wails build assets and per-platform packaging
packaging/               npm package templates
scripts/release/         build and release automation
```

## Releasing

Pushing a `v*` tag runs [the Release workflow](../../actions/workflows/release.yml): two build
jobs (`macos-arm64` and `windows-x64`) produce the installers, which are then assembled and published
to GitHub Releases and npm (trusted publishing, no token stored). A manual run only builds and
attaches the distribution for inspection unless *Publish* is ticked.

## Known limitations

- The interface is Simplified Chinese only.
- Credentials are stored in plain text in the configuration file. Integration with the system
  credential store is not implemented.
- The installers are not signed with an Apple Developer certificate or a Windows code-signing
  certificate, hence the warnings on first launch.
- There is no automatic update; update through the channel you installed from.

## License

[Apache License 2.0](LICENSE). Third-party components and their licenses are listed in
[THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).

anyclient is built with [Wails](https://v3.wails.io), [Vue 3](https://vuejs.org),
[CodeMirror 6](https://codemirror.net), the
[AWS SDK for Go v2](https://github.com/aws/aws-sdk-go-v2) and [go-redis](https://github.com/redis/go-redis).
