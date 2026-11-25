#!/usr/bin/env node
// Render the Homebrew cask and push the rendered file to the tap repository.
// assemble.mjs does the rendering; pushing happens last in the publish job:
//
//   node scripts/release/cask.mjs push distribution/homebrew/localdevtool.rb
//
// Needs HOMEBREW_TAP_REPOSITORY and HOMEBREW_TAP_TOKEN.
import { readFileSync } from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { APP_NAME, fail, log, PACKAGE_NAME, render, repository, ROOT } from "./common.mjs";

const TEMPLATE = "packaging/homebrew/Casks/localdevtool.rb";

// checksums maps each macOS target (macos-arm64, macos-x64) to the SHA-256 of
// the zip published on the GitHub Release.
export function renderCask({ version, checksums }) {
  const values = {
    VERSION: version,
    REPOSITORY: repository(),
    SHA256_MACOS_ARM64: checksums["macos-arm64"],
    SHA256_MACOS_X64: checksums["macos-x64"],
  };
  for (const [key, value] of Object.entries(values)) {
    if (!value) fail(`cannot render the Homebrew cask: no value for ${key} (both macOS targets are needed)`);
  }
  return render(path.join(ROOT, TEMPLATE), values);
}

async function push(file) {
  const tap = process.env.HOMEBREW_TAP_REPOSITORY;
  const token = process.env.HOMEBREW_TAP_TOKEN;
  if (!tap) fail("HOMEBREW_TAP_REPOSITORY is not set. Add it under Settings > Secrets and variables > Actions > Variables.");
  if (!token) fail("HOMEBREW_TAP_TOKEN is not set. Add it under Settings > Secrets and variables > Actions > Secrets.");

  const [owner, repo] = tap.split("/");
  const url = `https://api.github.com/repos/${owner}/${repo}/contents/Casks/${PACKAGE_NAME}.rb`;
  const headers = {
    Authorization: `Bearer ${token}`,
    Accept: "application/vnd.github+json",
    "X-GitHub-Api-Version": "2022-11-28",
    "User-Agent": "localdevtool-release",
  };
  const content = readFileSync(file);
  const version = /^version "([^"]+)"/m.exec(content.toString())?.[1];

  // 404 means the cask does not exist yet (or the tap repository is empty).
  const current = await fetch(url, { headers });
  let sha;
  if (current.status === 200) {
    const existing = await current.json();
    if (Buffer.from(existing.content, "base64").equals(content)) {
      log(`tap ${tap} already has cask version ${version}`);
      return;
    }
    sha = existing.sha;
  } else if (current.status !== 404) {
    const error = await current.json().catch(() => ({}));
    fail(`reading ${tap} failed: HTTP ${current.status} ${error.message ?? ""}`.trim());
  }

  const updated = await fetch(url, {
    method: "PUT",
    headers: { ...headers, "Content-Type": "application/json" },
    body: JSON.stringify({
      message: `${APP_NAME} ${version}`,
      content: content.toString("base64"),
      ...(sha ? { sha } : {}),
    }),
  });
  if (!updated.ok) {
    const error = await updated.json().catch(() => ({}));
    fail(`updating ${tap} failed: HTTP ${updated.status} ${error.message ?? ""}`.trim());
  }
  const result = await updated.json();
  log(`pushed ${PACKAGE_NAME}.rb (${version}) to ${tap}: ${result.commit.html_url}`);
}

async function main(argv) {
  if (argv[0] === "push" && argv[1]) {
    await push(path.resolve(argv[1]));
    return;
  }
  fail("usage: cask.mjs push <rendered cask file>");
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main(process.argv.slice(2)).catch((err) => fail(err.message));
}
