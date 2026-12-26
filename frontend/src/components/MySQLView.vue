<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from "vue";
import AppButton from "./ui/AppButton.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppInput from "./ui/AppInput.vue";
import AppNumberInput from "./ui/AppNumberInput.vue";
import AppCheckbox from "./ui/AppCheckbox.vue";
import AppSegmented from "./ui/AppSegmented.vue";
import AppSelect, { type SelectOption } from "./ui/AppSelect.vue";
import AppSwitch from "./ui/AppSwitch.vue";
import AppTable, { type TableColumn } from "./ui/AppTable.vue";
import AppModal from "./ui/AppModal.vue";
import AppField from "./ui/AppField.vue";
import AppMenu from "./ui/AppMenu.vue";
import AppIcon from "./ui/AppIcon.vue";
import EmptyState from "./ui/EmptyState.vue";
import TablePagination from "./ui/TablePagination.vue";
import MySQLConsole from "./MySQLConsole.vue";
import MySQLERDiagram from "./MySQLERDiagram.vue";
import { useAnchoredMenu, type MenuItem } from "../lib/menu";
import { useSplitWidth } from "../lib/useSplitWidth";
import { copyText } from "../lib/clipboard";
import { toast, confirm } from "../lib/feedback";
import { humanSize } from "../lib/format";
import { inferMockKind } from "../lib/sqlTools";
import { activeMySQLConn, errMsg, openConnModal, sidebarOpen } from "../lib/state";
import * as MySQL from "../../bindings/github.com/brein/awstool/internal/mysqlsvc/service";
import type {
  AuroraInstance,
  Cell,
  CellEdit,
  CellInput,
  ColumnBrief,
  ColumnInfo,
  DatabaseInfo,
  DatabaseObjects,
  ERDiagram,
  ExportResult,
  IndexInfo,
  MockColumnRule,
  ServerInfo,
  TableRowsResult,
  TableSchema,
  TableSummary,
} from "../../bindings/github.com/brein/awstool/internal/mysqlsvc/models";

const { width: listWidth, dragging: resizingList, onResizeStart, resetWidth } = useSplitWidth("mysql", 296);
const connName = computed(() => activeMySQLConn.value?.name ?? "");

// ------------------------------------------------------------- server / Aurora
const serverInfo = ref<ServerInfo | null>(null);
const switchingEndpoint = ref(false);

const isAurora = computed(() => !!(serverInfo.value?.isAurora || activeMySQLConn.value?.isAurora));
const isReadOnly = computed(() => !!(serverInfo.value?.readOnly || activeMySQLConn.value?.readOnly));

const summaryText = computed(() => {
  const info = serverInfo.value;
  if (!info) return "";
  const parts: string[] = [];
  if (info.auroraVersion) parts.push(`Aurora ${info.auroraVersion}`);
  else if (info.isAurora) parts.push("Aurora MySQL");
  if (info.version) parts.push(`MySQL ${info.version}`);
  if (info.authMode === "iam") parts.push("IAM");
  if (activeMySQLConn.value?.sshEnabled) parts.push("SSH");
  if (info.tlsMode && info.tlsMode !== "false") parts.push("TLS");
  return parts.join(" · ");
});

const ENDPOINT_ROLES = [
  { label: "Writer", value: "writer" },
  { label: "Reader", value: "reader" },
] as const;

async function loadServerInfo() {
  serverInfo.value = null;
  if (!connName.value) return;
  try {
    serverInfo.value = await MySQL.ServerInfo(connName.value);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

async function onEndpointRoleChange(role: string) {
  if (!connName.value || switchingEndpoint.value) return;
  const wantReader = role === "reader";
  if (wantReader === !!serverInfo.value?.usingReader) return;
  switchingEndpoint.value = true;
  try {
    await MySQL.SetUseReader(connName.value, wantReader);
    await loadServerInfo();
    toast(wantReader ? "已切换至 Aurora Reader 只读节点" : "已切换至 Aurora Writer 主节点");
    if (selectedTable.value && detailMode.value === "data") {
      await loadRows();
    }
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    switchingEndpoint.value = false;
  }
}

// ------------------------------------------------------------- databases & explorer tree
const databases = ref<DatabaseInfo[]>([]);
const selectedDb = ref("");
const loadingDbs = ref(false);
const dbObjects = ref<DatabaseObjects | null>(null);
const objectFilter = ref("");
const selectedTable = ref("");
const loadingObjects = ref(false);
const expandedTables = ref<Set<string>>(new Set());

const dbOptions = computed<SelectOption[]>(() =>
  databases.value.map((d) => ({
    label: d.isSystem ? `${d.name} (系统)` : `${d.name} (${d.tableCount})`,
    value: d.name,
  }))
);

const allTables = computed<TableSummary[]>(() => [
  ...(dbObjects.value?.tables ?? []),
  ...(dbObjects.value?.views ?? []),
]);

const filteredTables = computed(() => {
  const q = objectFilter.value.trim().toLowerCase();
  const list = dbObjects.value?.tables ?? [];
  return q ? list.filter((t) => t.name.toLowerCase().includes(q)) : list;
});

const filteredViews = computed(() => {
  const q = objectFilter.value.trim().toLowerCase();
  const list = dbObjects.value?.views ?? [];
  return q ? list.filter((t) => t.name.toLowerCase().includes(q)) : list;
});

const filteredRoutines = computed(() => {
  const q = objectFilter.value.trim().toLowerCase();
  const list = [...(dbObjects.value?.procedures ?? []), ...(dbObjects.value?.functions ?? [])];
  return q ? list.filter((r) => r.name.toLowerCase().includes(q)) : list;
});

const filteredTriggers = computed(() => {
  const q = objectFilter.value.trim().toLowerCase();
  const list = dbObjects.value?.triggers ?? [];
  return q ? list.filter((t) => t.name.toLowerCase().includes(q) || t.table.toLowerCase().includes(q)) : list;
});

const currentTableSummary = computed(() => allTables.value.find((t) => t.name === selectedTable.value) ?? null);

function columnsOfTable(name: string): ColumnBrief[] {
  return dbObjects.value?.tableColumns?.[name] ?? [];
}

function toggleTableExpand(name: string) {
  const next = new Set(expandedTables.value);
  if (next.has(name)) next.delete(name);
  else next.add(name);
  expandedTables.value = next;
}

const schemaMapForSQL = computed<Record<string, string[]>>(() => {
  const map: Record<string, string[]> = {};
  const tc = dbObjects.value?.tableColumns ?? {};
  for (const [tbl, cols] of Object.entries(tc)) {
    map[tbl] = (cols ?? []).map((c) => c.name);
  }
  return map;
});

async function loadDatabases() {
  if (!connName.value) {
    databases.value = [];
    selectedDb.value = "";
    dbObjects.value = null;
    return;
  }
  const conn = connName.value;
  loadingDbs.value = true;
  try {
    const list = (await MySQL.ListDatabases(conn)) ?? [];
    if (conn !== connName.value) return;
    databases.value = list;

    const preferred = activeMySQLConn.value?.database;
    if (selectedDb.value && list.some((d) => d.name === selectedDb.value)) {
      await loadObjects();
    } else if (preferred && list.some((d) => d.name === preferred)) {
      selectedDb.value = preferred;
    } else {
      const firstUser = list.find((d) => !d.isSystem) ?? list[0];
      selectedDb.value = firstUser?.name ?? "";
    }
  } catch (e) {
    if (conn === connName.value) toast(errMsg(e), "error");
  } finally {
    loadingDbs.value = false;
  }
}

async function loadObjects() {
  if (!connName.value || !selectedDb.value) {
    dbObjects.value = null;
    selectedTable.value = "";
    return;
  }
  const conn = connName.value;
  const db = selectedDb.value;
  loadingObjects.value = true;
  try {
    const objs = await MySQL.ListDatabaseObjects(conn, db);
    if (conn !== connName.value || db !== selectedDb.value) return;
    dbObjects.value = objs;
    const validNames = new Set([...(objs.tables ?? []), ...(objs.views ?? [])].map((t) => t.name));
    if (selectedTable.value && !validNames.has(selectedTable.value)) {
      selectedTable.value = "";
      tableSchema.value = null;
      rowsResult.value = null;
    }
  } catch (e) {
    if (conn === connName.value) toast(errMsg(e), "error");
  } finally {
    loadingObjects.value = false;
  }
}

// ------------------------------------------------------------- detail modes
type DetailMode = "data" | "schema" | "console" | "er" | "aurora";
const detailMode = ref<DetailMode>("data");
const consoleRef = ref<InstanceType<typeof MySQLConsole> | null>(null);

const DETAIL_MODES = computed(() => {
  const base: { label: string; value: DetailMode }[] = [
    { label: "数据浏览", value: "data" },
    { label: "表结构", value: "schema" },
    { label: "SQL 查询", value: "console" },
    { label: "ER 关系图", value: "er" },
  ];
  if (isAurora.value) {
    base.push({ label: "Aurora 集群", value: "aurora" });
  }
  return base;
});

watch(isAurora, (v) => {
  if (!v && detailMode.value === "aurora") detailMode.value = "data";
});

// ------------------------------------------------------------- ER Diagram
const erDiagram = ref<ERDiagram | null>(null);
const loadingER = ref(false);

async function loadERDiagram() {
  if (!connName.value || !selectedDb.value) {
    erDiagram.value = null;
    return;
  }
  loadingER.value = true;
  try {
    erDiagram.value = await MySQL.GetERDiagram(connName.value, selectedDb.value);
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    loadingER.value = false;
  }
}

watch(detailMode, (m) => {
  if (m === "er" && selectedDb.value) {
    void loadERDiagram();
  }
});

// ------------------------------------------------------------- table schema & rows
const tableSchema = ref<TableSchema | null>(null);
const loadingSchema = ref(false);
const rowsResult = ref<TableRowsResult | null>(null);
const loadingRows = ref(false);

const PAGE_KEY = "anyclient.mysql.pageSize";
const PAGE_SIZES = [10, 25, 50, 100, 200];
const savedPageSize = Number(localStorage.getItem(PAGE_KEY));
const pageSize = ref(PAGE_SIZES.includes(savedPageSize) ? savedPageSize : 50);
const page = ref(1);
const selectedRowKeys = ref<string[]>([]);
const currentRowKey = ref<string | null>(null);
let loadSeq = 0;

const filterForm = reactive({
  col: "",
  op: "=",
  val: "",
  sortCol: "",
  sortDir: "asc",
});

const FILTER_OPS: SelectOption[] = [
  { label: "=", value: "=" },
  { label: "!=", value: "!=" },
  { label: "LIKE", value: "LIKE" },
  { label: ">", value: ">" },
  { label: ">=", value: ">=" },
  { label: "<", value: "<" },
  { label: "<=", value: "<=" },
  { label: "IS NULL", value: "IS NULL" },
  { label: "IS NOT NULL", value: "IS NOT NULL" },
];

const SORT_DIRS: SelectOption[] = [
  { label: "ASC", value: "asc" },
  { label: "DESC", value: "desc" },
];

const filterColOptions = computed<SelectOption[]>(() => [
  { label: "筛选列", value: "" },
  ...(tableSchema.value?.columns ?? []).map((c) => ({ label: c.name, value: c.name })),
]);

const sortColOptions = computed<SelectOption[]>(() => [
  { label: "默认排序", value: "" },
  ...(tableSchema.value?.columns ?? []).map((c) => ({ label: `按 ${c.name}`, value: c.name })),
]);

const needsFilterVal = computed(() => filterForm.op !== "IS NULL" && filterForm.op !== "IS NOT NULL");

async function selectTable(name: string, targetMode?: DetailMode) {
  if (targetMode) detailMode.value = targetMode;
  else if (detailMode.value !== "data" && detailMode.value !== "schema") detailMode.value = "data";

  const changed = name !== selectedTable.value;
  selectedTable.value = name;
  discardInlineEdits();
  if (!name) {
    tableSchema.value = null;
    rowsResult.value = null;
    return;
  }
  if (changed) {
    page.value = 1;
    selectedRowKeys.value = [];
    currentRowKey.value = null;
    Object.assign(filterForm, { col: "", op: "=", val: "", sortCol: "", sortDir: "asc" });
  }
  await Promise.all([loadSchema(), loadRows()]);
}

async function loadSchema() {
  if (!connName.value || !selectedDb.value || !selectedTable.value) {
    tableSchema.value = null;
    return;
  }
  const seq = loadSeq;
  loadingSchema.value = true;
  try {
    const s = await MySQL.DescribeTable(connName.value, selectedDb.value, selectedTable.value);
    if (seq === loadSeq) tableSchema.value = s;
  } catch (e) {
    if (seq === loadSeq) toast(errMsg(e), "error");
  } finally {
    loadingSchema.value = false;
  }
}

async function loadRows() {
  if (!connName.value || !selectedDb.value || !selectedTable.value) {
    rowsResult.value = null;
    return;
  }
  const seq = ++loadSeq;
  loadingRows.value = true;
  try {
    const res = await MySQL.QueryTableRows(connName.value, selectedDb.value, selectedTable.value, {
      page: page.value,
      pageSize: pageSize.value,
      sortCol: filterForm.sortCol || undefined,
      sortDir: filterForm.sortCol ? filterForm.sortDir : undefined,
      filterCol: filterForm.col || undefined,
      filterOp: filterForm.col ? filterForm.op : undefined,
      filterVal: filterForm.col && needsFilterVal.value ? filterForm.val : undefined,
    });
    if (seq !== loadSeq) return;
    rowsResult.value = res;
    selectedRowKeys.value = [];
    discardInlineEdits();
  } catch (e) {
    if (seq === loadSeq) toast(errMsg(e), "error");
  } finally {
    if (seq === loadSeq) loadingRows.value = false;
  }
}

function applyFilter() {
  page.value = 1;
  void loadRows();
}

function resetFilter() {
  Object.assign(filterForm, { col: "", op: "=", val: "", sortCol: "", sortDir: "asc" });
  page.value = 1;
  void loadRows();
}

function onPageSizeChange(n: number) {
  pageSize.value = n;
  try {
    localStorage.setItem(PAGE_KEY, String(n));
  } catch {
    // Ignore storage errors.
  }
  page.value = 1;
  void loadRows();
}

function prevPage() {
  if (page.value <= 1) return;
  page.value -= 1;
  void loadRows();
}

function nextPage() {
  if (!rowsResult.value?.hasMore) return;
  page.value += 1;
  void loadRows();
}

// ------------------------------------------------------------- data table rows & inline cell editing
interface DataRow {
  __idx: number;
  cells: Cell[];
}

const pkCols = computed(() => rowsResult.value?.primaryKey ?? tableSchema.value?.primaryKey ?? []);
const pkSet = computed(() => new Set(pkCols.value));
const canMutateRows = computed(
  () => !isReadOnly.value && currentTableSummary.value?.type !== "VIEW" && pkCols.value.length > 0
);

const dataColumns = computed<TableColumn<DataRow>[]>(() => {
  const cols = rowsResult.value?.columns ?? [];
  return cols.map((c, idx) => ({
    key: `c_${idx}`,
    title: c.name,
    sortable: true,
    mono: true,
    sticky: idx === 0 && pkSet.value.has(c.name),
    primary: pkSet.value.has(c.name),
    minWidth: "96px",
    sortValue: (row) => {
      const cell = row.cells[idx];
      if (!cell || cell.isNull) return "";
      const n = Number(cell.value);
      return cell.value !== "" && Number.isFinite(n) ? n : cell.value;
    },
  }));
});

const dataRows = computed<DataRow[]>(() =>
  (rowsResult.value?.rows ?? []).map((cells, idx) => ({ __idx: idx, cells: cells ?? [] }))
);

interface PendingCellEdit {
  rowIdx: number;
  colIdx: number;
  colName: string;
  keys: Record<string, CellInput>;
  value: string;
  isNull: boolean;
}

const pendingEdits = reactive<Record<string, PendingCellEdit>>({});
const editingCell = ref<{ rowIdx: number; colIdx: number } | null>(null);
const editingDraft = ref("");
const editingDraftNull = ref(false);
const inlineInputRef = ref<HTMLInputElement | null>(null);
const savingInline = ref(false);

const pendingEditList = computed(() => Object.values(pendingEdits));

function cellKey(rowIdx: number, colIdx: number): string {
  return `${rowIdx}:${colIdx}`;
}

function effectiveCell(row: DataRow, colIdx: number): { value: string; isNull: boolean; isBinary: boolean; dirty: boolean } {
  const pending = pendingEdits[cellKey(row.__idx, colIdx)];
  if (pending) {
    return { value: pending.value, isNull: pending.isNull, isBinary: false, dirty: true };
  }
  const cell = row.cells[colIdx];
  if (!cell || cell.isNull) {
    return { value: "", isNull: true, isBinary: false, dirty: false };
  }
  return { value: cell.value, isNull: false, isBinary: !!cell.isBinary, dirty: false };
}

function isEditingCell(rowIdx: number, colIdx: number): boolean {
  return editingCell.value?.rowIdx === rowIdx && editingCell.value?.colIdx === colIdx;
}

function startInlineEdit(row: DataRow, colIdx: number) {
  if (!canMutateRows.value) return;
  const col = rowsResult.value?.columns?.[colIdx];
  if (!col) return;
  const eff = effectiveCell(row, colIdx);
  if (eff.isBinary) {
    openEditRow(row);
    return;
  }
  editingCell.value = { rowIdx: row.__idx, colIdx };
  editingDraft.value = eff.value;
  editingDraftNull.value = eff.isNull;
  void nextTick(() => {
    inlineInputRef.value?.focus();
    inlineInputRef.value?.select();
  });
}

function commitInlineDraft() {
  const cur = editingCell.value;
  if (!cur) return;
  const row = dataRows.value.find((r) => r.__idx === cur.rowIdx);
  const col = rowsResult.value?.columns?.[cur.colIdx];
  editingCell.value = null;
  if (!row || !col) return;

  const orig = row.cells[cur.colIdx];
  const origNull = !orig || orig.isNull;
  const origVal = orig?.value ?? "";
  const key = cellKey(cur.rowIdx, cur.colIdx);

  if (editingDraftNull.value === origNull && (editingDraftNull.value || editingDraft.value === origVal)) {
    delete pendingEdits[key];
    return;
  }

  pendingEdits[key] = {
    rowIdx: cur.rowIdx,
    colIdx: cur.colIdx,
    colName: col.name,
    keys: rowKeysMap(row),
    value: editingDraftNull.value ? "" : editingDraft.value,
    isNull: editingDraftNull.value,
  };
}

function cancelInlineDraft() {
  editingCell.value = null;
}

function onInlineKeydown(e: KeyboardEvent) {
  if (e.key === "Enter") {
    if (e.isComposing || e.keyCode === 229) return;
    e.preventDefault();
    commitInlineDraft();
  } else if (e.key === "Escape") {
    e.preventDefault();
    cancelInlineDraft();
  }
}

function discardInlineEdits() {
  editingCell.value = null;
  for (const k of Object.keys(pendingEdits)) delete pendingEdits[k];
}

function previewPendingSQL() {
  const stmts = pendingEditList.value.map((e) => {
    const valLit = e.isNull ? "NULL" : `'${e.value.replace(/\\/g, "\\\\").replace(/'/g, "''")}'`;
    const where = Object.entries(e.keys)
      .map(([k, v]) => `\`${k}\` = '${v.value.replace(/'/g, "''")}'`)
      .join(" AND ");
    return `UPDATE \`${selectedTable.value}\` SET \`${e.colName}\` = ${valLit} WHERE ${where} LIMIT 1;`;
  });
  void copyText(stmts.join("\n"), "待提交 UPDATE SQL");
}

async function saveInlineEdits() {
  if (pendingEditList.value.length === 0 || savingInline.value) return;
  savingInline.value = true;
  try {
    const edits: CellEdit[] = pendingEditList.value.map((e) => ({
      keys: e.keys,
      column: e.colName,
      value: { value: e.value, isNull: e.isNull },
    }));
    const n = await MySQL.BatchUpdateCells(connName.value, selectedDb.value, selectedTable.value, edits);
    toast(`已保存 ${n} 处单元格修改`);
    discardInlineEdits();
    await loadRows();
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    savingInline.value = false;
  }
}

function rowToObject(row: DataRow): Record<string, string | null> {
  const cols = rowsResult.value?.columns ?? [];
  const out: Record<string, string | null> = {};
  cols.forEach((c, idx) => {
    const cell = row.cells[idx];
    out[c.name] = !cell || cell.isNull ? null : cell.value;
  });
  return out;
}

function rowKeysMap(row: DataRow): Record<string, CellInput> {
  const cols = rowsResult.value?.columns ?? [];
  const out: Record<string, CellInput> = {};
  cols.forEach((c, idx) => {
    if (pkSet.value.has(c.name)) {
      const cell = row.cells[idx];
      out[c.name] = { value: cell?.value ?? "", isNull: !cell || cell.isNull };
    }
  });
  return out;
}

function sqlLiteral(cell: Cell | undefined): string {
  if (!cell || cell.isNull) return "NULL";
  return `'${cell.value.replace(/\\/g, "\\\\").replace(/'/g, "''")}'`;
}

function copyRowInsert(row: DataRow) {
  const cols = rowsResult.value?.columns ?? [];
  const names = cols.map((c) => `\`${c.name.replace(/`/g, "``")}\``).join(", ");
  const vals = cols.map((_, idx) => sqlLiteral(row.cells[idx])).join(", ");
  const sql = `INSERT INTO \`${selectedTable.value}\` (${names}) VALUES (${vals});`;
  void copyText(sql, "INSERT 语句");
}

// ------------------------------------------------------------- row insert / edit modal
const rowModalOpen = ref(false);
const rowModalMode = ref<"create" | "edit" | "view">("create");
const rowModalSaving = ref(false);
const rowModalError = ref("");
const rowEditingKeys = ref<Record<string, CellInput>>({});

interface RowFieldState {
  name: string;
  columnType: string;
  nullable: boolean;
  isPk: boolean;
  isAutoInc: boolean;
  value: string;
  isNull: boolean;
  originalValue: string;
  originalNull: boolean;
}

const rowFields = ref<RowFieldState[]>([]);

function openCreateRow() {
  const cols = tableSchema.value?.columns ?? [];
  if (cols.length === 0) return;
  rowModalMode.value = "create";
  rowModalError.value = "";
  rowEditingKeys.value = {};
  rowFields.value = cols.map((c) => ({
    name: c.name,
    columnType: c.columnType,
    nullable: c.nullable,
    isPk: c.key === "PRI",
    isAutoInc: (c.extra ?? "").toLowerCase().includes("auto_increment"),
    value: c.hasDefault ? (c.default ?? "") : "",
    isNull: c.nullable && !c.hasDefault,
    originalValue: "",
    originalNull: true,
  }));
  rowModalOpen.value = true;
}

function openEditRow(row: DataRow) {
  const cols = tableSchema.value?.columns ?? [];
  const resCols = rowsResult.value?.columns ?? [];
  const cellByName = new Map<string, Cell>();
  resCols.forEach((c, idx) => {
    const cell = row.cells[idx];
    if (cell) cellByName.set(c.name, cell);
  });

  rowModalMode.value = canMutateRows.value ? "edit" : "view";
  rowModalError.value = "";
  rowEditingKeys.value = rowKeysMap(row);
  rowFields.value = cols.map((c) => {
    const cell = cellByName.get(c.name);
    const val = cell?.value ?? "";
    const isNull = !cell || cell.isNull;
    return {
      name: c.name,
      columnType: c.columnType,
      nullable: c.nullable,
      isPk: c.key === "PRI",
      isAutoInc: (c.extra ?? "").toLowerCase().includes("auto_increment"),
      value: val,
      isNull,
      originalValue: val,
      originalNull: isNull,
    };
  });
  rowModalOpen.value = true;
}

async function submitRowModal() {
  if (rowModalMode.value === "view") {
    rowModalOpen.value = false;
    return;
  }
  rowModalError.value = "";
  rowModalSaving.value = true;
  try {
    if (rowModalMode.value === "create") {
      const payload: Record<string, CellInput> = {};
      for (const f of rowFields.value) {
        if (f.isAutoInc && !f.value && !f.isNull) continue;
        payload[f.name] = { value: f.value, isNull: f.isNull };
      }
      await MySQL.InsertRow(connName.value, selectedDb.value, selectedTable.value, payload);
      toast("已插入新行");
    } else {
      const updates: Record<string, CellInput> = {};
      for (const f of rowFields.value) {
        if (f.value !== f.originalValue || f.isNull !== f.originalNull) {
          updates[f.name] = { value: f.value, isNull: f.isNull };
        }
      }
      if (Object.keys(updates).length === 0) {
        rowModalOpen.value = false;
        return;
      }
      await MySQL.UpdateRow(connName.value, selectedDb.value, selectedTable.value, rowEditingKeys.value, updates);
      toast("已更新行数据");
    }
    rowModalOpen.value = false;
    await loadRows();
  } catch (e) {
    rowModalError.value = errMsg(e);
  } finally {
    rowModalSaving.value = false;
  }
}

async function deleteSelectedRows(rows: DataRow[]) {
  if (rows.length === 0 || !canMutateRows.value) return;
  const ok = await confirm({
    title: rows.length === 1 ? "删除此行数据？" : `删除选中的 ${rows.length} 行数据？`,
    message: "此操作将直接从数据库中删除记录，不可撤销。",
    confirmText: "删除",
    destructive: true,
  });
  if (!ok) return;
  try {
    const keyRows = rows.map(rowKeysMap);
    const n = await MySQL.DeleteRows(connName.value, selectedDb.value, selectedTable.value, keyRows);
    toast(`已删除 ${n} 行`);
    await loadRows();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// ------------------------------------------------------------- Export modal
const exportOpen = ref(false);
const exportTargetTable = ref("");
const exportFormat = ref<"sql" | "csv" | "json">("sql");
const exportIncludeData = ref(true);
const exportMaxRows = ref<number | null>(5000);
const exporting = ref(false);
const exportPreview = ref<ExportResult | null>(null);
const exportError = ref("");

const EXPORT_FORMAT_OPTIONS = computed(() =>
  exportTargetTable.value
    ? [
        { label: "SQL Dump", value: "sql" },
        { label: "CSV", value: "csv" },
        { label: "JSON", value: "json" },
      ]
    : [{ label: "SQL Dump（整库）", value: "sql" }]
);

function openExportModal(tableName = "") {
  exportTargetTable.value = tableName;
  exportFormat.value = "sql";
  exportIncludeData.value = true;
  exportMaxRows.value = 5000;
  exportPreview.value = null;
  exportError.value = "";
  exportOpen.value = true;
}

async function generateExport(autoDownload = false) {
  if (!connName.value || !selectedDb.value || exporting.value) return;
  exportError.value = "";
  exporting.value = true;
  try {
    const res = await MySQL.ExportData(
      connName.value,
      selectedDb.value,
      exportTargetTable.value,
      exportFormat.value,
      exportIncludeData.value,
      exportMaxRows.value || 5000
    );
    exportPreview.value = res;
    if (autoDownload) {
      downloadExport(res);
    }
  } catch (e) {
    exportError.value = errMsg(e);
  } finally {
    exporting.value = false;
  }
}

function downloadExport(res: ExportResult) {
  const mime =
    res.format === "json"
      ? "application/json;charset=utf-8"
      : res.format === "csv"
        ? "text/csv;charset=utf-8"
        : "text/sql;charset=utf-8";
  const blob = new Blob([res.content], { type: mime });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = res.filename;
  a.click();
  URL.revokeObjectURL(url);
  toast(`已导出 ${res.filename}`);
}

// ------------------------------------------------------------- Mock Data Generator modal
const mockOpen = ref(false);
const mockCount = ref<number | null>(20);
const mockRules = ref<{ column: string; columnType: string; kind: string; values: string }[]>([]);
const mockRunning = ref(false);
const mockError = ref("");

const MOCK_KINDS: SelectOption[] = [
  { label: "跳过 (自增/默认)", value: "skip" },
  { label: "随机整数", value: "int" },
  { label: "随机金额/小数", value: "decimal" },
  { label: "UUID", value: "uuid" },
  { label: "姓名", value: "name" },
  { label: "邮箱", value: "email" },
  { label: "手机号", value: "phone" },
  { label: "公司名称", value: "company" },
  { label: "枚举值", value: "enum" },
  { label: "布尔 (0/1)", value: "bool" },
  { label: "日期 (YYYY-MM-DD)", value: "date" },
  { label: "时间戳", value: "datetime" },
  { label: "随机文本", value: "text" },
  { label: "NULL", value: "null" },
];

function openMockModal() {
  const cols = tableSchema.value?.columns ?? [];
  if (cols.length === 0) return;
  mockCount.value = 20;
  mockError.value = "";
  mockRules.value = cols.map((c) => {
    const inferred = inferMockKind(c.name, c.columnType, c.extra);
    return {
      column: c.name,
      columnType: c.columnType,
      kind: inferred.kind,
      values: inferred.values,
    };
  });
  mockOpen.value = true;
}

async function submitMockData() {
  if (mockRunning.value) return;
  mockError.value = "";
  mockRunning.value = true;
  try {
    const payload: MockColumnRule[] = mockRules.value.map((r) => ({
      column: r.column,
      kind: r.kind,
      values: r.values || undefined,
    }));
    const n = await MySQL.GenerateMockData(connName.value, selectedDb.value, selectedTable.value, mockCount.value || 20, payload);
    toast(`已生成并插入 ${n} 条模拟数据`);
    mockOpen.value = false;
    await Promise.all([loadObjects(), loadRows()]);
  } catch (e) {
    mockError.value = errMsg(e);
  } finally {
    mockRunning.value = false;
  }
}

// ------------------------------------------------------------- Table design: Add / Drop Column & Truncate
const addColOpen = ref(false);
const addColSaving = ref(false);
const addColError = ref("");
const addColForm = reactive({
  name: "",
  dataType: "VARCHAR(255)",
  nullable: true,
  default: "",
  comment: "",
  after: "",
});

const afterColOptions = computed<SelectOption[]>(() => [
  { label: "追加到末尾", value: "" },
  ...(tableSchema.value?.columns ?? []).map((c) => ({ label: `在 ${c.name} 之后`, value: c.name })),
]);

function openAddColumn() {
  addColError.value = "";
  Object.assign(addColForm, { name: "", dataType: "VARCHAR(255)", nullable: true, default: "", comment: "", after: "" });
  addColOpen.value = true;
}

async function submitAddColumn() {
  addColError.value = "";
  if (!addColForm.name.trim() || !addColForm.dataType.trim()) {
    addColError.value = "请填写列名与数据类型";
    return;
  }
  addColSaving.value = true;
  try {
    await MySQL.AddColumn(connName.value, selectedDb.value, selectedTable.value, {
      name: addColForm.name.trim(),
      dataType: addColForm.dataType.trim(),
      nullable: addColForm.nullable,
      default: addColForm.default.trim() || undefined,
      comment: addColForm.comment.trim() || undefined,
      after: addColForm.after || undefined,
    });
    toast(`已添加列 ${addColForm.name.trim()}`);
    addColOpen.value = false;
    await Promise.all([loadObjects(), loadSchema(), loadRows()]);
  } catch (e) {
    addColError.value = errMsg(e);
  } finally {
    addColSaving.value = false;
  }
}

async function dropColumn(colName: string) {
  const ok = await confirm({
    title: `删除列 ${colName}？`,
    message: `将执行 ALTER TABLE DROP COLUMN \`${colName}\`，该列所有数据将被永久删除。`,
    confirmText: "删除列",
    destructive: true,
  });
  if (!ok) return;
  try {
    await MySQL.DropColumn(connName.value, selectedDb.value, selectedTable.value, colName);
    toast(`已删除列 ${colName}`);
    await Promise.all([loadObjects(), loadSchema(), loadRows()]);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

async function truncateTable(name: string) {
  const ok = await confirm({
    title: `清空表 ${name}？`,
    message: "将执行 TRUNCATE TABLE，清空全部记录并重置自增计数器，不可恢复。",
    confirmText: "清空表",
    destructive: true,
  });
  if (!ok) return;
  try {
    await MySQL.TruncateTable(connName.value, selectedDb.value, name);
    toast(`已清空表 ${name}`);
    await loadObjects();
    if (selectedTable.value === name) await loadRows();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// ------------------------------------------------------------- Object DDL Viewer (Procedures / Functions / Triggers)
const ddlModalOpen = ref(false);
const ddlModalTitle = ref("");
const ddlModalContent = ref("");
const ddlModalLoading = ref(false);

async function openObjectDDL(kind: string, name: string) {
  ddlModalTitle.value = `${kind} · ${name}`;
  ddlModalContent.value = "";
  ddlModalOpen.value = true;
  ddlModalLoading.value = true;
  try {
    ddlModalContent.value = await MySQL.GetObjectDDL(connName.value, selectedDb.value, kind, name);
  } catch (e) {
    ddlModalContent.value = `-- 读取失败：${errMsg(e)}`;
  } finally {
    ddlModalLoading.value = false;
  }
}

function sendDDLToConsole() {
  if (!ddlModalContent.value) return;
  ddlModalOpen.value = false;
  detailMode.value = "console";
  const ddl = ddlModalContent.value;
  setTimeout(() => consoleRef.value?.setSQL(ddl, false), 0);
}

// ------------------------------------------------------------- create database / drop table
const createDbOpen = ref(false);
const createDbSaving = ref(false);
const createDbError = ref("");
const createDbForm = reactive({ name: "", charset: "utf8mb4", collation: "utf8mb4_unicode_ci" });

function openCreateDb() {
  createDbError.value = "";
  Object.assign(createDbForm, { name: "", charset: "utf8mb4", collation: "utf8mb4_unicode_ci" });
  createDbOpen.value = true;
}

async function submitCreateDb() {
  createDbError.value = "";
  const name = createDbForm.name.trim();
  if (!name) {
    createDbError.value = "请填写数据库名称";
    return;
  }
  createDbSaving.value = true;
  try {
    await MySQL.CreateDatabase(connName.value, name, createDbForm.charset.trim(), createDbForm.collation.trim());
    toast(`已创建数据库 ${name}`);
    createDbOpen.value = false;
    await loadDatabases();
    selectedDb.value = name;
  } catch (e) {
    createDbError.value = errMsg(e);
  } finally {
    createDbSaving.value = false;
  }
}

async function dropTable(name: string) {
  const ok = await confirm({
    title: `删除 ${name}？`,
    message: "表及其中所有数据将被永久删除，此操作不可撤销。",
    confirmText: "删除",
    destructive: true,
  });
  if (!ok) return;
  try {
    await MySQL.DropTable(connName.value, selectedDb.value, name);
    toast(`已删除 ${name}`);
    if (selectedTable.value === name) {
      selectedTable.value = "";
      tableSchema.value = null;
      rowsResult.value = null;
    }
    await loadObjects();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// ------------------------------------------------------------- schema & aurora tables
const schemaColumns: TableColumn<ColumnInfo>[] = [
  { key: "name", title: "列名", primary: true, mono: true, sticky: true, minWidth: "140px" },
  { key: "columnType", title: "类型", mono: true, minWidth: "140px" },
  { key: "nullable", title: "允许 NULL", width: "92px" },
  { key: "key", title: "键", width: "76px", mono: true },
  { key: "default", title: "默认值", mono: true, minWidth: "100px" },
  { key: "extra", title: "附加属性", mono: true, minWidth: "120px" },
  { key: "comment", title: "备注", minWidth: "140px" },
];

const indexColumns: TableColumn<IndexInfo>[] = [
  { key: "name", title: "索引名", primary: true, mono: true, minWidth: "160px" },
  { key: "columns", title: "包含列", mono: true, minWidth: "180px" },
  { key: "unique", title: "唯一", width: "80px" },
  { key: "type", title: "类型", mono: true, width: "100px" },
];

const auroraColumns: TableColumn<AuroraInstance>[] = [
  { key: "serverId", title: "实例 ID", primary: true, mono: true, minWidth: "200px" },
  { key: "role", title: "角色", width: "110px" },
  { key: "replicaLagMs", title: "复制延迟 (ms)", align: "right", mono: true, width: "130px" },
  { key: "cpu", title: "CPU (%)", align: "right", mono: true, width: "100px" },
];

// ------------------------------------------------------------- menus
const { open: tblMenuOpen, anchor: tblMenuAnchor, toggle: toggleTblMenu } = useAnchoredMenu();
const menuTableName = ref("");
const menuTableIsView = ref(false);

const tblMenuItems = computed<MenuItem[]>(() => [
  { label: "浏览数据", icon: "grid", onSelect: () => void selectTable(menuTableName.value, "data") },
  { label: "查看表结构", icon: "layers", onSelect: () => void selectTable(menuTableName.value, "schema") },
  {
    label: "生成 SELECT 查询",
    icon: "terminal",
    onSelect: () => {
      detailMode.value = "console";
      const t = menuTableName.value;
      setTimeout(() => consoleRef.value?.setSQL(`SELECT *\nFROM \`${t}\`\nLIMIT 100;`, true), 0);
    },
  },
  {
    label: "导出数据 / SQL…",
    icon: "download",
    separator: true,
    onSelect: () => openExportModal(menuTableName.value),
  },
  {
    label: "生成 Mock 测试数据…",
    icon: "plus",
    disabled: isReadOnly.value || menuTableIsView.value,
    onSelect: async () => {
      await selectTable(menuTableName.value, "data");
      openMockModal();
    },
  },
  { label: "复制表名", icon: "copy", separator: true, onSelect: () => void copyText(menuTableName.value, "表名") },
  {
    label: "清空表 (TRUNCATE)…",
    icon: "eraser",
    danger: true,
    disabled: isReadOnly.value || menuTableIsView.value,
    separator: true,
    onSelect: () => void truncateTable(menuTableName.value),
  },
  {
    label: "删除表…",
    icon: "trash",
    danger: true,
    disabled: isReadOnly.value,
    onSelect: () => void dropTable(menuTableName.value),
  },
]);

const { open: rowMenuOpen, anchor: rowMenuAnchor, toggle: toggleRowMenu } = useAnchoredMenu();
const menuRow = ref<DataRow | null>(null);

const rowMenuItems = computed<MenuItem[]>(() => {
  const row = menuRow.value;
  if (!row) return [];
  return [
    {
      label: canMutateRows.value ? "编辑整行" : "查看行详情",
      icon: canMutateRows.value ? "pen" : "eye",
      onSelect: () => openEditRow(row),
    },
    { label: "复制 JSON", icon: "copy", onSelect: () => void copyText(JSON.stringify(rowToObject(row), null, 2), "行 JSON") },
    { label: "复制 INSERT SQL", icon: "code", onSelect: () => copyRowInsert(row) },
    {
      label: "删除行…",
      icon: "trash",
      danger: true,
      disabled: !canMutateRows.value,
      separator: true,
      onSelect: () => void deleteSelectedRows([row]),
    },
  ];
});

function onConsoleMutated() {
  void loadDatabases();
  if (selectedTable.value) {
    void loadSchema();
    void loadRows();
  }
}

async function refreshAll() {
  await Promise.all([loadServerInfo(), loadDatabases()]);
}

// ------------------------------------------------------------- lifecycle
watch(connName, () => {
  selectedDb.value = "";
  selectedTable.value = "";
  tableSchema.value = null;
  rowsResult.value = null;
  erDiagram.value = null;
  objectFilter.value = "";
  expandedTables.value = new Set();
  discardInlineEdits();
  void refreshAll();
});

watch(selectedDb, () => {
  selectedTable.value = "";
  tableSchema.value = null;
  rowsResult.value = null;
  erDiagram.value = null;
  expandedTables.value = new Set();
  discardInlineEdits();
  void loadObjects();
  if (detailMode.value === "er" && selectedDb.value) {
    void loadERDiagram();
  }
});

onMounted(() => {
  void refreshAll();
});
</script>

<template>
  <main v-if="!connName" class="view--empty">
    <EmptyState
      icon="server"
      title="尚未配置 MySQL 连接"
      description="支持标准 MySQL、亚马逊 AWS Aurora (IAM / 集群发现) 与 SSH 隧道，提供网格编辑、ER 图与 SQL 控制台"
    >
      <AppButton variant="primary" icon="plus" @click="openConnModal('mysql')">新建连接</AppButton>
    </EmptyState>
  </main>

  <div v-else class="view" :class="{ 'is-list-collapsed': !sidebarOpen.mysql }" :style="{ '--list-w': `${listWidth}px` }">
    <aside v-show="sidebarOpen.mysql" class="view__list" aria-label="数据库对象浏览器">
      <div v-if="summaryText" class="mysql-summary mono" :title="summaryText">
        <AppIcon :name="isAurora ? 'serverCloud' : 'server'" :size="14" class="mysql-summary__icon" />
        <span class="mysql-summary__text">{{ summaryText }}</span>
      </div>

      <div v-if="serverInfo?.hasReader" class="aurora-role-switch">
        <AppSegmented
          :model-value="serverInfo.usingReader ? 'reader' : 'writer'"
          :options="ENDPOINT_ROLES"
          label="Aurora 节点角色"
          :disabled="switchingEndpoint"
          @update:model-value="onEndpointRoleChange"
        />
      </div>

      <div class="db-picker">
        <AppSelect
          v-model="selectedDb"
          :options="dbOptions"
          size="sm"
          label="选择数据库"
          placeholder="选择数据库"
          :disabled="loadingDbs || databases.length === 0"
          class="db-picker__select"
        />
        <AppIconButton icon="refresh" label="刷新数据库" size="sm" :loading="loadingDbs || loadingObjects" @click="refreshAll" />
        <AppIconButton icon="download" label="导出整库 SQL" size="sm" :disabled="!selectedDb" @click="openExportModal('')" />
        <AppIconButton icon="plus" label="新建数据库" size="sm" :disabled="isReadOnly" @click="openCreateDb" />
      </div>

      <search class="list-search">
        <AppInput v-model="objectFilter" type="search" size="sm" placeholder="筛选表、视图、函数或触发器" aria-label="筛选数据库对象" clearable>
          <template #prefix><AppIcon name="search" :size="14" /></template>
        </AppInput>
      </search>

      <div class="list-body">
        <!-- Tables -->
        <div class="list-section tree-group-head">
          <span class="list-section__title">数据表 ({{ filteredTables.length }})</span>
          <span class="list-section__actions">
            <AppIconButton
              icon="terminal"
              label="打开 SQL 查询"
              size="sm"
              :active="detailMode === 'console'"
              @click="detailMode = 'console'"
            />
          </span>
        </div>

        <EmptyState
          v-if="filteredTables.length === 0 && filteredViews.length === 0 && !loadingObjects"
          icon="grid"
          :title="objectFilter ? '没有匹配的对象' : selectedDb ? '此数据库暂无表' : '请选择数据库'"
          compact
        />

        <ul v-if="filteredTables.length > 0" role="list">
          <li v-for="t in filteredTables" :key="t.name" class="tree-node">
            <div
              class="list-row mysql-table-row reveal-host"
              :class="{ 'is-active': t.name === selectedTable, 'is-menu-open': tblMenuOpen && menuTableName === t.name }"
            >
              <button
                type="button"
                class="tree-caret"
                :aria-expanded="expandedTables.has(t.name)"
                :aria-label="`展开 ${t.name} 列`"
                @click.stop="toggleTableExpand(t.name)"
              >
                <AppIcon :name="expandedTables.has(t.name) ? 'chevronDown' : 'chevronRight'" :size="12" />
              </button>
              <button type="button" class="list-row__btn" @click="selectTable(t.name)">
                <AppIcon name="grid" :size="14" class="mysql-table-row__icon" />
                <span class="list-row__label mono" :title="t.name">{{ t.name }}</span>
              </button>
              <span class="row-tail">
                <span class="mysql-table-row__count mono">{{ t.rows.toLocaleString() }}</span>
                <AppIconButton
                  icon="more"
                  :label="`${t.name} 表操作`"
                  size="sm"
                  class="row-action"
                  @click="menuTableName = t.name; menuTableIsView = false; toggleTblMenu($event)"
                />
              </span>
            </div>

            <ul v-if="expandedTables.has(t.name)" class="tree-cols" role="list">
              <li v-for="col in columnsOfTable(t.name)" :key="col.name" class="tree-col-row mono">
                <AppIcon v-if="col.key === 'PRI'" name="key" :size="11" class="tree-col__pk" />
                <span v-else class="tree-col__dot" />
                <span class="tree-col__name" :title="col.name">{{ col.name }}</span>
                <span class="tree-col__type" :title="col.columnType">{{ col.columnType }}</span>
              </li>
            </ul>
          </li>
        </ul>

        <!-- Views -->
        <template v-if="filteredViews.length > 0">
          <div class="list-section tree-group-head">
            <span class="list-section__title">视图 ({{ filteredViews.length }})</span>
          </div>
          <ul role="list">
            <li
              v-for="v in filteredViews"
              :key="v.name"
              class="list-row mysql-table-row reveal-host"
              :class="{ 'is-active': v.name === selectedTable, 'is-menu-open': tblMenuOpen && menuTableName === v.name }"
            >
              <button type="button" class="list-row__btn" @click="selectTable(v.name)">
                <AppIcon name="layers" :size="14" class="mysql-table-row__icon" />
                <span class="list-row__label mono" :title="v.name">{{ v.name }}</span>
              </button>
              <span class="row-tail">
                <span class="badge badge--mono">VIEW</span>
                <AppIconButton
                  icon="more"
                  :label="`${v.name} 视图操作`"
                  size="sm"
                  class="row-action"
                  @click="menuTableName = v.name; menuTableIsView = true; toggleTblMenu($event)"
                />
              </span>
            </li>
          </ul>
        </template>

        <!-- Procedures & Functions -->
        <template v-if="filteredRoutines.length > 0">
          <div class="list-section tree-group-head">
            <span class="list-section__title">过程与函数 ({{ filteredRoutines.length }})</span>
          </div>
          <ul role="list">
            <li v-for="r in filteredRoutines" :key="`${r.type}:${r.name}`" class="list-row">
              <button type="button" class="list-row__btn" @click="openObjectDDL(r.type, r.name)">
                <AppIcon name="code" :size="14" class="mysql-table-row__icon" />
                <span class="list-row__label mono" :title="r.name">{{ r.name }}</span>
              </button>
              <span class="badge badge--mono">{{ r.type === "FUNCTION" ? "FN" : "PROC" }}</span>
            </li>
          </ul>
        </template>

        <!-- Triggers -->
        <template v-if="filteredTriggers.length > 0">
          <div class="list-section tree-group-head">
            <span class="list-section__title">触发器 ({{ filteredTriggers.length }})</span>
          </div>
          <ul role="list">
            <li v-for="tr in filteredTriggers" :key="tr.name" class="list-row">
              <button type="button" class="list-row__btn" @click="openObjectDDL('TRIGGER', tr.name)">
                <AppIcon name="bolt" :size="14" class="mysql-table-row__icon" />
                <span class="list-row__label mono" :title="`${tr.name} (${tr.table})`">{{ tr.name }}</span>
              </button>
              <span class="badge badge--mono">{{ tr.event }}</span>
            </li>
          </ul>
        </template>
      </div>
    </aside>

    <div
      v-show="sidebarOpen.mysql"
      class="view__resizer"
      :class="{ 'is-dragging': resizingList }"
      title="拖拽调整侧边栏宽度，双击重置"
      @pointerdown="onResizeStart"
      @dblclick="resetWidth"
    />

    <main class="view__detail">
      <div class="mysql-mode-bar">
        <AppSegmented v-model="detailMode" :options="DETAIL_MODES" label="工作区视图" />
        <div class="mysql-mode-bar__right">
          <span v-if="isAurora && serverInfo" class="badge badge--aurora">
            <AppIcon name="serverCloud" :size="12" />
            <span>{{ serverInfo.usingReader ? "Aurora Reader" : "Aurora Writer" }}</span>
          </span>
          <span v-if="activeMySQLConn?.sshEnabled" class="badge badge--mono">SSH</span>
          <span v-if="isReadOnly" class="badge badge--warn">
            <AppIcon name="lock" :size="12" />
            <span>只读</span>
          </span>
          <span v-if="serverInfo?.authMode === 'iam'" class="badge badge--iam">
            <AppIcon name="shieldCheck" :size="12" />
            <span>AWS IAM</span>
          </span>
        </div>
      </div>

      <!-- SQL Console -->
      <MySQLConsole
        v-if="detailMode === 'console'"
        ref="consoleRef"
        :conn-name="connName"
        :database="selectedDb"
        :schema="schemaMapForSQL"
        :default-table="selectedTable"
        :is-aurora="isAurora"
        :read-only="isReadOnly"
        @mutated="onConsoleMutated"
      />

      <!-- ER Diagram -->
      <MySQLERDiagram
        v-else-if="detailMode === 'er'"
        :diagram="erDiagram"
        :loading="loadingER"
        @refresh="loadERDiagram"
        @select-table="(name: string) => selectTable(name, 'data')"
      />

      <!-- Aurora Cluster Topology -->
      <section v-else-if="detailMode === 'aurora'" class="aurora-panel" aria-label="Aurora 集群状态">
        <div class="detail-head">
          <div class="detail-head__title-wrap">
            <h2 class="t-title detail-head__title">Amazon Aurora 集群概览</h2>
            <span v-if="serverInfo?.auroraVersion" class="badge badge--mono">Aurora {{ serverInfo.auroraVersion }}</span>
          </div>
          <div class="detail-head__actions">
            <AppButton variant="ghost" size="sm" icon="refresh" @click="loadServerInfo">刷新拓扑</AppButton>
          </div>
        </div>

        <dl v-if="serverInfo" class="aurora-kv-grid">
          <div class="aurora-kv">
            <dt>MySQL 兼容版本</dt>
            <dd class="mono">{{ serverInfo.version || "—" }}</dd>
          </div>
          <div class="aurora-kv">
            <dt>认证与加密</dt>
            <dd class="mono">{{ serverInfo.authMode === "iam" ? "AWS IAM Token" : "密码认证" }} · TLS ({{ serverInfo.tlsMode }})</dd>
          </div>
          <div class="aurora-kv">
            <dt>Writer Endpoint</dt>
            <dd class="mono">{{ serverInfo.writerHost }}</dd>
          </div>
          <div class="aurora-kv">
            <dt>Reader Endpoint</dt>
            <dd class="mono">{{ serverInfo.readerHost || "未配置" }}</dd>
          </div>
        </dl>

        <div class="schema-section-head">
          <h3 class="schema-section-title">集群实例节点 (REPLICA_HOST_STATUS)</h3>
        </div>

        <AppTable
          class="aurora-table"
          :columns="auroraColumns"
          :rows="serverInfo?.auroraInstances ?? []"
          :row-key="(r: AuroraInstance) => r.serverId"
          label="Aurora 集群节点"
        >
          <template #cell-role="{ row }">
            <span class="badge badge--mono" :class="row.role === 'WRITER' ? 'badge--pk' : 'badge--sk'">
              {{ row.role }}
            </span>
          </template>
          <template #cell-replicaLagMs="{ row }">
            {{ row.role === "WRITER" ? "—" : row.replicaLagMs.toFixed(2) }}
          </template>
          <template #cell-cpu="{ row }">
            {{ row.cpu.toFixed(1) }}%
          </template>
          <template #empty>
            <EmptyState
              icon="serverCloud"
              title="未检测到集群节点拓扑"
              description="仅 Amazon Aurora 实例在授予 SELECT 权限后返回 INFORMATION_SCHEMA.REPLICA_HOST_STATUS"
              compact
            />
          </template>
        </AppTable>
      </section>

      <!-- No table selected -->
      <div v-else-if="!selectedTable" class="detail-empty">
        <EmptyState
          icon="grid"
          title="选择一张数据表"
          description="从左侧树选择表以浏览数据、原地编辑单元格、查看结构，或切换至 SQL 查询与 ER 关系图"
        >
          <AppButton variant="primary" icon="terminal" @click="detailMode = 'console'">打开 SQL 查询</AppButton>
        </EmptyState>
      </div>

      <!-- Data Browser -->
      <template v-else-if="detailMode === 'data'">
        <div class="detail-head">
          <div class="detail-head__title-wrap">
            <h2 class="t-title detail-head__title mono">{{ selectedTable }}</h2>
            <span v-if="currentTableSummary?.engine" class="badge badge--mono">{{ currentTableSummary.engine }}</span>
            <span v-if="currentTableSummary && currentTableSummary.dataLength > 0" class="t-2 mono fs-xs">
              {{ humanSize(currentTableSummary.dataLength) }}
            </span>
          </div>

          <div v-if="pendingEditList.length > 0" class="selection-bar">
            <span class="selection-bar__count">{{ pendingEditList.length }} 处未保存修改</span>
            <AppButton variant="ghost" size="sm" icon="copy" @click="previewPendingSQL">复制 SQL</AppButton>
            <AppButton variant="ghost" size="sm" :disabled="savingInline" @click="discardInlineEdits">放弃</AppButton>
            <AppButton variant="primary" size="sm" icon="check" :loading="savingInline" @click="saveInlineEdits">保存修改</AppButton>
          </div>
          <div v-else-if="selectedRowKeys.length > 0" class="selection-bar">
            <span class="selection-bar__count">已选 {{ selectedRowKeys.length }} 行</span>
            <AppButton variant="ghost" size="sm" @click="selectedRowKeys = []">取消</AppButton>
            <AppButton
              variant="danger-solid"
              size="sm"
              icon="trash"
              @click="deleteSelectedRows(dataRows.filter((r) => selectedRowKeys.includes(String(r.__idx))))"
            >
              删除
            </AppButton>
          </div>
          <div v-else class="detail-head__actions">
            <AppButton variant="ghost" size="sm" icon="download" @click="openExportModal(selectedTable)">导出</AppButton>
            <AppButton
              v-if="!isReadOnly && currentTableSummary?.type !== 'VIEW'"
              variant="ghost"
              size="sm"
              icon="code"
              @click="openMockModal"
            >
              Mock 数据
            </AppButton>
            <AppButton variant="ghost" size="sm" icon="refresh" :loading="loadingRows" @click="loadRows">刷新</AppButton>
            <AppButton
              v-if="!isReadOnly && currentTableSummary?.type !== 'VIEW'"
              variant="primary"
              size="sm"
              icon="plus"
              @click="openCreateRow"
            >
              新增行
            </AppButton>
          </div>
        </div>

        <form class="mysql-filter-bar" @submit.prevent="applyFilter">
          <AppSelect v-model="filterForm.col" :options="filterColOptions" size="sm" label="筛选列" class="filter-col" />
          <AppSelect v-model="filterForm.op" :options="FILTER_OPS" size="sm" label="比较符" class="filter-op" :disabled="!filterForm.col" />
          <AppInput
            v-if="needsFilterVal"
            v-model="filterForm.val"
            size="sm"
            placeholder="筛选值（LIKE 支持 % 通配符）"
            aria-label="筛选值"
            :disabled="!filterForm.col"
            class="filter-val"
            clearable
          />
          <AppSelect v-model="filterForm.sortCol" :options="sortColOptions" size="sm" label="服务端排序列" class="filter-sort" @update:model-value="applyFilter" />
          <AppSelect v-if="filterForm.sortCol" v-model="filterForm.sortDir" :options="SORT_DIRS" size="sm" label="排序方向" class="filter-dir" @update:model-value="applyFilter" />
          <AppButton type="submit" size="sm" icon="filter" :disabled="(!filterForm.col && !filterForm.sortCol) || loadingRows">查询</AppButton>
          <AppButton v-if="filterForm.col || filterForm.sortCol" type="button" variant="ghost" size="sm" @click="resetFilter">重置</AppButton>
        </form>

        <AppTable
          class="mysql-data-table"
          :columns="dataColumns"
          :rows="dataRows"
          :row-key="(r: DataRow) => String(r.__idx)"
          :loading="loadingRows"
          :selectable="canMutateRows"
          :selected="selectedRowKeys"
          :current="currentRowKey"
          :resize-key="`mysql.${selectedDb}.${selectedTable}`"
          :label="`${selectedTable} 表数据`"
          @update:selected="selectedRowKeys = $event"
          @row-click="(r: DataRow) => (currentRowKey = String(r.__idx))"
        >
          <template v-for="(col, idx) in rowsResult?.columns ?? []" :key="idx" #[`cell-c_${idx}`]="{ row }">
            <div v-if="isEditingCell(row.__idx, idx)" class="inline-cell-edit" @click.stop>
              <input
                ref="inlineInputRef"
                v-model="editingDraft"
                type="text"
                class="inline-cell-edit__input mono"
                :disabled="editingDraftNull"
                :placeholder="editingDraftNull ? 'NULL' : ''"
                @keydown="onInlineKeydown"
                @blur="commitInlineDraft"
              />
              <button
                type="button"
                class="inline-null-btn mono"
                :class="{ 'is-on': editingDraftNull }"
                title="切换 NULL"
                @mousedown.prevent="editingDraftNull = !editingDraftNull"
              >
                NULL
              </button>
            </div>
            <div
              v-else
              class="data-cell"
              :class="{ 'is-dirty': effectiveCell(row, idx).dirty, 'is-editable': canMutateRows }"
              :title="canMutateRows ? `${effectiveCell(row, idx).isNull ? 'NULL' : effectiveCell(row, idx).value}（双击原地编辑）` : effectiveCell(row, idx).value"
              @dblclick.stop="canMutateRows ? startInlineEdit(row, idx) : openEditRow(row)"
            >
              <span v-if="effectiveCell(row, idx).isNull" class="cell-null">NULL</span>
              <span v-else-if="effectiveCell(row, idx).isBinary" class="cell-bin mono">{{ effectiveCell(row, idx).value }}</span>
              <span v-else class="data-cell__text">{{ effectiveCell(row, idx).value }}</span>
            </div>
          </template>
          <template #actions="{ row }">
            <AppIconButton
              icon="more"
              label="行操作"
              size="sm"
              @click="menuRow = row; toggleRowMenu($event)"
            />
          </template>
          <template #empty>
            <EmptyState icon="grid" title="当前表暂无数据" compact />
          </template>
        </AppTable>

        <TablePagination
          :page-size="pageSize"
          :page="page"
          :row-count="dataRows.length"
          :extra-info="rowsResult ? `共 ${rowsResult.total.toLocaleString()} 条 · ${rowsResult.elapsedMs}ms` : ''"
          :can-prev="page > 1"
          :can-next="!!rowsResult?.hasMore"
          :loading="loadingRows"
          @update:page-size="onPageSizeChange"
          @prev="prevPage"
          @next="nextPage"
        />
      </template>

      <!-- Table Schema & DDL -->
      <section v-else class="schema-panel" aria-label="表结构">
        <div class="detail-head">
          <div class="detail-head__title-wrap">
            <h2 class="t-title detail-head__title mono">{{ selectedTable }}</h2>
            <span v-if="tableSchema?.engine" class="badge badge--mono">{{ tableSchema.engine }}</span>
            <span v-if="tableSchema?.comment" class="t-2 fs-xs">{{ tableSchema.comment }}</span>
          </div>
          <div class="detail-head__actions">
            <AppButton
              v-if="!isReadOnly && currentTableSummary?.type !== 'VIEW'"
              variant="primary"
              size="sm"
              icon="plus"
              @click="openAddColumn"
            >
              新增列
            </AppButton>
            <AppButton variant="ghost" size="sm" icon="refresh" :loading="loadingSchema" @click="loadSchema">刷新</AppButton>
            <AppButton
              v-if="tableSchema?.createDdl"
              variant="ghost"
              size="sm"
              icon="copy"
              @click="copyText(tableSchema.createDdl, 'CREATE TABLE DDL')"
            >
              复制 DDL
            </AppButton>
          </div>
        </div>

        <div class="schema-scroll">
          <div class="schema-section-head">
            <h3 class="schema-section-title">列定义 ({{ tableSchema?.columns?.length ?? 0 }})</h3>
          </div>
          <AppTable
            :columns="schemaColumns"
            :rows="tableSchema?.columns ?? []"
            :row-key="(c: ColumnInfo) => c.name"
            :loading="loadingSchema"
            label="表列定义"
          >
            <template #cell-nullable="{ row }">
              <span :class="row.nullable ? 't-2' : 't-medium'">{{ row.nullable ? "YES" : "NO" }}</span>
            </template>
            <template #cell-key="{ row }">
              <span v-if="row.key" class="badge badge--mono" :class="row.key === 'PRI' ? 'badge--pk' : 'badge--sk'">
                {{ row.key }}
              </span>
            </template>
            <template #cell-default="{ row }">
              <span v-if="!row.hasDefault" class="cell-null">NULL</span>
              <span v-else>{{ row.default }}</span>
            </template>
            <template v-if="!isReadOnly && currentTableSummary?.type !== 'VIEW'" #actions="{ row }">
              <AppIconButton icon="trash" variant="danger" :label="`删除列 ${row.name}`" size="sm" @click="dropColumn(row.name)" />
            </template>
          </AppTable>

          <div class="schema-section-head">
            <h3 class="schema-section-title">索引 ({{ tableSchema?.indexes?.length ?? 0 }})</h3>
          </div>
          <AppTable
            :columns="indexColumns"
            :rows="tableSchema?.indexes ?? []"
            :row-key="(i: IndexInfo) => i.name"
            label="表索引"
          >
            <template #cell-columns="{ row }">
              {{ (row.columns ?? []).join(", ") }}
            </template>
            <template #cell-unique="{ row }">
              <span class="badge badge--mono" :class="row.primary ? 'badge--pk' : row.unique ? 'badge--str' : 'badge--sk'">
                {{ row.primary ? "PRIMARY" : row.unique ? "UNIQUE" : "INDEX" }}
              </span>
            </template>
            <template #empty>
              <EmptyState icon="key" title="无索引" compact />
            </template>
          </AppTable>

          <template v-if="tableSchema?.createDdl">
            <div class="schema-section-head">
              <h3 class="schema-section-title">DDL</h3>
              <AppButton variant="ghost" size="sm" icon="copy" @click="copyText(tableSchema.createDdl, 'DDL')">复制</AppButton>
            </div>
            <pre class="ddl-box mono">{{ tableSchema.createDdl }}</pre>
          </template>
        </div>
      </section>
    </main>

    <AppMenu v-model:open="tblMenuOpen" :anchor="tblMenuAnchor" :items="tblMenuItems" />
    <AppMenu v-model:open="rowMenuOpen" :anchor="rowMenuAnchor" :items="rowMenuItems" />

    <!-- Row Insert / Edit / View Modal -->
    <AppModal
      v-model:open="rowModalOpen"
      :title="rowModalMode === 'create' ? `新增行 · ${selectedTable}` : rowModalMode === 'edit' ? `编辑行 · ${selectedTable}` : `行详情 · ${selectedTable}`"
      :width="620"
      :close-on-overlay="!rowModalSaving"
      :close-on-esc="!rowModalSaving"
    >
      <form id="mysql-row-form" class="row-modal-form" @submit.prevent="submitRowModal">
        <div v-if="rowModalError" class="error-banner" role="alert">
          <AppIcon name="alert" :size="15" />
          <span>{{ rowModalError }}</span>
        </div>

        <div v-for="f in rowFields" :key="f.name" class="row-field">
          <div class="row-field__head">
            <span class="row-field__name mono">{{ f.name }}</span>
            <span class="row-field__type mono">{{ f.columnType }}</span>
            <span v-if="f.isPk" class="badge badge--mono badge--pk">PRI</span>
            <span v-if="f.isAutoInc" class="badge badge--mono badge--sk">AUTO</span>
            <AppCheckbox
              v-if="f.nullable && rowModalMode !== 'view'"
              v-model="f.isNull"
              label="NULL"
              class="row-field__null"
            />
          </div>
          <AppInput
            v-model="f.value"
            :type="f.value.length > 80 || f.value.includes('\n') ? 'textarea' : 'text'"
            :rows="3"
            mono
            :placeholder="f.isNull ? 'NULL' : f.isAutoInc && rowModalMode === 'create' ? '留空由数据库自增生成' : ''"
            :disabled="rowModalSaving || rowModalMode === 'view' || f.isNull"
          />
        </div>
      </form>
      <template #footer>
        <AppButton variant="ghost" :disabled="rowModalSaving" @click="rowModalOpen = false">
          {{ rowModalMode === "view" ? "关闭" : "取消" }}
        </AppButton>
        <AppButton v-if="rowModalMode !== 'view'" type="submit" form="mysql-row-form" variant="primary" :loading="rowModalSaving">
          {{ rowModalMode === "create" ? "插入行" : "保存更改" }}
        </AppButton>
      </template>
    </AppModal>

    <!-- Export Data / SQL Dump Modal -->
    <AppModal
      v-model:open="exportOpen"
      :title="exportTargetTable ? `导出表 · ${exportTargetTable}` : `导出数据库 · ${selectedDb}`"
      :width="640"
    >
      <div class="row-modal-form">
        <div v-if="exportError" class="error-banner" role="alert">
          <AppIcon name="alert" :size="15" />
          <span>{{ exportError }}</span>
        </div>
        <AppField label="导出格式">
          <AppSegmented v-model="exportFormat" :options="EXPORT_FORMAT_OPTIONS" label="导出格式" @update:model-value="exportPreview = null" />
        </AppField>
        <AppField v-if="exportFormat === 'sql'" label="包含数据">
          <AppSwitch v-model="exportIncludeData" label="同时导出 INSERT 数据记录（关闭则仅导出表结构 DDL）" />
        </AppField>
        <AppField v-if="exportFormat !== 'sql' || exportIncludeData" label="每表最大行数">
          <AppNumberInput v-model="exportMaxRows" :min="1" :max="20000" />
        </AppField>
        <pre v-if="exportPreview" class="ddl-box export-preview mono">{{ exportPreview.content.slice(0, 6000) }}{{ exportPreview.content.length > 6000 ? '\n…（预览已截断，完整内容请下载或复制）' : '' }}</pre>
      </div>
      <template #footer>
        <AppButton variant="ghost" @click="exportOpen = false">关闭</AppButton>
        <AppButton :loading="exporting" @click="generateExport(false)">生成预览</AppButton>
        <AppButton v-if="exportPreview" icon="copy" @click="copyText(exportPreview.content, exportPreview.filename)">复制</AppButton>
        <AppButton variant="primary" icon="download" :loading="exporting" @click="exportPreview ? downloadExport(exportPreview) : generateExport(true)">
          下载文件
        </AppButton>
      </template>
    </AppModal>

    <!-- Mock Data Generator Modal -->
    <AppModal
      v-model:open="mockOpen"
      :title="`生成 Mock 数据 · ${selectedTable}`"
      :width="640"
      :close-on-overlay="!mockRunning"
      :close-on-esc="!mockRunning"
    >
      <form id="mysql-mock-form" class="row-modal-form" @submit.prevent="submitMockData">
        <div v-if="mockError" class="error-banner" role="alert">
          <AppIcon name="alert" :size="15" />
          <span>{{ mockError }}</span>
        </div>
        <AppField label="生成行数" required>
          <AppNumberInput v-model="mockCount" :min="1" :max="1000" :disabled="mockRunning" />
        </AppField>
        <div class="mock-rules">
          <div v-for="r in mockRules" :key="r.column" class="mock-rule-row">
            <div class="mock-rule-row__col">
              <span class="mono t-medium">{{ r.column }}</span>
              <span class="mono fs-xs t-3">{{ r.columnType }}</span>
            </div>
            <AppSelect v-model="r.kind" :options="MOCK_KINDS" size="sm" :label="`${r.column} 生成规则`" class="mock-rule-row__kind" :disabled="mockRunning" />
            <AppInput
              v-if="r.kind === 'enum'"
              v-model="r.values"
              size="sm"
              mono
              placeholder="逗号分隔枚举值"
              aria-label="枚举候选值"
              class="mock-rule-row__vals"
              :disabled="mockRunning"
            />
          </div>
        </div>
      </form>
      <template #footer>
        <AppButton variant="ghost" :disabled="mockRunning" @click="mockOpen = false">取消</AppButton>
        <AppButton type="submit" form="mysql-mock-form" variant="primary" icon="play" :loading="mockRunning">生成并插入</AppButton>
      </template>
    </AppModal>

    <!-- Add Column Modal -->
    <AppModal
      v-model:open="addColOpen"
      :title="`新增列 · ${selectedTable}`"
      :width="500"
      :close-on-overlay="!addColSaving"
      :close-on-esc="!addColSaving"
    >
      <form id="mysql-add-col-form" class="row-modal-form" @submit.prevent="submitAddColumn">
        <div v-if="addColError" class="error-banner" role="alert">
          <AppIcon name="alert" :size="15" />
          <span>{{ addColError }}</span>
        </div>
        <AppField label="列名" required>
          <AppInput v-model="addColForm.name" mono placeholder="status" :disabled="addColSaving" required autofocus />
        </AppField>
        <AppField label="数据类型" required>
          <AppInput v-model="addColForm.dataType" mono placeholder="VARCHAR(64) / INT / DECIMAL(10,2)" :disabled="addColSaving" required />
        </AppField>
        <AppField label="允许 NULL">
          <AppSwitch v-model="addColForm.nullable" label="NULLABLE" :disabled="addColSaving" />
        </AppField>
        <AppField label="默认值">
          <AppInput v-model="addColForm.default" mono placeholder="可选，如 active 或 CURRENT_TIMESTAMP" :disabled="addColSaving" />
        </AppField>
        <AppField label="位置">
          <AppSelect v-model="addColForm.after" :options="afterColOptions" label="列位置" :disabled="addColSaving" />
        </AppField>
        <AppField label="备注">
          <AppInput v-model="addColForm.comment" placeholder="可选" :disabled="addColSaving" />
        </AppField>
      </form>
      <template #footer>
        <AppButton variant="ghost" :disabled="addColSaving" @click="addColOpen = false">取消</AppButton>
        <AppButton type="submit" form="mysql-add-col-form" variant="primary" :loading="addColSaving">添加列</AppButton>
      </template>
    </AppModal>

    <!-- Object DDL Modal (Procedures / Functions / Triggers) -->
    <AppModal v-model:open="ddlModalOpen" :title="ddlModalTitle" :width="680">
      <pre class="ddl-box mono">{{ ddlModalLoading ? "正在加载定义…" : ddlModalContent }}</pre>
      <template #footer>
        <AppButton variant="ghost" @click="ddlModalOpen = false">关闭</AppButton>
        <AppButton icon="terminal" :disabled="!ddlModalContent" @click="sendDDLToConsole">在 SQL 编辑器打开</AppButton>
        <AppButton variant="primary" icon="copy" :disabled="!ddlModalContent" @click="copyText(ddlModalContent, ddlModalTitle)">复制 DDL</AppButton>
      </template>
    </AppModal>

    <!-- Create Database Modal -->
    <AppModal
      v-model:open="createDbOpen"
      title="新建数据库"
      :width="440"
      :close-on-overlay="!createDbSaving"
      :close-on-esc="!createDbSaving"
    >
      <form id="mysql-create-db-form" class="row-modal-form" @submit.prevent="submitCreateDb">
        <div v-if="createDbError" class="error-banner" role="alert">
          <AppIcon name="alert" :size="15" />
          <span>{{ createDbError }}</span>
        </div>
        <AppField label="数据库名称" required>
          <AppInput v-model="createDbForm.name" mono placeholder="app_db" :disabled="createDbSaving" required autofocus />
        </AppField>
        <AppField label="字符集">
          <AppInput v-model="createDbForm.charset" mono placeholder="utf8mb4" :disabled="createDbSaving" />
        </AppField>
        <AppField label="排序规则">
          <AppInput v-model="createDbForm.collation" mono placeholder="utf8mb4_unicode_ci" :disabled="createDbSaving" />
        </AppField>
      </form>
      <template #footer>
        <AppButton variant="ghost" :disabled="createDbSaving" @click="createDbOpen = false">取消</AppButton>
        <AppButton type="submit" form="mysql-create-db-form" variant="primary" :loading="createDbSaving">创建</AppButton>
      </template>
    </AppModal>
  </div>
</template>

<style scoped>
.mysql-summary {
  display: flex;
  align-items: center;
  gap: var(--s2);
  padding: var(--s1) var(--s2);
  border-radius: var(--r-sm);
  background: var(--bg);
  border: 1px solid var(--border-subtle);
  font-size: var(--fs-xs);
  color: var(--text-2);
  flex: none;
}

.mysql-summary__icon {
  color: var(--accent);
  flex: none;
}

.mysql-summary__text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.aurora-role-switch {
  flex: none;
  display: flex;
}

.aurora-role-switch :deep(.seg) {
  width: 100%;
}

.aurora-role-switch :deep(.seg__btn) {
  flex: 1;
}

.db-picker {
  display: flex;
  align-items: center;
  gap: var(--s1);
  flex: none;
}

.db-picker__select {
  flex: 1;
  min-width: 0;
}

.tree-group-head {
  margin-top: var(--s2);
}

.tree-group-head:first-child {
  margin-top: 0;
}

.tree-node {
  display: flex;
  flex-direction: column;
}

.tree-caret {
  display: inline-grid;
  place-items: center;
  width: 18px;
  height: 18px;
  border-radius: var(--r-xs);
  color: var(--text-3);
  flex: none;
}

.tree-caret:hover {
  background: var(--bg-hover);
  color: var(--text);
}

.tree-cols {
  display: flex;
  flex-direction: column;
  padding-inline-start: 24px;
  padding-block: 2px var(--s1);
  gap: 1px;
}

.tree-col-row {
  display: flex;
  align-items: center;
  gap: var(--s2);
  min-block-size: 22px;
  padding: 0 var(--s2);
  font-size: var(--fs-xs);
  color: var(--text-2);
}

.tree-col__pk {
  color: var(--accent);
  flex: none;
}

.tree-col__dot {
  width: 4px;
  height: 4px;
  margin-inline: 3px;
  border-radius: 50%;
  background: var(--border-control);
  flex: none;
}

.tree-col__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tree-col__type {
  color: var(--text-3);
  font-size: 11px;
  flex: none;
  max-width: 92px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mysql-table-row__icon {
  color: var(--text-3);
  flex: none;
}

.mysql-table-row.is-active .mysql-table-row__icon {
  color: var(--accent);
}

.mysql-table-row__count {
  font-size: var(--fs-xs);
  color: var(--text-3);
  font-variant-numeric: tabular-nums;
}

.mysql-mode-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--s2);
  flex: none;
  padding-block-end: var(--s3);
  margin-block-end: var(--s3);
  border-block-end: 1px solid var(--border-subtle);
}

.mysql-mode-bar__right {
  display: inline-flex;
  align-items: center;
  gap: var(--s2);
}

.badge--aurora {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  background: var(--accent-soft);
  color: var(--accent);
}

.badge--iam {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  background: var(--success-soft);
  color: var(--success);
}

.badge--warn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  background: var(--warning-soft);
  color: var(--warning);
}

.mysql-filter-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s2);
  flex: none;
  margin-block-end: var(--s3);
}

.filter-col {
  width: 150px;
}

.filter-op {
  width: 110px;
}

.filter-val {
  flex: 1;
  min-width: 160px;
}

.filter-sort {
  width: 148px;
}

.filter-dir {
  width: 82px;
}

.mysql-data-table {
  flex: 1;
  min-height: 0;
}

.data-cell {
  display: flex;
  align-items: center;
  min-block-size: 1.5rem;
  border-radius: var(--r-xs);
  padding: 0 2px;
  margin-inline: -2px;
}

.data-cell.is-editable {
  cursor: text;
}

.data-cell.is-dirty {
  background: var(--warning-soft);
  box-shadow: inset 0 0 0 1px color-mix(in oklab, var(--warning) 45%, transparent);
}

.data-cell__text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.inline-cell-edit {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 120px;
}

.inline-cell-edit__input {
  flex: 1;
  min-width: 0;
  height: 26px;
  padding: 0 var(--s2);
  border-radius: var(--r-xs);
  border: 1px solid var(--accent);
  background: var(--bg-field);
  color: var(--text);
  font-size: var(--fs-sm);
}

.inline-cell-edit__input:focus {
  outline: none;
  box-shadow: 0 0 0 2px var(--accent-soft);
}

.inline-null-btn {
  height: 24px;
  padding: 0 6px;
  border-radius: var(--r-xs);
  border: 1px solid var(--border);
  background: var(--bg-subtle);
  color: var(--text-3);
  font-size: 11px;
  flex: none;
}

.inline-null-btn.is-on {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--accent);
  font-weight: 600;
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

.fs-xs {
  font-size: var(--fs-xs);
}

.schema-panel,
.aurora-panel {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}

.schema-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: var(--s3);
  padding-inline-end: 2px;
}

.schema-section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s2);
  margin-top: var(--s2);
}

.schema-section-head:first-child {
  margin-top: 0;
}

.schema-section-title {
  font-size: var(--fs-xs);
  font-weight: 600;
  color: var(--text-2);
  letter-spacing: 0.02em;
}

.ddl-box {
  margin: 0;
  padding: var(--s3) var(--s4);
  border-radius: var(--r-md);
  border: 1px solid var(--border-subtle);
  background: var(--bg-subtle);
  font-size: var(--fs-xs);
  line-height: 1.6;
  color: var(--text);
  overflow-x: auto;
  white-space: pre;
  user-select: text;
}

.export-preview {
  max-height: 260px;
  overflow: auto;
}

.aurora-kv-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: var(--s3);
  margin: 0 0 var(--s4);
}

.aurora-kv {
  display: flex;
  flex-direction: column;
  gap: var(--s1);
  padding: var(--s3);
  border-radius: var(--r-md);
  border: 1px solid var(--border-subtle);
  background: var(--bg-subtle);
}

.aurora-kv dt {
  font-size: var(--fs-xs);
  color: var(--text-3);
}

.aurora-kv dd {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--text);
  overflow-wrap: anywhere;
  user-select: text;
}

.aurora-table {
  flex: 1;
  min-height: 0;
}

.row-modal-form {
  display: flex;
  flex-direction: column;
  gap: var(--s3);
}

.row-field {
  display: flex;
  flex-direction: column;
  gap: var(--s1);
}

.row-field__head {
  display: flex;
  align-items: center;
  gap: var(--s2);
  font-size: var(--fs-xs);
}

.row-field__name {
  font-weight: 600;
  color: var(--text);
}

.row-field__type {
  color: var(--text-3);
}

.row-field__null {
  margin-inline-start: auto;
}

.mock-rules {
  display: flex;
  flex-direction: column;
  gap: var(--s2);
  max-height: 320px;
  overflow-y: auto;
}

.mock-rule-row {
  display: flex;
  align-items: center;
  gap: var(--s2);
  padding: var(--s2);
  border-radius: var(--r-sm);
  background: var(--bg-subtle);
  border: 1px solid var(--border-subtle);
}

.mock-rule-row__col {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 120px;
}

.mock-rule-row__kind {
  width: 168px;
  flex: none;
}

.mock-rule-row__vals {
  width: 150px;
  flex: none;
}
</style>
