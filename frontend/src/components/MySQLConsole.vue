<script setup lang="ts">
import { computed, ref } from "vue";
import AppButton from "./ui/AppButton.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppIcon from "./ui/AppIcon.vue";
import AppSelect, { type SelectOption } from "./ui/AppSelect.vue";
import AppTable, { type TableColumn } from "./ui/AppTable.vue";
import AppMenu from "./ui/AppMenu.vue";
import EmptyState from "./ui/EmptyState.vue";
import CodeSqlEditor from "./CodeSqlEditor.vue";
import { useAnchoredMenu, type MenuItem } from "../lib/menu";
import { copyText } from "../lib/clipboard";
import { confirm, toast } from "../lib/feedback";
import { errMsg } from "../lib/state";
import { findDangerousSQLWarning, formatSQL, tableSelectSQL, quoteMySQLIdentifier } from "../lib/sqlTools";
import * as MySQL from "../../bindings/github.com/brein/awstool/internal/mysqlsvc/service";
import type { Cell, SQLResult, StatementResult } from "../../bindings/github.com/brein/awstool/internal/mysqlsvc/models";

const HISTORY_LIMIT = 40;

const props = defineProps<{
  connName: string;
  database: string;
  schema?: Record<string, string[]>;
  defaultTable?: string;
  isAurora?: boolean;
  readOnly?: boolean;
}>();

const emit = defineEmits<{
  (e: "mutated"): void;
}>();

const editorRef = ref<InstanceType<typeof CodeSqlEditor> | null>(null);
const fileInputRef = ref<HTMLInputElement | null>(null);
const sqlText = ref(props.defaultTable ? tableSelectSQL(props.defaultTable) : "");
const maxRows = ref("500");
const running = ref(false);
const errorText = ref("");
const result = ref<SQLResult | null>(null);
const activeStmtIdx = ref(0);

const LIMIT_OPTIONS: SelectOption[] = [
  { label: "最多 100 行", value: "100" },
  { label: "最多 500 行", value: "500" },
  { label: "最多 1000 行", value: "1000" },
  { label: "最多 5000 行", value: "5000" },
];

const isMac = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);
const runMod = isMac ? "⌘Enter" : "Ctrl+Enter";
const runAllMod = isMac ? "⇧⌘Enter" : "Ctrl+Shift+Enter";

function historyKey(conn: string) {
  return `anyclient.mysql.sqlHistory.${conn}`;
}

function loadHistory(conn: string): string[] {
  if (!conn) return [];
  try {
    const raw = localStorage.getItem(historyKey(conn));
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((x): x is string => typeof x === "string") : [];
  } catch {
    return [];
  }
}

function saveHistory(conn: string, list: string[]) {
  if (!conn) return;
  try {
    localStorage.setItem(historyKey(conn), JSON.stringify(list.slice(0, HISTORY_LIMIT)));
  } catch {
    // Ignore storage quota errors.
  }
}

const history = ref<string[]>(loadHistory(props.connName));

const quickSnippets = computed(() => {
  const table = props.defaultTable || "table_name";
  const tbl = quoteMySQLIdentifier(table);
  const list = [
    { label: "sel · 查询", sql: tableSelectSQL(table), autoRun: !!props.defaultTable },
    { label: "joi · 联表", sql: `SELECT a.*, b.*\nFROM ${tbl} a\nINNER JOIN other_table b ON a.id = b.ref_id\nLIMIT 100;`, autoRun: false },
    { label: "SHOW TABLES", sql: "SHOW TABLES;", autoRun: true },
    { label: "PROCESSLIST", sql: "SHOW PROCESSLIST;", autoRun: true },
  ];
  if (props.isAurora) {
    list.push({
      label: "Aurora 节点拓扑",
      sql: "SELECT SERVER_ID, SESSION_ID, REPLICA_LAG_IN_MILLISECONDS, CPU\nFROM INFORMATION_SCHEMA.REPLICA_HOST_STATUS;",
      autoRun: true,
    });
  }
  return list;
});

const statements = computed<StatementResult[]>(() => result.value?.statements ?? []);
const currentStmt = computed<StatementResult | null>(() => statements.value[activeStmtIdx.value] ?? null);

interface IndexedRow {
  __idx: number;
  cells: Cell[];
}

const tableColumns = computed<TableColumn<IndexedRow>[]>(() => {
  const cols = currentStmt.value?.columns ?? [];
  return cols.map((c, idx) => ({
    key: `c_${idx}`,
    title: c.name,
    sortable: true,
    mono: true,
    minWidth: "100px",
    sortValue: (row) => {
      const cell = row.cells[idx];
      if (!cell || cell.isNull) return "";
      const n = Number(cell.value);
      return cell.value !== "" && Number.isFinite(n) ? n : cell.value;
    },
  }));
});

const tableRows = computed<IndexedRow[]>(() => {
  const rows = currentStmt.value?.rows ?? [];
  return rows.map((r, idx) => ({ __idx: idx, cells: r ?? [] }));
});

async function executeQuery(query: string) {
  if (!props.connName || running.value) return;
  const trimmed = query.trim();
  if (!trimmed) {
    errorText.value = "请输入要执行的 SQL 语句";
    editorRef.value?.focus();
    return;
  }

  const warning = findDangerousSQLWarning(trimmed);
  if (warning) {
    const ok = await confirm({
      title: "高风险 SQL 安全提示",
      message: warning,
      confirmText: "确认执行",
      destructive: true,
    });
    if (!ok) return;
  }

  errorText.value = "";
  running.value = true;
  try {
    const res = await MySQL.ExecSQL(props.connName, props.database, trimmed, Number(maxRows.value) || 500);
    result.value = res;
    activeStmtIdx.value = Math.max(0, (res.statements?.length ?? 1) - 1);
    const nextHist = [trimmed, ...history.value.filter((q) => q !== trimmed)].slice(0, HISTORY_LIMIT);
    history.value = nextHist;
    saveHistory(props.connName, nextHist);
    if (res.mutated) {
      emit("mutated");
    }
  } catch (e) {
    errorText.value = errMsg(e);
    result.value = null;
  } finally {
    running.value = false;
  }
}

function runCurrent() {
  const stmt = editorRef.value?.getSelectedOrCurrentStatement() ?? sqlText.value;
  void executeQuery(stmt);
}

function runAll() {
  const all = editorRef.value?.getAllText() ?? sqlText.value;
  void executeQuery(all);
}

function runExplain() {
  const stmt = (editorRef.value?.getSelectedOrCurrentStatement() ?? sqlText.value).trim();
  if (!stmt) {
    errorText.value = "请先输入或选中一条 SELECT 查询";
    return;
  }
  const clean = stmt.replace(/^EXPLAIN\s+/i, "");
  void executeQuery(`EXPLAIN ${clean}`);
}

function formatEditorSQL() {
  if (!sqlText.value.trim()) return;
  sqlText.value = formatSQL(sqlText.value);
}

function triggerImportFile() {
  fileInputRef.value?.click();
}

async function onImportFileChange(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file) return;
  try {
    const content = await file.text();
    sqlText.value = content;
    toast(`已载入 ${file.name}，按 ${runAllMod} 执行全部`);
    editorRef.value?.focus();
  } catch (err) {
    toast(errMsg(err), "error");
  }
}

function setSQL(text: string, autoRun = false) {
  if (text !== sqlText.value) {
    result.value = null;
    activeStmtIdx.value = 0;
  }
  sqlText.value = text;
  errorText.value = "";
  if (autoRun) {
    void executeQuery(text);
  } else {
    editorRef.value?.focus();
  }
}

function clearAll() {
  sqlText.value = "";
  result.value = null;
  errorText.value = "";
  editorRef.value?.focus();
}

function copyResultJSON() {
  const stmt = currentStmt.value;
  if (!stmt || !stmt.isQuery) return;
  const cols = stmt.columns ?? [];
  const rows = (stmt.rows ?? []).map((cells) => {
    const obj: Record<string, string | null> = {};
    cols.forEach((c, idx) => {
      const cell = cells?.[idx];
      obj[c.name] = !cell || cell.isNull ? null : cell.value;
    });
    return obj;
  });
  void copyText(JSON.stringify(rows, null, 2), "查询结果 JSON");
}

function csvCell(v: string): string {
  if (/[",\n\r]/.test(v)) return `"${v.replace(/"/g, '""')}"`;
  return v;
}

function copyResultCSV() {
  const stmt = currentStmt.value;
  if (!stmt || !stmt.isQuery) return;
  const cols = stmt.columns ?? [];
  const lines = [cols.map((c) => csvCell(c.name)).join(",")];
  for (const cells of stmt.rows ?? []) {
    lines.push(
      cols
        .map((_, idx) => {
          const cell = cells?.[idx];
          return !cell || cell.isNull ? "" : csvCell(cell.value);
        })
        .join(",")
    );
  }
  void copyText(lines.join("\n"), "查询结果 CSV");
}

const { open: histOpen, anchor: histAnchor, toggle: toggleHist } = useAnchoredMenu();
const historyItems = computed<MenuItem[]>(() =>
  history.value.length === 0
    ? [{ id: "__empty", label: "暂无查询历史", info: true }]
    : history.value.slice(0, 15).map((q) => ({
        label: q.replace(/\s+/g, " ").slice(0, 64),
        onSelect: () => setSQL(q, false),
      }))
);

defineExpose({ setSQL });
</script>

<template>
  <section class="sql-console" aria-label="SQL 查询编辑器">
    <div class="sql-toolbar">
      <AppButton variant="primary" size="sm" icon="play" :loading="running" @click="runCurrent">
        执行当前 ({{ runMod }})
      </AppButton>
      <AppButton variant="ghost" size="sm" :disabled="running" @click="runAll" :title="`执行编辑器中全部语句 (${runAllMod})`">
        全部执行
      </AppButton>
      <AppButton variant="ghost" size="sm" :disabled="running" @click="runExplain" title="查看当前语句的执行计划 (EXPLAIN)">
        EXPLAIN
      </AppButton>
      <span v-if="database" class="badge badge--mono">{{ database }}</span>
      <span v-if="readOnly" class="badge badge--warn">
        <AppIcon name="lock" :size="12" />
        <span>只读</span>
      </span>

      <div class="sql-toolbar__right">
        <AppButton variant="ghost" size="sm" icon="code" @click="formatEditorSQL">格式化</AppButton>
        <AppButton variant="ghost" size="sm" icon="upload" @click="triggerImportFile">导入 SQL</AppButton>
        <input ref="fileInputRef" type="file" accept=".sql,.txt" class="visually-hidden" @change="onImportFileChange" />
        <AppSelect v-model="maxRows" :options="LIMIT_OPTIONS" size="sm" label="结果最大行数" class="sql-limit" />
        <AppButton variant="ghost" size="sm" icon="clock" @click="toggleHist($event)">历史</AppButton>
        <AppIconButton icon="eraser" label="清空编辑器" size="sm" @click="clearAll" />
      </div>
    </div>

    <div class="sql-editor-wrap">
      <CodeSqlEditor
        ref="editorRef"
        v-model="sqlText"
        :schema="schema"
        :default-table="defaultTable"
        @run="runCurrent"
        @run-all="runAll"
      />
    </div>

    <div class="sql-snippets" role="group" aria-label="常用 SQL 片段">
      <button
        v-for="s in quickSnippets"
        :key="s.label"
        type="button"
        class="snippet-chip mono"
        :disabled="running"
        @click="setSQL(s.sql, s.autoRun)"
      >
        {{ s.label }}
      </button>
    </div>

    <div v-if="errorText" class="error-banner" role="alert">
      <AppIcon name="alert" :size="15" />
      <span>{{ errorText }}</span>
    </div>

    <div v-if="result && currentStmt" class="sql-result">
      <div class="sql-result__bar">
        <div v-if="statements.length > 1" class="sql-result__tabs" role="tablist" aria-label="语句结果">
          <button
            v-for="(st, idx) in statements"
            :key="idx"
            type="button"
            role="tab"
            class="stmt-pill"
            :aria-selected="idx === activeStmtIdx"
            @click="activeStmtIdx = idx"
          >
            #{{ idx + 1 }} {{ st.isQuery ? `${st.rows?.length ?? 0} 行` : `影响 ${st.rowsAffected}` }}
          </button>
        </div>

        <span class="sql-result__meta mono">
          <template v-if="currentStmt.isQuery">
            {{ currentStmt.rows?.length ?? 0 }} 行<template v-if="currentStmt.truncated">（已截断）</template>
          </template>
          <template v-else>
            影响 {{ currentStmt.rowsAffected }} 行<template v-if="currentStmt.lastInsertId"> · ID {{ currentStmt.lastInsertId }}</template>
          </template>
          · {{ currentStmt.elapsedMs }} ms
        </span>

        <div v-if="currentStmt.isQuery && (currentStmt.rows?.length ?? 0) > 0" class="sql-result__actions">
          <AppButton variant="ghost" size="sm" icon="copy" @click="copyResultJSON">JSON</AppButton>
          <AppButton variant="ghost" size="sm" icon="copy" @click="copyResultCSV">CSV</AppButton>
        </div>
      </div>

      <AppTable
        v-if="currentStmt.isQuery"
        class="sql-result__table"
        :columns="tableColumns"
        :rows="tableRows"
        :row-key="(r: IndexedRow) => String(r.__idx)"
        :loading="running"
        label="SQL 查询结果"
      >
        <template v-for="(col, idx) in currentStmt.columns ?? []" :key="idx" #[`cell-c_${idx}`]="{ row }">
          <span v-if="!row.cells[idx] || row.cells[idx].isNull" class="cell-null">NULL</span>
          <span v-else-if="row.cells[idx].isBinary" class="cell-bin mono" :title="row.cells[idx].value">{{ row.cells[idx].value }}</span>
          <span v-else :title="row.cells[idx].value">{{ row.cells[idx].value }}</span>
        </template>
        <template #empty>
          <EmptyState icon="grid" title="查询返回 0 行" compact />
        </template>
      </AppTable>

      <div v-else class="success-banner" role="status">
        <AppIcon name="checkCircle" :size="15" />
        <span>
          执行成功 · 影响 {{ currentStmt.rowsAffected }} 行
          <template v-if="currentStmt.lastInsertId"> · Last Insert ID: {{ currentStmt.lastInsertId }}</template>
          · {{ currentStmt.elapsedMs }} ms
        </span>
      </div>
    </div>

    <div v-else-if="!errorText" class="sql-result__empty">
      <EmptyState
        icon="terminal"
        title="SQL 查询工作台"
        description="支持全库表列自动补全、光标单条执行、EXPLAIN 执行计划、SQL 格式化与无 WHERE 安全确认"
        compact
      />
    </div>

    <AppMenu v-model:open="histOpen" :anchor="histAnchor" :items="historyItems" />
  </section>
</template>

<style scoped>
.sql-console {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  min-width: 0;
  gap: var(--s3);
}

.sql-toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s2);
  flex: none;
}

.sql-toolbar__right {
  display: inline-flex;
  align-items: center;
  gap: var(--s2);
  margin-inline-start: auto;
}

.sql-limit {
  width: 124px;
}

.sql-editor-wrap {
  flex: none;
  height: 176px;
  min-height: 110px;
  max-height: 45vh;
  resize: vertical;
  overflow: hidden;
  border: 1px solid var(--border-control);
  border-radius: var(--r-md);
  background: var(--bg-field);
  transition: border-color var(--dur-fast) var(--ease), box-shadow var(--dur-fast) var(--ease);
}

.sql-editor-wrap:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.sql-snippets {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s2);
  flex: none;
}

.snippet-chip {
  min-block-size: 26px;
  padding: 2px var(--s2);
  border-radius: var(--r-sm);
  border: 1px solid var(--border-subtle);
  background: var(--bg-subtle);
  font-size: var(--fs-xs);
  color: var(--text-2);
  transition:
    background-color var(--dur-fast) var(--ease),
    border-color var(--dur-fast) var(--ease),
    color var(--dur-fast) var(--ease);
}

.snippet-chip:hover:not(:disabled) {
  background: var(--bg-hover);
  border-color: var(--border);
  color: var(--text);
}

.sql-result {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  gap: var(--s2);
}

.sql-result__bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s2);
  flex: none;
}

.sql-result__tabs {
  display: inline-flex;
  align-items: center;
  gap: var(--s1);
}

.stmt-pill {
  min-block-size: 24px;
  padding: 0 var(--s2);
  border-radius: var(--r-sm);
  border: 1px solid var(--border-subtle);
  background: var(--bg-subtle);
  color: var(--text-2);
  font-size: var(--fs-xs);
  font-variant-numeric: tabular-nums;
}

.stmt-pill[aria-selected="true"] {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--accent);
  font-weight: 600;
}

.sql-result__meta {
  font-size: var(--fs-xs);
  color: var(--text-2);
  font-variant-numeric: tabular-nums;
}

.sql-result__actions {
  display: inline-flex;
  align-items: center;
  gap: var(--s1);
  margin-inline-start: auto;
}

.sql-result__table {
  flex: 1;
  min-height: 0;
}

.sql-result__empty {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 0;
}

.cell-null {
  font-style: italic;
  font-size: var(--fs-xs);
  color: var(--text-3);
}

.cell-bin {
  font-size: var(--fs-xs);
  color: var(--badge-hash-fg);
}

.badge--warn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  background: var(--warning-soft);
  color: var(--warning);
}
</style>
