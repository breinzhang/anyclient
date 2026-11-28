#!/usr/bin/env node
// Publish the tarballs in distribution/npm.
//
// In GitHub Actions this goes through npm trusted publishing (OIDC): nothing
// is stored, npm receives a short-lived token from the workflow itself and
// attaches provenance. Elsewhere it falls back to the local npm login.
//
// Platform packages go first so that `latest` of the launcher never points at
// a missing binary. A version that is already on npm is skipped, which makes
// a failed run safe to re-run.
//
//   node scripts/release/publish-npm.mjs                 publish
//   node scripts/release/publish-npm.mjs --dry-run        check every tarball, publish nothing
import path from "node:path";
import { pathToFileURL } from "node:url";
import { DISTRIBUTION, fail, log, npm, PACKAGE_NAME, readJson } from "./common.mjs";
import { TARGETS } from "./targets.mjs";

const REGISTRY = process.env.NPM_REGISTRY || "https://registry.npmjs.org";
// First npm release with trusted publishing.
const MIN_NPM_VERSION = [11, 5, 1];

function checkNpmVersion() {
  const { stdout } = npm(["--version"]);
  const [major, minor, patch] = stdout.trim().split(".").map(Number);
  const current = [major, minor, patch];
  for (let i = 0; i < 3; i++) {
    if (current[i] > MIN_NPM_VERSION[i]) return;
    if (current[i] < MIN_NPM_VERSION[i]) {
      fail(`npm ${stdout.trim()} is too old for trusted publishing; ${MIN_NPM_VERSION.join(".")} or newer is required.`);
    }
  }
}

function isPublished(entry) {
  const result = npm(["view", `${entry.name}@${entry.version}`, "version", "--json", "--registry", REGISTRY], {
    allowFailure: true,
  });
  if (result.status === 0) return true;
  if (/E404/.test(result.stderr + result.stdout)) return false;
  fail(`could not check ${entry.name}@${entry.version} on ${REGISTRY}:\n${result.stderr}`);
}

function main(argv) {
  const dryRun = argv.includes("--dry-run");
  const manifestPath = path.join(DISTRIBUTION, "npm", "packages.json");
  const manifest = readJson(manifestPath);
  const scope = manifest[manifest.length - 1].name.split("/")[0];
  const platforms = manifest.slice(0, -1).map((entry) => entry.name);
  const expected = TARGETS.map((t) => `${scope}/${PACKAGE_NAME}-${t.npm}`);
  for (const name of expected) {
    if (!platforms.includes(name)) fail(`${name} is missing from distribution/npm. Assemble all ${TARGETS.length} targets first.`);
  }
  if (manifest.at(-1).name !== `${scope}/${PACKAGE_NAME}`) fail("packages.json must list the launcher last.");

  // npm only issues itself an OIDC token inside a CI run that requested one.
  const oidc = Boolean(process.env.ACTIONS_ID_TOKEN_REQUEST_URL && process.env.ACTIONS_ID_TOKEN_REQUEST_TOKEN);
  if (!dryRun) {
    checkNpmVersion();
    if (!oidc) log("notice: not running with OIDC, publishing without provenance");
  }

  for (const entry of manifest) {
    const tarball = path.join(DISTRIBUTION, "npm", entry.file);
    if (!dryRun && isPublished(entry)) {
      log(`skip ${entry.name}@${entry.version}: already on npm`);
      continue;
    }
    log(`${dryRun ? "checking" : "publishing"} ${entry.name}@${entry.version}`);
    npm(["publish", tarball, "--access", "public", "--registry", REGISTRY, ...(oidc ? ["--provenance"] : []), ...(dryRun ? ["--dry-run"] : [])]);
  }
  log(dryRun ? "all tarballs passed npm's checks" : `published ${manifest.length} packages to ${REGISTRY}`);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main(process.argv.slice(2));
}
