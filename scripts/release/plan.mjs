#!/usr/bin/env node
// First job of the release workflow: work out the version, decide whether this
// run publishes, and validate the configuration before the build jobs spend
// runner time on a release that could not be published anyway.
//
// Inputs (GitHub Actions sets them automatically):
//   GITHUB_EVENT_NAME / GITHUB_REF_TYPE / GITHUB_REF_NAME    a pushed v* tag always publishes
//   PUBLISH                               the checkbox of a manual run
//   NPM_SCOPE                             repository variable
//
// Output: version, tag and publish, written to the file named by GITHUB_OUTPUT.
import { appendFileSync } from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { fail, npmScope, readText, ROOT } from "./common.mjs";
import { checkVersion } from "./version.mjs";

function checkConfiguration() {
  if (!process.env.NPM_SCOPE) {
    fail("NPM_SCOPE is not set. Add it under Settings > Secrets and variables > Actions > Variables.");
  }
  npmScope();
  const identifier = /<key>CFBundleIdentifier<\/key>\s*<string>([^<]+)<\/string>/.exec(
    readText(path.join(ROOT, "build/darwin/Info.plist")),
  )?.[1];
  if (!identifier || identifier.startsWith("com.example.")) {
    fail(`build/darwin/Info.plist still has the placeholder bundle identifier "${identifier}". Set a real one first.`);
  }
}

function main() {
  const isTag = process.env.GITHUB_REF_TYPE === "tag";
  const version = checkVersion(isTag ? process.env.GITHUB_REF_NAME.replace(/^v/, "") : undefined);
  const publish = (isTag && process.env.GITHUB_EVENT_NAME === "push") || process.env.PUBLISH === "true";
  if (publish) checkConfiguration();

  if (process.env.GITHUB_OUTPUT) {
    appendFileSync(process.env.GITHUB_OUTPUT, `version=${version}\ntag=v${version}\npublish=${publish}\n`);
  }
  console.log(`version ${version}, tag v${version}, publish=${publish}`);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main();
}
