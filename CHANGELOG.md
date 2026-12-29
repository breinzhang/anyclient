# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.4.1] - 2026-12-30

### Fixed

- Restore MySQL filter and sort fields when table metadata and rows load concurrently.
- Keep MySQL connections open during concurrent startup requests and support timeouts over SSH tunnels.
- Refresh export previews when options change so downloads respect row limits and schema-only settings.
- Restore double-click navigation in ER diagrams and preserve styles in exported SVG files.
- Remove the duplicate New Connection button from empty connection lists.

### Added

- Combine MySQL filters with nested AND/OR groups, ranges, lists and text matching. Save filters per table and sort by multiple columns.
- Preview the generated SQL and open it in the editor. Keep the editor and results when switching back to the data grid.

## [0.4.0] - 2026-12-26

### Added

- **MySQL and Amazon Aurora (MySQL-Compatible)** client service with per-service
  connection management supporting standard MySQL and AWS Aurora clusters,
  password and AWS IAM database token authentication (reusing AWS Profile / SSO
  or static credentials), one-click AWS Aurora cluster discovery via RDS
  `DescribeDBClusters`, embedded AWS RDS global CA bundle TLS verification,
  Writer / Reader endpoint switching, cluster topology inspection
  (`INFORMATION_SCHEMA.REPLICA_HOST_STATUS`), read-only protection, and SSH
  bastion tunneling (password or private key).
- **MySQL Workspace** with categorized object explorer (tables with expandable
  columns and primary keys, views, procedures, functions and triggers),
  paginated data browser with server-side filtering/sorting, inline cell editing
  with SQL preview and atomic batch commit, row CRUD, table design (add/drop
  column, truncate), SQL/CSV/JSON export, Mock data generation, CodeMirror 6 SQL
  console (full-DB schema autocomplete, run current statement or full script,
  `EXPLAIN`, SQL formatter, `.sql` import, and confirmation guards for
  `UPDATE`/`DELETE` without `WHERE`), and an interactive pan/zoom SVG ER diagram.

## [0.3.0] - 2026-12-03

### Added

- **Redis** adds a command console in the workspace to execute arbitrary Redis
  commands with quoted-argument parsing, command autocomplete, quick commands,
  per-connection history, text/JSON reply views, blocking of streaming commands
  (`SUBSCRIBE`, `MONITOR`, etc.), and automatic key-list refresh on mutating
  commands.
- **S3** adds folder creation (supporting nested paths) and recursive local
  directory uploads with live file-count and byte progress reporting, preserving
  empty leaf directories.

## [0.2.2] - 2026-12-02

### Fixed

- **S3** continues fetching short `ListObjectsV2` pages until the requested
  page size is reached or the listing ends, skipping 0-byte directory
  placeholder objects so large mixed directories keep complete pages and
  accurate pagination cursors.
- **S3** requests URL-encoded keys only on demand when an XML syntax error
  occurs, preventing non-ASCII folder prefixes from being dropped during
  paginated listings on compatible endpoints.
- **S3** reuses clients per connection configuration and guards bucket list
  refreshes against stale concurrent responses.

## [0.2.1] - 2026-12-02

### Fixed

- **S3** requests URL-encoded keys so names with XML-incompatible characters
  do not break the first page of a directory. List requests stay within the
  S3 page size limit.
- **S3** keeps the current page when pagination fails and lets you retry the
  failed request. Searches start from the first page of the new prefix, and
  older responses cannot overwrite newer results.

## [0.2.0] - 2026-12-01

### Added

- **DynamoDB and S3** can connect through a named AWS Profile and reuse an AWS CLI SSO session. Leave Region blank to use the AWS configuration or set it for an individual connection.

## [0.1.1] - 2026-11-30

### Fixed

- **S3**: fix nested prefix navigation beyond level 2 where entering a
  subdirectory duplicated parent prefixes in both the breadcrumb and
  `ListObjectsV2` requests, and filter 0-byte directory marker objects matching
  the current prefix.

## [0.1.0] - 2026-11-25

First public release.

### Added

- **Per-service connections**: DynamoDB, S3 and Redis each keep their own
  connection list and active selection, so LocalStack, DynamoDB Local, MinIO,
  a local Redis and real AWS can coexist. Custom endpoints, path-style
  addressing and session tokens are supported. Connection tests use native
  probes (ListTables / ListBuckets / PING), so endpoints without STS work too.
- **DynamoDB**: list, describe, create and delete tables (hash/range keys,
  GSIs); paginated Scan and Query (sort-key conditions, GSI selection); get,
  put, update and delete single items; an item editor that switches between
  JSON, DynamoDB JSON and a form without losing data; batch import from JSON
  Lines with per-line error reporting, batch delete, batch get by primary key,
  and automatic retries for unprocessed items with live progress.
- **S3**: list, create and delete buckets (non-empty buckets are protected);
  prefix navigation with pagination; uploads that switch to multipart above
  5 MB; downloads through the native save dialog; delete, batch delete and
  cross-bucket copy; live upload and download progress.
- **Redis** (standalone and cluster): browse keys with SCAN and glob patterns,
  showing type and TTL; batch delete, rename, set and remove TTL; view and edit
  string, hash, list, set, zset and stream values; server overview with mode,
  version, memory and key count.
- Dark and light themes.
- Installers for macOS Apple Silicon (DMG / ZIP) and Windows x64 (NSIS /
  portable ZIP), plus an npm launcher with per-platform packages.

[Unreleased]: https://github.com/breinzhang/anyclient/compare/v0.4.1...HEAD
[0.4.1]: https://github.com/breinzhang/anyclient/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/breinzhang/anyclient/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/breinzhang/anyclient/compare/v0.2.2...v0.3.0
[0.2.2]: https://github.com/breinzhang/anyclient/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/breinzhang/anyclient/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/breinzhang/anyclient/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/breinzhang/anyclient/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/breinzhang/anyclient/releases/tag/v0.1.0
