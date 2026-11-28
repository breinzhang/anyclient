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
 * Redis TTL in seconds. -1 = no expiry, -2 = key missing; values above a
 * minute are rounded down to the larger unit.
 */
export function fmtTTL(ttl: number): string {
  if (ttl === -1) return "∞";
  if (ttl < 0) return "";
  if (ttl >= 86400) return `${Math.floor(ttl / 86400)}d`;
  if (ttl >= 3600) return `${Math.floor(ttl / 3600)}h`;
  if (ttl >= 60) return `${Math.floor(ttl / 60)}m`;
  return `${ttl}s`;
}
