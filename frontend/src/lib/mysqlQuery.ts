import type { SortRule, TableRowsRequest } from "../../bindings/github.com/brein/awstool/internal/mysqlsvc/models";

export type Field = { name: string; dataType: string; columnType: string };
export type Condition = { column: string; op: string; values: string[] };
export type Group = { logic: string; children: (Group | Condition)[] };
export type Query = { filter: Group; sorts: SortRule[] };

export const operators = [
  "=", "!=", ">", ">=", "<", "<=", "LIKE", "NOT LIKE", "CONTAINS", "STARTS WITH", "ENDS WITH",
  "IN", "NOT IN", "BETWEEN", "NOT BETWEEN", "IS NULL", "IS NOT NULL",
].map(value => ({
  value,
  label: ({ CONTAINS: "包含", "STARTS WITH": "开头匹配", "ENDS WITH": "结尾匹配" } as Record<string, string>)[value] ?? value,
}));

export function blankCondition(): Condition {
  return { column: "", op: "=", values: [""] };
}

export function emptyQuery(): Query {
  return { filter: { logic: "AND", children: [] }, sorts: [] };
}

export function copyQuery(q: Query): Query {
  return JSON.parse(JSON.stringify(q));
}

export function request(q: Query, page: number, pageSize: number): TableRowsRequest {
  return { page, pageSize, filter: q.filter.children.length ? q.filter : undefined, sorts: q.sorts };
}

export function isList(op: string) {
  return op === "IN" || op === "NOT IN";
}

export function initialValues(op: string) {
  if (op.endsWith("NULL") || isList(op)) return [];
  return op.endsWith("BETWEEN") ? ["", ""] : [""];
}

export function fieldType(field: Field | undefined, op: string) {
  if (["LIKE", "NOT LIKE", "CONTAINS", "STARTS WITH", "ENDS WITH"].includes(op)) return "text";
  switch (field?.dataType.toLowerCase()) {
    case "date": return "date";
    case "datetime": case "timestamp": return "datetime-local";
    case "enum": return "enum";
    case "int": case "integer": case "tinyint": case "mediumint": case "smallint": case "bigint":
    case "decimal": case "float": case "double": return "number";
    default: return "text";
  }
}

export function enumOptions(field: Field | undefined) {
  return Array.from((field?.columnType ?? "").matchAll(/'((?:''|[^'])*)'/g), m => {
    const value = m[1].replaceAll("''", "'");
    return { label: value, value };
  });
}

export function validate(q: Query, fields: Field[]) {
  const columns = new Map(fields.map(f => [f.name, f]));
  function check(group: Group, depth: number) {
    if (depth > 16 || !["AND", "OR"].includes(group.logic)) throw Error("无效的条件组");
    if (depth && !group.children.length) throw Error("请为条件组添加条件或移除空组");
    for (const item of group.children) {
      if ("children" in item) {
        check(item, depth + 1);
        continue;
      }
      const field = columns.get(item.column);
      if (!field) throw Error(item.column ? `字段 ${item.column} 已不存在，请重新选择` : "请选择筛选列");
      const { op, values } = item;
      if (!operators.some(o => o.value === op)) throw Error("请选择比较符");
      if (isList(op)) {
        if (!values.length) throw Error("请至少输入一个集合值");
        continue;
      }
      if (values.length !== initialValues(op).length || values.some(v => v === "" && (fieldType(field, op) !== "text" || op.endsWith("BETWEEN")))) {
        throw Error(`请填写 ${item.column} 的筛选值`);
      }
    }
  }
  check(q.filter, 0);
  const used = new Set<string>();
  for (const sort of q.sorts) {
    if (!columns.has(sort.column) || used.has(sort.column) || !["ASC", "DESC"].includes(sort.direction)) {
      throw Error("请选择有效且不重复的排序列");
    }
    used.add(sort.column);
  }
}

export function removeConditions(group: Group, match: (c: Condition) => boolean) {
  group.children = group.children.filter(item => {
    if (!("children" in item)) return !match(item);
    removeConditions(item, match);
    return item.children.length > 0;
  });
}

export function summaries(group: Group) {
  const items: { label: string; prefix: string; suffix: string }[] = [];
  function visit(g: Group, prefix: string, suffix: string) {
    g.children.forEach((node, i) => {
      const before = i ? g.logic + " " : prefix;
      const after = i === g.children.length - 1 ? suffix : "";
      if ("children" in node) {
        visit(node, before + "(", ")" + after);
        return;
      }
      const op = operators.find(o => o.value === node.op)?.label;
      const values = node.values.map(v => v || "''").join(node.op.endsWith("BETWEEN") ? " AND " : ", ");
      items.push({ prefix: before, label: [node.column, op, values].join(" ").trim(), suffix: after });
    });
  }
  visit(group, "", "");
  return items;
}
