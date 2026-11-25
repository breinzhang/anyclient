#!/usr/bin/env node
// Keep the version in every build-metadata file in sync and cut the release's
// section out of CHANGELOG.md. build/config.yml is the source of truth for the
// other files, which embed the same string for the macOS bundle, the Windows
// version resource, the NSIS installer and the nfpm packages.
//
//   node scripts/release/version.mjs 0.1.1       set the version everywhere
//   node scripts/release/version.mjs --check     verify the files agree, print the version
//   node scripts/release/version.mjs --check 0.1.1                 ... and equal this value
import path from "node:path";
import { pathToFileURL } from "node:url";
import { fail, log, readText, repository, ROOT, writeText } from "./common.mjs";

const SEMVER = /^\d+\.\d+\.\d+$/;

// One entry per file that embeds the version. Each pattern's second capture
// group is the version string.
const BUNDLE_VERSION = /(<key>CFBundle(?:ShortVersionString|Version)<\/key>\s*<string>)([^<]+)(<\/string>)/g;
const FIELDS = [
  { file: "build/config.yml", label: "info.version", pattern: /^(\s+version:\s*")([^"]+)(")/gm },
  { file: "build/darwin/Info.plist", label: "bundle version", pattern: BUNDLE_VERSION },
  { file: "build/darwin/Info.dev.plist", label: "bundle version", pattern: BUNDLE_VERSION },
  {
    file: "build/windows/info.json",
    label: "file/product version",
    pattern: /("(?:file_version|product_version|FileVersion|ProductVersion)":\s*")([^"]+)(")/g,
  },
  {
    file: "build/windows/nsis/wails_tools.nsh",
    label: "INFO_PRODUCTVERSION",
    pattern: /(!define INFO_PRODUCTVERSION ")([^"]+)(")/g,
  },
  {
    // The application's own identity comes first; the match is deliberately
    // non-global so the Common-Controls dependency version is left alone.
    file: "build/windows/wails.exe.manifest",
    label: "assemblyIdentity version",
    pattern: /^(\s*<assemblyIdentity type="win32" name="[^"]+" version=")([^"]+)(")/m,
  },
  { file: "build/linux/nfpm/nfpm.yaml", label: "version", pattern: /^(version:\s*")([^"]+)(")/gm },
];
const SOURCE_OF_TRUTH = FIELDS[0];

function versionsIn(field, text) {
  if (!field.pattern.global) {
    const match = text.match(field.pattern);
    return match ? [match[2]] : [];
  }
  return [...text.matchAll(field.pattern)].map((m) => m[2]);
}

export function currentVersion() {
  const source = SOURCE_OF_TRUTH;
  const found = versionsIn(source, readText(path.join(ROOT, source.file)));
  if (found.length !== 1) fail(`${source.file}: expected exactly one ${source.label}, found ${found.length}`);
  return found[0];
}

// Pass `changelog: false` only where the CHANGELOG is not expected to know the
// version yet; the release scripts always want it.
export function checkVersion(expected = currentVersion(), { changelog = true } = {}) {
  if (!SEMVER.test(expected)) fail(`version must have the form X.Y.Z, got "${expected}"`);
  for (const field of FIELDS) {
    const found = versionsIn(field, readText(path.join(ROOT, field.file)));
    if (found.length === 0) fail(`${field.file}: no ${field.label} found (was the file restructured?)`);
    const other = found.find((v) => v !== expected);
    if (other !== undefined) fail(`${field.file}: ${field.label} is ${other}, expected ${expected}`);
  }
  if (changelog && !hasChangelogSection(expected)) {
    fail(`CHANGELOG.md has no "## [${expected}]" section`);
  }
  return expected;
}

export function hasChangelogSection(version) {
  const escaped = version.replaceAll(".", "\\.");
  return new RegExp(`^## \\[${escaped}\\]`, "m").test(readText(path.join(ROOT, "CHANGELOG.md")));
}

// Turns the "Unreleased" section of CHANGELOG.md into the section of
// `version`, starts a fresh "Unreleased" above it and keeps the comparison
// links at the bottom current, following Keep a Changelog.
function cutChangelog(version) {
  const lines = readText(path.join(ROOT, "CHANGELOG.md")).split("\n");
  const start = lines.findIndex((line) => line === "## [Unreleased]");
  if (start === -1) fail('CHANGELOG.md has no "## [Unreleased]" section');
  // The section ends at the next release heading or at the link list.
  const end = lines.findIndex(
    (line, i) => i > start && (/^## \[/.test(line) || /^\[[^\]]+\]:\s/.test(line)),
  );
  const stop = end === -1 ? lines.length : end;
  const entries = lines.slice(start + 1, stop);
  if (!entries.some((line) => /^\s*-\s/.test(line))) {
    fail('CHANGELOG.md lists nothing under "Unreleased". Describe the changes of this release there first.');
  }
  const previous = /^## \[([^\]]+)\]/.exec(lines[stop] ?? "")?.[1];
  const base = `https://github.com/${repository()}`;
  const links = [
    `[Unreleased]: ${base}/compare/v${version}...HEAD`,
    previous
      ? `[${version}]: ${base}/compare/v${previous}...v${version}`
      : `[${version}]: ${base}/releases/tag/v${version}`,
  ];

  const rest = lines.slice(stop);
  const current = rest.findIndex((line) => line.startsWith("[Unreleased]:"));
  if (current === -1) rest.push(...links);
  else rest.splice(current, 1, ...links);
  writeText(path.join(ROOT, "CHANGELOG.md"), [
    ...lines.slice(0, start),
    "## [Unreleased]",
    "",
    `## [${version}] - ${new Date().toISOString().slice(0, 10)}`,
    ...entries,
    ...rest,
  ].join("\n"));
}

export function setVersion(version) {
  if (!SEMVER.test(version)) fail(`version must have the form X.Y.Z, got "${version}"`);
  cutChangelog(version);
  const changed = [];
  for (const field of FIELDS) {
    const file = path.join(ROOT, field.file);
    const text = readText(file);
    if (versionsIn(field, text).length === 0) fail(`${field.file}: no ${field.label} found`);
    const next = text.replace(field.pattern, (_m, before, _old, after) => `${before}${version}${after}`);
    if (next !== text) {
      writeText(file, next);
      changed.push(field.file);
    }
  }
  checkVersion(version);
  return changed;
}

function main(argv) {
  if (argv[0] === "--check") {
    process.stdout.write(`${checkVersion(argv[1])}\n`);
    return;
  }
  if (!argv[0] || argv[0].startsWith("-") || argv.length !== 1) {
    fail("usage: version.mjs <X.Y.Z> | --check [X.Y.Z]");
  }
  const changed = setVersion(argv[0]);
  log(`set version to ${argv[0]} in:`);
  for (const file of changed) log(`  ${file}`);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main(process.argv.slice(2));
}
