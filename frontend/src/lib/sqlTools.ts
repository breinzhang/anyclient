/**
 * Pure client-side SQL utilities inspired by cweijan/vscode-database-client:
 * cursor statement extraction, SQL formatting, unsafe DML guard, and mock rule inference.
 */

export function extractStatementAtOffset(sql: string, offset: number): string {
  const ranges: { start: number; end: number; text: string }[] = [];
  let start = 0;
  let inSingle = false;
  let inDouble = false;
  let inBacktick = false;
  let inLineComment = false;
  let inBlockComment = false;

  for (let i = 0; i < sql.length; i++) {
    const ch = sql[i];
    const next = sql[i + 1] ?? "";

    if (inLineComment) {
      if (ch === "\n") inLineComment = false;
      continue;
    }
    if (inBlockComment) {
      if (ch === "*" && next === "/") {
        inBlockComment = false;
        i++;
      }
      continue;
    }
    if (inSingle) {
      if (ch === "\\") i++;
      else if (ch === "'" && next === "'") i++;
      else if (ch === "'") inSingle = false;
      continue;
    }
    if (inDouble) {
      if (ch === "\\") i++;
      else if (ch === '"' && next === '"') i++;
      else if (ch === '"') inDouble = false;
      continue;
    }
    if (inBacktick) {
      if (ch === "`" && next === "`") i++;
      else if (ch === "`") inBacktick = false;
      continue;
    }

    if (ch === "-" && next === "-" && (i + 2 >= sql.length || /\s/.test(sql[i + 2]))) {
      inLineComment = true;
      i++;
      continue;
    }
    if (ch === "#") {
      inLineComment = true;
      continue;
    }
    if (ch === "/" && next === "*") {
      inBlockComment = true;
      i++;
      continue;
    }
    if (ch === "'") inSingle = true;
    else if (ch === '"') inDouble = true;
    else if (ch === "`") inBacktick = true;
    else if (ch === ";") {
      const text = sql.slice(start, i).trim();
      if (text) ranges.push({ start, end: i + 1, text });
      start = i + 1;
    }
  }
  const tail = sql.slice(start).trim();
  if (tail) ranges.push({ start, end: sql.length, text: tail });

  if (ranges.length === 0) return sql.trim();
  const hit = ranges.find((r) => offset >= r.start && offset <= r.end);
  return hit ? hit.text : ranges[ranges.length - 1].text;
}

const MAJOR_CLAUSES = [
  "LEFT OUTER JOIN",
  "RIGHT OUTER JOIN",
  "INNER JOIN",
  "LEFT JOIN",
  "RIGHT JOIN",
  "CROSS JOIN",
  "UNION ALL",
  "ORDER BY",
  "GROUP BY",
  "INSERT INTO",
  "DELETE FROM",
  "SELECT",
  "FROM",
  "WHERE",
  "HAVING",
  "LIMIT",
  "OFFSET",
  "VALUES",
  "UPDATE",
  "SET",
  "UNION",
  "JOIN",
  "ON",
  "AND",
  "OR",
];

export function formatSQL(input: string): string {
  const trimmed = input.trim();
  if (!trimmed) return "";

  // Tokenize preserving quoted strings and comments verbatim.
  const tokens: { raw: string; isCode: boolean }[] = [];
  let i = 0;
  while (i < trimmed.length) {
    const ch = trimmed[i];
    const next = trimmed[i + 1] ?? "";

    if (ch === "'" || ch === '"' || ch === "`") {
      const quote = ch;
      let j = i + 1;
      while (j < trimmed.length) {
        if (trimmed[j] === "\\" && quote !== "`") {
          j += 2;
          continue;
        }
        if (trimmed[j] === quote) {
          if (trimmed[j + 1] === quote) {
            j += 2;
            continue;
          }
          j++;
          break;
        }
        j++;
      }
      tokens.push({ raw: trimmed.slice(i, j), isCode: false });
      i = j;
      continue;
    }

    if ((ch === "-" && next === "-") || ch === "#") {
      const nl = trimmed.indexOf("\n", i);
      const end = nl >= 0 ? nl + 1 : trimmed.length;
      tokens.push({ raw: trimmed.slice(i, end), isCode: false });
      i = end;
      continue;
    }

    if (ch === "/" && next === "*") {
      const end = trimmed.indexOf("*/", i + 2);
      const stop = end >= 0 ? end + 2 : trimmed.length;
      tokens.push({ raw: trimmed.slice(i, stop), isCode: false });
      i = stop;
      continue;
    }

    let j = i;
    while (
      j < trimmed.length &&
      trimmed[j] !== "'" &&
      trimmed[j] !== '"' &&
      trimmed[j] !== "`" &&
      trimmed[j] !== "#" &&
      !(trimmed[j] === "-" && trimmed[j + 1] === "-") &&
      !(trimmed[j] === "/" && trimmed[j + 1] === "*")
    ) {
      j++;
    }
    tokens.push({ raw: trimmed.slice(i, j), isCode: true });
    i = j;
  }

  const clausePattern = new RegExp(`\\b(${MAJOR_CLAUSES.map((c) => c.replace(/\s+/g, "\\s+")).join("|")})\\b`, "gi");

  const rebuilt = tokens
    .map((t) => {
      if (!t.isCode) return t.raw;
      let s = t.raw.replace(/[ \t\r\n]+/g, " ");
      s = s.replace(/\s*,\s*/g, ", ");
      s = s.replace(/\s*;\s*/g, ";\n\n");
      s = s.replace(clausePattern, (m) => {
        const up = m.replace(/\s+/g, " ").toUpperCase();
        if (up === "AND" || up === "OR") return `\n  ${up}`;
        if (up === "ON") return `\n  ${up}`;
        if (up === "SELECT" || up === "INSERT INTO" || up === "UPDATE" || up === "DELETE FROM") return up;
        return `\n${up}`;
      });
      return s;
    })
    .join("");

  return rebuilt
    .split("\n")
    .map((line) => line.trimEnd())
    .join("\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim();
}

function stripSQLNoise(sql: string): string {
  return sql
    .replace(/'(?:\\.|''|[^'])*'/g, "''")
    .replace(/"(?:\\.|""|[^"])*"/g, '""')
    .replace(/--[^\n]*/g, " ")
    .replace(/#[^\n]*/g, " ")
    .replace(/\/\*[\s\S]*?\*\//g, " ");
}

/**
 * Returns a Chinese warning message when a statement executes UPDATE/DELETE
 * without WHERE, TRUNCATE, or DROP DATABASE/TABLE.
 */
export function findDangerousSQLWarning(sql: string): string | null {
  const cleaned = stripSQLNoise(sql);
  const parts = cleaned
    .split(";")
    .map((s) => s.trim())
    .filter(Boolean);

  for (const stmt of parts) {
    const up = stmt.toUpperCase();
    if (/^DROP\s+(DATABASE|SCHEMA|TABLE)\b/.test(up)) {
      return "检测到 DROP 语句，将永久删除数据库或数据表结构及数据。确认继续执行？";
    }
    if (/^TRUNCATE\b/.test(up)) {
      return "检测到 TRUNCATE 语句，将清空整张表数据且无法回滚。确认继续执行？";
    }
    if (/^DELETE\s+FROM\b/.test(up) && !/\bWHERE\b/.test(up)) {
      return "检测到未包含 WHERE 条件的 DELETE 语句，将删除表中全部记录。确认继续执行？";
    }
    if (/^UPDATE\b/.test(up) && !/\bWHERE\b/.test(up)) {
      return "检测到未包含 WHERE 条件的 UPDATE 语句，将修改表中全部记录。确认继续执行？";
    }
  }
  return null;
}

export function inferMockKind(colName: string, columnType: string, extra?: string): { kind: string; values: string } {
  if ((extra ?? "").toLowerCase().includes("auto_increment")) {
    return { kind: "skip", values: "" };
  }
  const typeLower = columnType.toLowerCase();
  const nameLower = colName.toLowerCase();

  if (typeLower.startsWith("enum(")) {
    const inner = columnType.slice(columnType.indexOf("(") + 1, columnType.lastIndexOf(")"));
    const vals = inner
      .split(",")
      .map((s) => s.trim().replace(/^'|'$/g, ""))
      .filter(Boolean)
      .join(", ");
    return { kind: "enum", values: vals };
  }
  if (typeLower.includes("tinyint(1)") || typeLower === "bool" || typeLower === "boolean") {
    return { kind: "bool", values: "" };
  }
  if (typeLower.includes("decimal") || typeLower.includes("float") || typeLower.includes("double") || typeLower.includes("numeric")) {
    return { kind: "decimal", values: "" };
  }
  if (typeLower.includes("int")) {
    return { kind: "int", values: "" };
  }
  if (typeLower === "date") {
    return { kind: "date", values: "" };
  }
  if (typeLower.includes("datetime") || typeLower.includes("timestamp")) {
    return { kind: "datetime", values: "" };
  }
  if (nameLower.includes("uuid") || nameLower.includes("guid")) {
    return { kind: "uuid", values: "" };
  }
  if (nameLower.includes("email") || nameLower.includes("mail")) {
    return { kind: "email", values: "" };
  }
  if (nameLower.includes("phone") || nameLower.includes("mobile") || nameLower.includes("tel")) {
    return { kind: "phone", values: "" };
  }
  if (nameLower.includes("company") || nameLower.includes("org") || nameLower.includes("tenant")) {
    return { kind: "company", values: "" };
  }
  if (nameLower.includes("name") || nameLower.includes("author") || nameLower.includes("owner")) {
    return { kind: "name", values: "" };
  }
  if (nameLower.includes("status") || nameLower.includes("state")) {
    return { kind: "enum", values: "active, pending, completed" };
  }
  return { kind: "text", values: "" };
}

export function quoteMySQLIdentifier(name: string): string {
  return "`" + name.replaceAll("`", "``") + "`";
}

export function tableSelectSQL(table: string): string {
  return `SELECT *\nFROM ${quoteMySQLIdentifier(table)}\nLIMIT 100;`;
}
