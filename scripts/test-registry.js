#!/usr/bin/env node
// Minimal npm registry that serves the tarballs of a directory, for checking
// `npm install` of a distribution without touching npmjs.org. It answers what
// an install needs and nothing more: the packument of a package, its tarball.
//
//   node scripts/test-registry.js distribution/npm 4873
//   npm install -g --registry http://localhost:4873 @brein/localdevtool
"use strict";

const { execFileSync } = require("child_process");
const { createHash } = require("crypto");
const fs = require("fs");
const http = require("http");
const path = require("path");

const root = path.resolve(process.argv[2] || "distribution/npm");
const port = Number(process.argv[3] || 4873);

// package name -> version -> packument entry
const packages = new Map();
for (const file of fs.readdirSync(root).filter((name) => name.endsWith(".tgz")).sort()) {
  const tarball = fs.readFileSync(path.join(root, file));
  const manifest = JSON.parse(
    execFileSync("tar", ["-xOzf", path.join(root, file), "package/package.json"], { encoding: "utf8" }),
  );
  const versions = packages.get(manifest.name) || {};
  versions[manifest.version] = {
    ...manifest,
    dist: {
      tarball: `http://localhost:${port}/${manifest.name}/-/${file}`,
      shasum: createHash("sha1").update(tarball).digest("hex"),
      integrity: `sha512-${createHash("sha512").update(tarball).digest("base64")}`,
    },
  };
  packages.set(manifest.name, versions);
}

const server = http.createServer((req, res) => {
  const pathname = decodeURIComponent(new URL(req.url, "http://localhost").pathname);
  const tarball = /\/-\/([^/]+\.tgz)$/.exec(pathname);
  if (tarball) {
    const file = path.join(root, path.basename(tarball[1]));
    if (!fs.existsSync(file)) {
      res.writeHead(404).end();
      return;
    }
    res.writeHead(200, { "Content-Type": "application/octet-stream" });
    fs.createReadStream(file).pipe(res);
    return;
  }
  const versions = packages.get(pathname.replace(/^\/+/, ""));
  if (!versions) {
    res.writeHead(404, { "Content-Type": "application/json" });
    res.end(JSON.stringify({ error: "not found" }));
    return;
  }
  const latest = Object.keys(versions).at(-1);
  res.writeHead(200, { "Content-Type": "application/json" });
  res.end(JSON.stringify({ name: pathname.replace(/^\/+/, ""), "dist-tags": { latest }, versions }));
});

server.listen(port, "127.0.0.1", () => {
  console.log(`test registry on http://localhost:${port} serving ${root}`);
});
