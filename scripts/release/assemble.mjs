#!/usr/bin/env node
// Collect dist/<target>/ from the build jobs into one distribution/ folder:
//
//   distribution/github/      assets for the GitHub Release, plus SHA256SUMS.txt
//   distribution/npm/         packed npm tarballs (platform packages, then the launcher) and packages.json
//   distribution/homebrew/    the rendered Homebrew cask
//
//   node scripts/release/assemble.mjs                   all six targets
//   node scripts/release/assemble.mjs macos-arm64 ...   only these, for a local dry run
import { cpSync, existsSync, mkdirSync, renameSync, rmSync } from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";
import {
  APP_NAME,
  copy,
  DISTRIBUTION,
  fail,
  log,
  npm,
  npmScope,
  PACKAGES,
  PACKAGE_NAME,
  render,
  repositoryUrl,
  ROOT,
  sha256,
  writeJson,
  writeText,
} from "./common.mjs";
import { renderCask } from "./cask.mjs";
import { findTarget, payload, releaseAssets, TARGETS } from "./targets.mjs";
import { checkVersion } from "./version.mjs";

const LICENSE = path.join(ROOT, "LICENSE");
const PLATFORM_TEMPLATE = path.join(ROOT, "packaging/npm/platform/package.json");
const LAUNCHER_TEMPLATE = path.join(ROOT, "packaging/npm/localdevtool");

// Packs a staging directory. npm runs inside it so that no path is parsed as
// a registry or git spec.
function pack(dir) {
  const [info] = JSON.parse(npm(["pack", "--json", "--ignore-scripts"], { cwd: dir }).stdout);
  renameSync(path.join(dir, info.filename), path.join(DISTRIBUTION, "npm", info.filename));
  return { name: info.name, version: info.version, file: info.filename, shasum: info.shasum };
}

function main(argv) {
  const scope = npmScope();
  const version = checkVersion();
  const targets = (argv.length > 0 ? argv : TARGETS.map((t) => t.target)).map(findTarget);
  const values = { SCOPE: scope, VERSION: version, REPOSITORY_URL: repositoryUrl() };

  const github = path.join(DISTRIBUTION, "github");
  const npmDir = path.join(DISTRIBUTION, "npm");
  const homebrew = path.join(DISTRIBUTION, "homebrew");
  for (const dir of [DISTRIBUTION, PACKAGES]) rmSync(dir, { recursive: true, force: true });
  for (const dir of [github, npmDir, homebrew, PACKAGES]) mkdirSync(dir, { recursive: true });

  // GitHub Release assets, in a stable order, and their checksums.
  const checksums = [];
  const zipChecksums = {};
  for (const t of targets) {
    for (const asset of releaseAssets(t, version)) {
      const source = path.join(ROOT, "dist", t.target, asset);
      if (!existsSync(source)) {
        fail(`dist/${t.target}/${asset} is missing. Build it with: scripts/release/build-target.sh ${t.target}`);
      }
      copy(source, path.join(github, asset));
      checksums.push([asset, sha256(source)]);
      if (t.os === "darwin" && asset.endsWith(".zip")) zipChecksums[t.target] = sha256(source);
    }
  }
  checksums.sort(([a], [b]) => a.localeCompare(b));
  writeText(path.join(github, "SHA256SUMS.txt"), `${checksums.map(([name, sum]) => `${sum}  ${name}`).join("\n")}\n`);

  // npm platform packages, one per target.
  const manifest = [];
  for (const t of targets) {
    const { source, file } = payload(t, version);
    const from = path.join(ROOT, "dist", t.target, source);
    if (!existsSync(from)) {
      fail(`dist/${t.target}/${source} is missing. Build it with: scripts/release/build-target.sh ${t.target}`);
    }
    const dir = path.join(PACKAGES, `${PACKAGE_NAME}-${t.npm}`);
    copy(from, path.join(dir, "payload", file));
    copy(LICENSE, dir);
    writeText(path.join(dir, "payload.sha256"), `${sha256(from)}  payload/${file}\n`);
    writeText(path.join(dir, "package.json"), render(PLATFORM_TEMPLATE, { ...values, PLATFORM: t.npm, OS: t.npmOs, CPU: t.npmCpu }));
    writeText(
      path.join(dir, "README.md"),
      `# ${scope}/${PACKAGE_NAME}-${t.npm}\n\n` +
        `Prebuilt LocalDevTool for ${t.npm}, used by [${scope}/${PACKAGE_NAME}](${repositoryUrl()}). ` +
        "It is installed automatically as an optional dependency; install the main package instead.\n",
    );
    manifest.push(pack(dir));
  }

  // The launcher is packed last so that `latest` never points at missing platform packages.
  const launcher = path.join(PACKAGES, PACKAGE_NAME);
  cpSync(LAUNCHER_TEMPLATE, launcher, { recursive: true });
  copy(LICENSE, launcher);
  for (const name of ["package.json", "README.md"]) {
    writeText(path.join(launcher, name), render(path.join(LAUNCHER_TEMPLATE, name), values));
  }
  manifest.push(pack(launcher));
  writeJson(path.join(npmDir, "packages.json"), manifest);

  // Homebrew cask. A partial run without both macOS targets cannot render it.
  if (targets.some((t) => t.os === "darwin")) {
    writeText(path.join(homebrew, "localdevtool.rb"), renderCask({ version, checksums: zipChecksums }));
  }

  log(`assembled ${APP_NAME} ${version} (${repositoryUrl()}) into distribution/`);
  for (const asset of [...checksums.map(([name]) => name), "SHA256SUMS.txt"]) log(`  github/${asset}`);
  for (const entry of manifest) log(`  npm/${entry.file}`);
  if (targets.some((t) => t.os === "darwin")) log("  homebrew/localdevtool.rb");
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main(process.argv.slice(2));
}
