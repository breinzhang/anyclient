// Display formatting shared by the views. Projections only — nothing here
// changes what is sent to a service.

/** Human readable byte size. */
export function humanSize(n: number): string {
  if (!n) return "0 B";
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

/** Compact local timestamp (unix ms): 2026/11/28 21:27. */
export function humanTime(ms: number): string {
  if (!ms) return "";
  return new Date(ms).toLocaleString(undefined, {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

/**
 * Redis TTL in seconds. -1 = no expiry, 0 = expired, < -1 = key missing.
 * Shows exact second countdowns under 24 hours so live ticks remain visible.
 */
export function fmtTTL(ttl: number): string {
  if (ttl === -1) return "∞";
  if (ttl === 0) return "已过期";
  if (ttl < 0) return "";
  if (ttl < 60) return `${ttl}s`;
  if (ttl < 3600) {
    const m = Math.floor(ttl / 60);
    const s = ttl % 60;
    return `${m}m${String(s).padStart(2, "0")}s`;
  }
  if (ttl < 86400) {
    const h = Math.floor(ttl / 3600);
    const m = Math.floor((ttl % 3600) / 60);
    const s = ttl % 60;
    return `${h}h${String(m).padStart(2, "0")}m${String(s).padStart(2, "0")}s`;
  }
  const d = Math.floor(ttl / 86400);
  const h = Math.floor((ttl % 86400) / 3600);
  return h > 0 ? `${d}d${h}h` : `${d}d`;
}
