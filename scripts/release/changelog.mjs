#!/usr/bin/env node
// Print the release notes of a version: its CHANGELOG section followed by the
// install commands. The output becomes the body of the GitHub Release.
//
//   node scripts/release/changelog.mjs 0.1.0
import path from "node:path";
import { pathToFileURL } from "node:url";
import { fail, npmScope, PACKAGE_NAME, readText, ROOT } from "./common.mjs";

// Returns the body of the "## [version]" section, without the heading.
export function changelogSection(version) {
  const lines = readText(path.join(ROOT, "CHANGELOG.md")).split("\n");
  const start = lines.findIndex((line) => line.startsWith(`## [${version}]`));
  if (start === -1) fail(`CHANGELOG.md has no "## [${version}]" section`);
  // The section ends at the next version heading or at the link reference list.
  const end = lines.findIndex(
    (line, i) => i > start && (/^## \[/.test(line) || /^\[[^\]]+\]:\s/.test(line)),
  );
  return lines.slice(start + 1, end === -1 ? undefined : end).join("\n").trim();
}

export function releaseNotes(version) {
  const scope = npmScope();
  const install = [
    "## Install",
    "**npm** (macOS Apple Silicon, Windows x64)",
    "```sh\n" + `npm install -g ${scope}/${PACKAGE_NAME}` + "\n```",
    "Or download the installer for your platform from the assets below and check it against `SHA256SUMS.txt`.",
  ].join("\n\n");
  return `${changelogSection(version)}\n\n${install}\n`;
}

function main(argv) {
  if (!argv[0] || argv.length !== 1) fail("usage: changelog.mjs <X.Y.Z>");
  process.stdout.write(`${releaseNotes(argv[0])}\n`);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main(process.argv.slice(2));
}
