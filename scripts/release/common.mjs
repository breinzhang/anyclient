// Shared helpers for the release scripts. Every path resolves from the
// repository root so the scripts behave the same locally and in GitHub Actions.
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  accessSync,
  copyFileSync,
  mkdirSync,
  readFileSync,
  statSync,
  writeFileSync,
} from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const ROOT = path.resolve(fileURLToPath(new URL("../..", import.meta.url)));
export const DIST = path.join(ROOT, "dist");
export const PACKAGES = path.join(ROOT, "packages");
export const DISTRIBUTION = path.join(ROOT, "distribution");

export const APP_NAME = "LocalDevTool";
export const PACKAGE_NAME = "localdevtool";

// Defaults for local runs. GitHub Actions overrides the repository through
// GITHUB_REPOSITORY and the npm scope through the NPM_SCOPE repository variable.
export const DEFAULT_REPOSITORY = "breinzhang/awstool";
export const DEFAULT_NPM_SCOPE = "@brein";

export function repository() {
  return process.env.GITHUB_REPOSITORY || DEFAULT_REPOSITORY;
}

export function repositoryUrl() {
  return `https://github.com/${repository()}`;
}

export function npmScope() {
  const scope = process.env.NPM_SCOPE || DEFAULT_NPM_SCOPE;
  if (!/^@[a-z0-9][a-z0-9-]*$/.test(scope)) {
    fail(`NPM_SCOPE must look like "@your-name" (lowercase letters, digits, dashes), got "${scope}"`);
  }
  return scope;
}

export function fail(message) {
  console.error(`error: ${message}`);
  process.exit(1);
}

export function log(message) {
  console.log(message);
}

// npm is a .cmd shim on Windows, which Node only spawns through a shell.
const NPM = process.platform === "win32" ? "npm.cmd" : "npm";
const NPM_SHELL = process.platform === "win32";

// Runs a command with inherited stdio and exits the script when it fails.
export function run(cmd, args, options = {}) {
  const result = spawnSync(cmd, args, { cwd: ROOT, stdio: "inherit", ...options });
  if (result.error) fail(result.error.message);
  if (result.status !== 0) {
    fail(`${cmd} ${args.join(" ")} exited with code ${result.status ?? `signal ${result.signal}`}`);
  }
  return result;
}

// Runs npm and returns { status, stdout, stderr }. Exits the script when the
// command fails, unless `allowFailure` is set.
export function npm(args, { allowFailure = false, cwd = ROOT } = {}) {
  const quoted = NPM_SHELL ? args.map((a) => (/\s/.test(a) ? `"${a}"` : a)) : args;
  const result = spawnSync(NPM, quoted, {
    cwd,
    encoding: "utf8",
    shell: NPM_SHELL,
    stdio: ["ignore", "pipe", "pipe"],
  });
  if (result.error) fail(result.error.message);
  if (result.status !== 0 && !allowFailure) {
    fail(`npm ${args.join(" ")} exited with code ${result.status}:\n${result.stdout}${result.stderr}`);
  }
  return { status: result.status, stdout: result.stdout, stderr: result.stderr };
}

export function readText(file) {
  return readFileSync(file, "utf8");
}

export function writeText(file, text) {
  mkdirSync(path.dirname(file), { recursive: true });
  writeFileSync(file, text);
}

export function readJson(file) {
  return JSON.parse(readText(file));
}

export function writeJson(file, data) {
  writeText(file, `${JSON.stringify(data, null, 2)}\n`);
}

// Copies a file; a directory target means "into that directory".
export function copy(source, target) {
  const dest = exists(target) && statSync(target).isDirectory() ? path.join(target, path.basename(source)) : target;
  mkdirSync(path.dirname(dest), { recursive: true });
  copyFileSync(source, dest);
}

export function exists(file) {
  try {
    accessSync(file);
    return true;
  } catch {
    return false;
  }
}

export function sha256(file) {
  return createHash("sha256").update(readFileSync(file)).digest("hex");
}

// Renders a template file, refusing to pass unresolved placeholders through.
export function render(file, values) {
  const original = readText(file);
  const text = Object.entries(values).reduce(
    (acc, [key, value]) => acc.replaceAll(`__${key}__`, value),
    original,
  );
  const leftover = text.match(/__[A-Z0-9_]+__/);
  if (leftover) fail(`${path.relative(ROOT, file)}: unresolved placeholder ${leftover[0]}`);
  return text;
}
