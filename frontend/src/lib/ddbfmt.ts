// Client-side display helpers for DynamoDB JSON values. These are projections
// only — canonical conversion always happens in the Go itemedit service so the
// precision and type rules stay in one place.

export const DDB_TYPES = [
  "S",
  "N",
  "B",
  "BOOL",
  "NULL",
  "L",
  "M",
  "SS",
  "NS",
  "BS",
] as const;

export type DdbAttr = Record<string, unknown>;

export function attrType(attr: DdbAttr | null | undefined): string {
  if (!attr) return "";
  for (const k of Object.keys(attr)) return k;
  return "";
}

/** One-line display of an attribute value for table cells. */
export function attrDisplay(attr: DdbAttr | null | undefined, max = 60): string {
  if (!attr) return "";
  const t = attrType(attr);
  const v = attr[t];
  let s: string;
  switch (t) {
    case "S":
    case "N":
    case "B":
      s = String(v);
      break;
    case "BOOL":
      s = v === true ? "true" : "false";
      break;
    case "NULL":
      s = "NULL";
      break;
    case "SS":
    case "NS":
    case "BS":
      s = `[${(v as unknown[]).map((x) => String(x)).join(", ")}]`;
      break;
    case "L":
      s = `[${(v as DdbAttr[]).map((x) => attrDisplay(x)).join(", ")}]`;
      break;
    case "M":
      s = `{${Object.entries(v as Record<string, DdbAttr>)
        .map(([k, x]) => `${k}: ${attrDisplay(x)}`)
        .join(", ")}}`;
      break;
    default:
      s = JSON.stringify(v);
  }
  if (s.length > max) s = s.slice(0, max) + "…";
  return s;
}

/** The primary/sort key values of an item as "hash=val, range=val". */
export function keyDisplay(
  item: Record<string, DdbAttr>,
  hashKey: string,
  rangeKey?: string | null
): string {
  const parts: string[] = [];
  if (item[hashKey] !== undefined) parts.push(`${hashKey}=${attrDisplay(item[hashKey])}`);
  if (rangeKey && item[rangeKey] !== undefined)
    parts.push(`${rangeKey}=${attrDisplay(item[rangeKey])}`);
  return parts.join(", ");
}

/** Column names for the item table: key attrs first, then alphabetical. */
export function itemColumns(
  items: Record<string, DdbAttr>[],
  hashKey: string,
  rangeKey?: string | null
): string[] {
  const set = new Set<string>();
  for (const it of items) for (const k of Object.keys(it)) set.add(k);
  const names = [...set];
  names.sort((a, b) => a.localeCompare(b));
  const head = [hashKey, ...(rangeKey ? [rangeKey] : [])].filter((k) =>
    names.includes(k)
  );
  const rest = names.filter((k) => !head.includes(k));
  return [...head, ...rest];
}

/** Human readable byte size. */
export function humanSize(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

/** Human readable timestamp (unix ms). */
export function humanTime(ms: number): string {
  if (!ms) return "-";
  return new Date(ms).toLocaleString();
}
