import test from "node:test";
import assert from "node:assert/strict";
import { buildS3PathSegments, normalizeS3FolderName, s3DisplayName, splitS3Prefix } from "../src/lib/s3path.ts";

test("empty prefix produces empty parts and root breadcrumb", () => {
  assert.deepEqual(splitS3Prefix(""), []);
  assert.deepEqual(buildS3PathSegments("my-bucket", []), [
    { name: "my-bucket", level: 0, prefix: "" },
  ]);
});

test("sequential enterPrefix across 5 nested levels never duplicates parent segments", () => {
  const levels = [
    "level1/",
    "level1/level2/",
    "level1/level2/level3/",
    "level1/level2/level3/level4/",
    "level1/level2/level3/level4/level5/",
  ];

  let parts = [];
  for (let i = 0; i < levels.length; i++) {
    parts = splitS3Prefix(levels[i]);
    assert.equal(parts.length, i + 1);
    assert.equal(parts.join(""), levels[i]);
    const segs = buildS3PathSegments("s3-nested-test", parts);
    assert.deepEqual(
      segs.map((s) => s.name),
      ["s3-nested-test", "level1", "level2", "level3", "level4", "level5"].slice(0, i + 2)
    );
    assert.equal(segs[segs.length - 1].prefix, levels[i]);
  }
});

test("jumping directly to deep prefix after filtering splits all segments", () => {
  const parts = splitS3Prefix("l1/l2/l3/");
  assert.deepEqual(parts, ["l1/", "l2/", "l3/"]);
  const segs = buildS3PathSegments("demo-bucket", parts);
  assert.deepEqual(segs, [
    { name: "demo-bucket", level: 0, prefix: "" },
    { name: "l1", level: 1, prefix: "l1/" },
    { name: "l2", level: 2, prefix: "l1/l2/" },
    { name: "l3", level: 3, prefix: "l1/l2/l3/" },
  ]);
});

test("breadcrumb gotoLevel slices parts and restores exact prefix", () => {
  const parts = splitS3Prefix("a/b/c/d/");
  assert.equal(parts.slice(0, 0).join(""), "");
  assert.equal(parts.slice(0, 1).join(""), "a/");
  assert.equal(parts.slice(0, 2).join(""), "a/b/");
  assert.equal(parts.slice(0, 3).join(""), "a/b/c/");
});

test("s3DisplayName strips matching prefix and preserves non-matching keys", () => {
  assert.equal(s3DisplayName("a/b/c/file.txt", "a/b/c/"), "file.txt");
  assert.equal(s3DisplayName("a/b/c/sub/", "a/b/c/"), "sub/");
  assert.equal(s3DisplayName("other/file.txt", "a/b/c/"), "other/file.txt");
  assert.equal(s3DisplayName("root.txt", ""), "root.txt");
});

test("special characters, leading slashes, and consecutive slashes round-trip cleanly", () => {
  const cases = [
    { input: "中文 目录/子 目录/文件/", names: ["中文 目录", "子 目录", "文件"] },
    { input: "/leading/sub/", names: ["/", "leading", "sub"] },
    { input: "a//b/", names: ["a", "/", "b"] },
  ];
  for (const c of cases) {
    const parts = splitS3Prefix(c.input);
    assert.equal(parts.join(""), c.input);
    const segs = buildS3PathSegments("bkt", parts);
    assert.deepEqual(
      segs.slice(1).map((s) => s.name),
      c.names
    );
  }
});

test("normalizeS3FolderName handles valid single, nested, and invalid folder inputs", () => {
  assert.deepEqual(normalizeS3FolderName("  logs  "), { normalized: "logs", error: "" });
  assert.deepEqual(normalizeS3FolderName("/2026/12/"), { normalized: "2026/12", error: "" });
  assert.deepEqual(normalizeS3FolderName("\\win\\sub\\"), { normalized: "win/sub", error: "" });

  for (const bad of ["", "   ", "///", "a//b", ".", "..", "a/../b", "a/./b"]) {
    const res = normalizeS3FolderName(bad);
    assert.equal(res.normalized, "");
    assert.notEqual(res.error, "");
  }
});
