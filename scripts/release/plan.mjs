#!/usr/bin/env node
// First job of the release workflow: work out the version, decide whether this
// run publishes, and validate the configuration before six build jobs spend
// runner time on a release that could not be published anyway.
//
// Inputs (GitHub Actions sets them automatically):
//   GITHUB_REF_TYPE / GITHUB_REF_NAME    a pushed v* tag always publishes
//   PUBLISH                               the checkbox of a manual run
//   NPM_SCOPE, HOMEBREW_TAP_REPOSITORY    repository variables
//   HOMEBREW_TAP_TOKEN                    repository secret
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
  const tap = process.env.HOMEBREW_TAP_REPOSITORY || "";
  if (!/^[A-Za-z0-9_.-]+\/homebrew-[A-Za-z0-9_.-]+$/.test(tap)) {
    fail(
      'HOMEBREW_TAP_REPOSITORY must look like "your-name/homebrew-localdevtool" (owner/repository, no https://, no .git). ' +
        "Add it under Settings > Secrets and variables > Actions > Variables.",
    );
  }
  if (!process.env.HOMEBREW_TAP_TOKEN) {
    fail("HOMEBREW_TAP_TOKEN is missing. Add it under Settings > Secrets and variables > Actions > Secrets.");
  }
  const identifier = /<key>CFBundleIdentifier<\/key>\s*<string>([^<]+)<\/string>/.exec(
    readText(path.join(ROOT, "build/darwin/Info.plist")),
  )?.[1];
  if (!identifier || identifier.startsWith("com.example.")) {
    fail(`build/darwin/Info.plist still has the placeholder bundle identifier "${identifier}". Set a real one first.`);
  }
}

function main() {
  const tagPushed = process.env.GITHUB_REF_TYPE === "tags";
  const version = checkVersion(tagPushed ? process.env.GITHUB_REF_NAME.replace(/^v/, "") : undefined);
  const publish = tagPushed || process.env.PUBLISH === "true";
  if (publish) checkConfiguration();

  if (process.env.GITHUB_OUTPUT) {
    appendFileSync(process.env.GITHUB_OUTPUT, `version=${version}\ntag=v${version}\npublish=${publish}\n`);
  }
  console.log(`version ${version}, tag v${version}, publish=${publish}`);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main();
}
