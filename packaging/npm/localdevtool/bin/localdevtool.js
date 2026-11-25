#!/usr/bin/env node
// Launcher of the npm distribution. The main package carries only this file;
// the program itself comes from the optional platform package matching the
// current OS and CPU, checked against the SHA-256 shipped beside it.
//
//   macOS    payload/LocalDevTool.app.zip  unpacked to ~/Library/Caches/localdevtool/<version>, opened with `open`
//   Windows  payload/LocalDevTool.exe      started detached; the shell returns at once
//   Linux    payload/localdevtool          started in the foreground so start-up errors stay visible
//
// LOCALDEVTOOL_BIN=/path/to/binary bypasses the lookup (development builds).
"use strict";

const { spawn, spawnSync } = require("child_process");
const { createHash } = require("crypto");
const fs = require("fs");
const os = require("os");
const path = require("path");

const NAME = "localdevtool";
const APP_NAME = "LocalDevTool";
const pkg = require("../package.json");
// The platform packages share this package's scope, e.g. "@user/localdevtool-linux-x64".
const SCOPE = pkg.name.split("/")[0];
const SUPPORTED = Object.keys(pkg.optionalDependencies).map((name) => name.split("/")[1].replace(`${NAME}-`, ""));
const CACHE_DIR = path.join(os.homedir(), "Library", "Caches", NAME);

const platform = `${process.platform}-${process.arch}`;
const userArgs = process.argv.slice(2);

function fail(message) {
  console.error(`${NAME}: ${message}`);
  process.exit(1);
}

// Locates the payload for this platform and verifies it against payload.sha256.
// Returns { binary, name } for an executable payload or { zip } for the macOS bundle.
function resolvePayload() {
  if (process.env.LOCALDEVTOOL_BIN) return { binary: process.env.LOCALDEVTOOL_BIN, name: "LOCALDEVTOOL_BIN" };

  if (!SUPPORTED.includes(platform)) {
    fail(`unsupported platform ${platform} (supported: ${SUPPORTED.join(", ")})`);
  }
  const platformPackage = `${SCOPE}/${NAME}-${platform}`;
  let packageDir;
  try {
    packageDir = path.dirname(require.resolve(`${platformPackage}/package.json`, { paths: [__dirname] }));
  } catch {
    fail(
      `the platform package ${platformPackage} is not installed.\n` +
        "npm skips optional dependencies that fail to download or are disabled (--no-optional, --omit=optional).\n" +
        `Install it explicitly:  npm install -g ${platformPackage}@${pkg.version}`,
    );
  }

  const file = process.platform === "darwin" ? `${APP_NAME}.app.zip` : process.platform === "win32" ? `${APP_NAME}.exe` : NAME;
  const payload = path.join(packageDir, "payload", file);
  if (!fs.existsSync(payload)) {
    fail(`${platformPackage} is broken: ${path.posix.join("payload", file)} is missing. Reinstall it.`);
  }
  verifyChecksum(payload, path.join(packageDir, "payload.sha256"), platformPackage);
  return process.platform === "darwin" ? { zip: payload } : { binary: payload, name: platformPackage };
}

function verifyChecksum(file, manifest, platformPackage) {
  const expected = path.posix.join("payload", path.basename(file));
  const entry = fs
    .readFileSync(manifest, "utf8")
    .split("\n")
    .map((line) => line.trim().split(/\s+/))
    .find(([checksum, name]) => checksum && name === expected);
  if (!entry) fail(`${platformPackage} is broken: payload.sha256 has no entry for ${expected}.`);
  const actual = createHash("sha256").update(fs.readFileSync(file)).digest("hex");
  if (actual !== entry[0].toLowerCase()) {
    fail(`${path.basename(file)} does not match its SHA-256 checksum. Reinstall ${platformPackage}.`);
  }
}

// Unpacks the app bundle once per version and returns its path.
function unpackApp(zip) {
  const base = path.join(CACHE_DIR, pkg.version);
  const app = path.join(base, `${APP_NAME}.app`);
  const executable = path.join(app, "Contents", "MacOS", APP_NAME);
  if (fs.existsSync(executable)) return app;

  fs.mkdirSync(CACHE_DIR, { recursive: true });
  fs.rmSync(base, { recursive: true, force: true }); // only reached when base holds no working bundle
  const staging = fs.mkdtempSync(path.join(CACHE_DIR, ".unpack-"));
  try {
    const result = spawnSync("ditto", ["-x", "-k", zip, staging], { stdio: "inherit" });
    if (result.status !== 0 || !fs.existsSync(path.join(staging, `${APP_NAME}.app`))) {
      fail(`could not unpack ${path.basename(zip)} (ditto exited with code ${result.status})`);
    }
    // Atomic: concurrent first launches each unpack, and whichever renames last
    // fails here because base is no longer empty, then reuses the winner's bundle.
    fs.renameSync(staging, base);
  } catch (err) {
    if (!fs.existsSync(executable)) fail(`could not unpack ${APP_NAME}.app: ${err.message}`);
  }
  fs.rmSync(staging, { recursive: true, force: true });
  return app;
}

function openApp(app, args) {
  // `open` returns once the app is up and leaves it running on its own, so
  // closing the terminal does not take the window with it.
  const result = spawnSync("open", [app, ...(args.length > 0 ? ["--args", ...args] : [])], { stdio: "inherit" });
  if (result.status !== 0) fail(`could not open ${APP_NAME}.app (open exited with code ${result.status})`);
}

function startBinary(binary, args) {
  if (!fs.existsSync(binary)) fail(`no binary found at ${binary}`);
  if (process.platform === "win32") {
    const child = spawn(binary, args, { detached: true, stdio: "ignore" });
    child.on("error", (err) => fail(`could not start ${binary}: ${err.message}`));
    child.unref();
    return;
  }
  const child = spawn(binary, args, { stdio: "inherit" });
  child.on("error", (err) => fail(`could not start ${binary}: ${err.message}`));
  for (const signal of ["SIGINT", "SIGTERM"]) {
    process.on(signal, () => child.kill(signal));
  }
  child.on("exit", (code, signal) => {
    if (signal) process.kill(process.pid, signal);
    else process.exitCode = code === null ? 1 : code;
  });
}

function main() {
  const payload = resolvePayload();
  // `--version` doubles as a self-check: resolving the payload already verified
  // that the platform package is installed and intact.
  if (userArgs.length === 1 && (userArgs[0] === "--version" || userArgs[0] === "-v")) {
    console.log(`${NAME} ${pkg.version}`);
    if (payload.binary) console.log(`binary: ${payload.name}`);
    return;
  }
  if (payload.zip) openApp(unpackApp(payload.zip), userArgs);
  else startBinary(payload.binary, userArgs);
}

main();
