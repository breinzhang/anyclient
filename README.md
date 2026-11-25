# LocalDevTool

**Desktop GUI for S3, DynamoDB and Redis** — for AWS, LocalStack, DynamoDB Local, MinIO and any other compatible endpoint.

[![CI](https://github.com/breinzhang/awstool/actions/workflows/ci.yml/badge.svg)](../../actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/breinzhang/awstool)](../../releases/latest)
[![npm](https://img.shields.io/npm/v/@brein/localdevtool)](https://www.npmjs.com/package/@brein/localdevtool)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Platforms](https://img.shields.io/badge/platforms-macOS%2012%2B%20%C2%B7%20Windows%2010%2B%20%C2%B7%20Linux-blue.svg)](#installation)

English | [简体中文](README.zh-CN.md)

LocalDevTool is a native desktop application, built with Go, Wails and Vue 3. Each service keeps
its own list of connections, so a LocalStack stack, a DynamoDB Local container, a MinIO server,
a local Redis and a real AWS account can coexist and be switched between in one window.

> The interface is currently available in Simplified Chinese only.

## Contents

- [Screenshots](#screenshots)
- [Features](#features)
- [Installation](#installation)
- [Quick start](#quick-start)
- [Configuration](#configuration)
- [Development](#development)
- [Releasing](#releasing)
- [Known limitations](#known-limitations)
- [Contributing](#contributing)
- [License](#license)

## Screenshots

| DynamoDB | S3 |
| --- | --- |
| ![DynamoDB items in a table](docs/images/dynamodb.png) | ![S3 bucket with folders and objects](docs/images/s3.png) |
| **Redis** | **Connections** |
| ![Redis sorted-set editor](docs/images/redis.png) | ![New connection form](docs/images/connections.png) |

## Features

- **Per-service connections.** DynamoDB, S3 and Redis each have their own connection list and an
  active selection. Endpoints can be mixed freely; a connection test uses a native probe
  (ListTables, ListBuckets or PING), so endpoints without STS such as DynamoDB Local and MinIO
  test fine.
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
  - Overview: mode (and node count for clusters), version, memory usage and key count.
- Dark and light themes.

## Installation

| Channel | Install |
| --- | --- |
| Homebrew (macOS) | `brew install --cask breinzhang/localdevtool/localdevtool` |
| npm (macOS, Linux, Windows) | `npm install -g @brein/localdevtool`, then run `localdevtool` |
| GitHub Releases | [Download](../../releases/latest) a DMG, the Windows installer or a Linux package |

Requirements per platform:

| Platform | Architectures | Needs |
| --- | --- | --- |
| macOS 12 or newer | Apple Silicon, Intel | — |
| Windows 10 or newer | x64, ARM64 | [Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/), preinstalled on Windows 11 |
| Linux | x64, arm64 | GTK 4 and WebKitGTK 6.0: `libgtk-4-1` and `libwebkitgtk-6.0-4` on Debian and Ubuntu, `gtk4` and `webkitgtk6.0` on Fedora and Arch Linux |

Notes on the first launch:

- **macOS.** The app is signed ad-hoc, not with an Apple Developer certificate. If macOS refuses
  to open it, go to *System Settings → Privacy & Security* and click *Open Anyway*. If macOS 15 or
  newer reports the app as damaged, run `xattr -cr /Applications/LocalDevTool.app` once.
- **Windows.** SmartScreen warns about an unknown publisher: choose *More info → Run anyway*.
- **npm.** Node.js 18 or newer. The program for your platform is installed as an optional
  dependency; no install script runs and nothing is downloaded besides the packages themselves.
  On macOS the app bundle is unpacked to `~/Library/Caches/localdevtool/<version>` and opened
  with `open`, so the terminal is free again immediately. Windows starts the program detached
  as well. On Linux the process stays attached to the terminal so that start-up errors, such as
  missing libraries, remain visible.
  `localdevtool --version` checks that the package for this machine is installed and intact.

## Quick start

1. Start the services you want to work with, for example:

   ```sh
   docker run -d -p 4566:4566 localstack/localstack           # DynamoDB + S3
   docker run -d -p 8000:8000 amazon/dynamodb-local           # DynamoDB only
   docker run -d -p 9000:9000 minio/minio server /data        # S3
   docker run -d -p 6379:6379 redis                            # Redis
   ```

2. Pick a service in the sidebar, then open **Manage connections** (管理连接) → **New connection** (新建连接).
   Give the connection a name and fill in the endpoint:

   | Field | DynamoDB and S3 | Redis |
   | --- | --- | --- |
   | Endpoint | URL of the service. Leave empty for the real AWS endpoint. | One address per line; several lines make a cluster connection. |
   | Credentials | Region, access key and secret key. The **LocalStack** switch fills in the `test` credentials. A session token is optional. | Username and password, both optional. The database number is ignored in cluster mode. |
   | Options | S3 only: path-style addressing, which MinIO needs. | — |

3. Click **Test connection** (测试连接), save, and select the connection in the drop-down at the top.

For real AWS, leave the endpoint empty and enter the region and your credentials. Temporary
credentials work with the session token field.

## Configuration

Connections are stored in a single JSON file:

| Platform | Location |
| --- | --- |
| macOS | `~/Library/Application Support/localdevtool/config.json` |
| Linux | `~/.config/localdevtool/config.json` |
| Windows | `%AppData%\localdevtool\config.json` |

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

- macOS: Xcode Command Line Tools. Linux: a C compiler with `libgtk-4-dev` and
  `libwebkitgtk-6.0-dev`.

### Run and build

```sh
git clone https://github.com/breinzhang/awstool.git
cd awstool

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
AWSTOOL_HTTP_ADDR=:9345 ./bin/LocalDevTool    # then open http://localhost:9345
wails3 task build:server                       # or build a headless variant without a window
```

Native file dialogs and progress events only work inside the desktop window.

### Project layout

```
main.go                  Wails v3 entry point; registers the five services
internal/profile         per-service connection storage, CRUD and migration
internal/awscfg          aws.Config construction
internal/ddb             DynamoDB: tables, items, pagination, batches
internal/s3svc           S3: buckets, objects, transfer progress
internal/redissvc        Redis: SCAN, typed key editing, TTL (standalone and cluster)
internal/itemedit        conversion between JSON, DynamoDB JSON and form attributes
internal/httpdev         HTTP transport for browser debugging
frontend/src             Vue 3 + Naive UI + CodeMirror 6
frontend/bindings        generated TypeScript bindings; do not edit
build/                   Wails build assets and per-platform packaging
packaging/               npm and Homebrew package templates
scripts/release/         build and release automation
docs/DEVELOPMENT.md      architecture and conventions (简体中文)
```

## Releasing

Pushing a `v*` tag runs [the Release workflow](../../actions/workflows/release.yml): six build
jobs produce the installers, which are then assembled and published to GitHub Releases, npm
(trusted publishing, no token stored) and the Homebrew tap. A manual run only builds and
attaches the distribution for inspection unless *Publish* is ticked.

The one-time setup and the whole procedure, including troubleshooting, are in
[docs/RELEASING.md](docs/RELEASING.md) (简体中文).

## Known limitations

- The interface is Simplified Chinese only.
- Credentials are stored in plain text in the configuration file. Integration with the system
  credential store is not implemented.
- The installers are not signed with an Apple Developer certificate or a Windows code-signing
  certificate, hence the warnings on first launch.
- Linux needs GTK 4 and WebKitGTK 6.0, which older distributions do not provide; the package
  names are in the table above.
- There is no automatic update; update through the channel you installed from.

## Contributing

Bug reports and pull requests are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) explains the
development setup, the project conventions and how to get your changes merged. For a security
issue, please follow [SECURITY.md](SECURITY.md) instead of opening a public issue.

## License

[Apache License 2.0](LICENSE). Third-party components and their licenses are listed in
[THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).

LocalDevTool is built with [Wails](https://v3.wails.io), [Vue 3](https://vuejs.org),
[Naive UI](https://www.naiveui.com), [CodeMirror 6](https://codemirror.net), the
[AWS SDK for Go v2](https://github.com/aws/aws-sdk-go-v2) and [go-redis](https://github.com/redis/go-redis).
