#!/usr/bin/env node
// Print the release notes of a version: its CHANGELOG section followed by the
// install commands. The output becomes the body of the GitHub Release.
//
//   node scripts/release/changelog.mjs 0.1.0
import path from "node:path";
import { pathToFileURL } from "node:url";
import { fail, npmScope, PACKAGE_NAME, readText, repository, ROOT } from "./common.mjs";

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
  // Homebrew names a user tap after the repository without its "homebrew-" prefix.
  const [owner, tap] = (process.env.HOMEBREW_TAP_REPOSITORY || `${repository().split("/")[0]}/homebrew-${PACKAGE_NAME}`)
    .split("/")
    .map((part, i) => (i === 1 ? part.replace(/^homebrew-/, "") : part));
  const install = [
    "## Install",
    "**Homebrew** (macOS)",
    "```sh\n" + `brew install --cask ${owner}/${tap}/${PACKAGE_NAME}` + "\n```",
    "**npm** (macOS, Linux, Windows)",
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
