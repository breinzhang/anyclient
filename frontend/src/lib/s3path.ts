export interface S3PathSegment {
  name: string;
  level: number;
  prefix: string;
}

/**
 * Splits a full S3 prefix into path parts whose concatenation restores the
 * exact prefix for any depth (e.g. "a/b/c/" -> ["a/", "b/", "c/"]).
 */
export function splitS3Prefix(fullPrefix: string): string[] {
  if (!fullPrefix) return [];
  return fullPrefix.match(/[^/]*\/|[^/]+$/g) ?? [];
}

/**
 * Builds breadcrumb segments from a bucket name and parsed prefix parts.
 */
export function buildS3PathSegments(bucket: string, parts: string[]): S3PathSegment[] {
  const segments: S3PathSegment[] = [{ name: bucket, level: 0, prefix: "" }];
  let acc = "";
  for (let i = 0; i < parts.length; i++) {
    const part = parts[i];
    acc += part;
    const stripped = part.endsWith("/") ? part.slice(0, -1) : part;
    segments.push({
      name: stripped || "/",
      level: i + 1,
      prefix: acc,
    });
  }
  return segments;
}

/**
 * Returns the relative display name of an S3 key under currentPrefix.
 */
export function s3DisplayName(key: string, currentPrefix: string): string {
  if (currentPrefix && key.startsWith(currentPrefix)) {
    return key.slice(currentPrefix.length);
  }
  return key;
}

/**
 * Normalizes and validates an S3 folder name (supports nested segments like "logs/2026").
 */
export function normalizeS3FolderName(input: string): { normalized: string; error: string } {
  const clean = input.trim().replaceAll("\\", "/").replace(/^\/+|\/+$/g, "");
  if (!clean) {
    return { normalized: "", error: "请填写文件夹名称" };
  }
  const parts = clean.split("/");
  for (const seg of parts) {
    if (!seg || seg === "." || seg === "..") {
      return { normalized: "", error: "文件夹名称包含无效路径段" };
    }
  }
  return { normalized: parts.join("/"), error: "" };
}
