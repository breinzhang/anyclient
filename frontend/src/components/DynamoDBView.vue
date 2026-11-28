<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import AppButton from "./ui/AppButton.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppInput from "./ui/AppInput.vue";
import AppNumberInput from "./ui/AppNumberInput.vue";
import AppSegmented from "./ui/AppSegmented.vue";
import AppSelect, { type SelectOption } from "./ui/AppSelect.vue";
import AppTable, { type TableColumn } from "./ui/AppTable.vue";
import AppModal from "./ui/AppModal.vue";
import AppField from "./ui/AppField.vue";
import AppMenu from "./ui/AppMenu.vue";
import AppIcon from "./ui/AppIcon.vue";
import EmptyState from "./ui/EmptyState.vue";
import TransferBar from "./ui/TransferBar.vue";
import TablePagination from "./ui/TablePagination.vue";
import ConnSwitcher from "./ConnSwitcher.vue";
import ItemEditor, { type DynamoItem } from "./ItemEditor.vue";
import { useAnchoredMenu, type MenuItem } from "../lib/menu";
import { useSplitWidth } from "../lib/useSplitWidth";
import { toast, confirm } from "../lib/feedback";
import { attrDisplay, itemColumns } from "../lib/ddbfmt";
import { activeDDBConn, errMsg, openConnModal } from "../lib/state";
import { onDdbBatch } from "../lib/events";
import * as DDB from "../../bindings/github.com/brein/awstool/internal/ddb/service";
import * as ItemEdit from "../../bindings/github.com/brein/awstool/internal/itemedit/service";
import type {
  BatchGetResult,
  BatchWriteResult,
  FilterCondition,
  GsiSpec,
  KeyAttr,
  ScanResult,
  TableInfo,
} from "../../bindings/github.com/brein/awstool/internal/ddb/models";

const { width: listWidth, dragging: resizingList, onResizeStart, resetWidth } = useSplitWidth("dynamodb", 280);
const connName = computed(() => activeDDBConn.value?.name ?? "");

// ------------------------------------------------------------- tables
const tables = ref<string[]>([]);
const currentTable = ref("");
const tableInfo = ref<TableInfo | null>(null);
const loadingTables = ref(false);

async function loadTables() {
  if (!connName.value) {
    tables.value = [];
    return;
  }
  const conn = connName.value;
  loadingTables.value = true;
  try {
    const list = (await DDB.ListTables(conn)) ?? [];
    if (conn !== connName.value) return;
    tables.value = list;
    if (currentTable.value && !list.includes(currentTable.value)) selectTable("");
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    loadingTables.value = false;
  }
}

async function selectTable(name: string) {
  if (name === currentTable.value) return;
  currentTable.value = name;
  tableInfo.value = null;
  items.value = [];
  lastScannedCount.value = 0;
  nextToken.value = "";
  tokenStack.value = [];
  Object.assign(queryForm, { index: "", pkValue: "", skOp: "", skVal1: "", skVal2: "" });
  filters.value = [];
  if (!name) return;
  const conn = connName.value;
  const seq = ++loadSeq;
  try {
    const info = await DDB.DescribeTable(conn, name);
    if (seq !== loadSeq || name !== currentTable.value) return;
    tableInfo.value = info;
    if (scanMode.value === "scan") await reload();
  } catch (e) {
    if (seq === loadSeq) toast(errMsg(e), "error");
  }
}

watch(connName, () => {
  selectTable("");
  tableInfo.value = null;
  loadTables();
});
onMounted(loadTables);

// ------------------------------------------------------------- create / delete table
const createOpen = ref(false);
const creating = ref(false);
const KEY_TYPES: SelectOption[] = ["S", "N", "B"].map((v) => ({ label: v, value: v }));
const BILLING: SelectOption[] = [
  { label: "按需", value: "PAY_PER_REQUEST" },
  { label: "预置容量", value: "PROVISIONED" },
];
type GsiForm = { name: string; hashName: string; hashType: string; rangeName: string; rangeType: string };
const ctForm = reactive({
  name: "",
  hashName: "",
  hashType: "S",
  rangeName: "",
  rangeType: "S",
  billing: "PAY_PER_REQUEST",
  rcu: 5 as number | null,
  wcu: 5 as number | null,
  gsis: [] as GsiForm[],
});

function blankGsi(): GsiForm {
  return { name: "", hashName: "", hashType: "S", rangeName: "", rangeType: "S" };
}

function openCreateTable() {
  Object.assign(ctForm, {
    name: "",
    hashName: "",
    hashType: "S",
    rangeName: "",
    rangeType: "S",
    billing: "PAY_PER_REQUEST",
    rcu: 5,
    wcu: 5,
    gsis: [],
  });
  createOpen.value = true;
}

async function submitCreateTable() {
  if (!ctForm.name.trim() || !ctForm.hashName.trim()) {
    toast("表名和分区键必填", "error");
    return;
  }
  creating.value = true;
  try {
    const gsis: GsiSpec[] = ctForm.gsis
      .filter((g) => g.name && g.hashName)
      .map((g) => ({
        name: g.name,
        hashKey: { name: g.hashName, type: g.hashType } as KeyAttr,
        rangeKey: g.rangeName ? ({ name: g.rangeName, type: g.rangeType } as KeyAttr) : null,
      }));
    await DDB.CreateTable(
      connName.value,
      ctForm.name,
      { name: ctForm.hashName, type: ctForm.hashType } as KeyAttr,
      ctForm.rangeName ? ({ name: ctForm.rangeName, type: ctForm.rangeType } as KeyAttr) : null,
      ctForm.billing,
      ctForm.rcu ?? 0,
      ctForm.wcu ?? 0,
      gsis
    );
    toast(`已创建 ${ctForm.name}`);
    createOpen.value = false;
    await loadTables();
    await selectTable(ctForm.name);
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    creating.value = false;
  }
}

async function deleteTable(name: string) {
  const ok = await confirm({ title: `删除表 ${name}？`, message: "表中所有数据将一并删除。", confirmText: "删除" });
  if (!ok) return;
  try {
    await DDB.DeleteTable(connName.value, name);
    toast(`已删除 ${name}`);
    if (name === currentTable.value) selectTable("");
    await loadTables();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// ------------------------------------------------------------- items
type ScanMode = "scan" | "query";
const MODES: SelectOption[] = [
  { label: "Scan", value: "scan" },
  { label: "Query", value: "query" },
];
const scanMode = ref<ScanMode>("scan");
const DDB_PAGE_KEY = "anyclient.ddb.pageSize";
const PAGE_SIZES = [10, 25, 50, 100, 200];
const savedDdbPageSize = Number(localStorage.getItem(DDB_PAGE_KEY));
const pageSize = ref(PAGE_SIZES.includes(savedDdbPageSize) ? savedDdbPageSize : 25);
const items = ref<DynamoItem[]>([]);
const lastScannedCount = ref(0);
const loadingItems = ref(false);
const tokenStack = ref<string[]>([]); // tokens of the pages before this one
const currentPageToken = ref("");
const nextToken = ref("");
let loadSeq = 0;

const selected = ref<string[]>([]); // row keys of checked rows
const currentRowKey = ref<string | null>(null); // row last clicked

const queryForm = reactive({ index: "", pkValue: "", skOp: "", skVal1: "", skVal2: "" });

type FilterRow = {
  id: number;
  attr: string;
  type: string;
  op: string;
  value: string;
  value2: string;
};
let nextFilterId = 1;
const filters = ref<FilterRow[]>([]);
const attrListId = "ddb-filter-attr-suggestions";

const FILTER_TYPES: SelectOption[] = [
  { label: "String (S)", value: "S" },
  { label: "Number (N)", value: "N" },
  { label: "Bool (BOOL)", value: "BOOL" },
  { label: "Null (NULL)", value: "NULL" },
];
const FILTER_OPS: SelectOption[] = [
  { label: "=", value: "=" },
  { label: "≠", value: "<>" },
  { label: "<", value: "<" },
  { label: "≤", value: "<=" },
  { label: ">", value: ">" },
  { label: "≥", value: ">=" },
  { label: "between", value: "between" },
  { label: "begins_with", value: "begins_with" },
  { label: "contains", value: "contains" },
  { label: "not_contains", value: "not_contains" },
  { label: "exists", value: "exists" },
  { label: "not_exists", value: "not_exists" },
];
const BOOL_OPTIONS: SelectOption[] = [
  { label: "true", value: "true" },
  { label: "false", value: "false" },
];

function addFilter() {
  filters.value.push({ id: nextFilterId++, attr: "", type: "S", op: "=", value: "", value2: "" });
}

function removeFilter(index: number) {
  filters.value.splice(index, 1);
}

function onFilterTypeChange(f: FilterRow, nextType: string) {
  f.type = nextType;
  if (nextType === "BOOL" && f.value !== "true" && f.value !== "false") {
    f.value = "true";
  } else if (nextType === "NULL") {
    f.value = "";
    f.value2 = "";
  }
}

function onFilterOpChange(f: FilterRow, nextOp: string) {
  f.op = nextOp;
  if (nextOp !== "between") f.value2 = "";
}

function needsFilterValue(f: FilterRow): boolean {
  return f.op !== "exists" && f.op !== "not_exists" && f.type !== "NULL";
}

const hasSearchParams = computed(
  () =>
    queryForm.index !== "" ||
    queryForm.pkValue !== "" ||
    queryForm.skOp !== "" ||
    queryForm.skVal1 !== "" ||
    queryForm.skVal2 !== "" ||
    filters.value.length > 0
);

function resetSearch() {
  Object.assign(queryForm, { index: "", pkValue: "", skOp: "", skVal1: "", skVal2: "" });
  filters.value = [];
  if (scanMode.value === "scan") void reload();
}

const SK_OPS: SelectOption[] = [
  { label: "不限", value: "" },
  { label: "=", value: "=" },
  { label: "<", value: "<" },
  { label: "≤", value: "<=" },
  { label: ">", value: ">" },
  { label: "≥", value: ">=" },
  { label: "begins_with", value: "begins_with" },
  { label: "between", value: "between" },
];

const indexOptions = computed<SelectOption[]>(() => [
  { label: "基表", value: "" },
  ...(tableInfo.value?.gsis ?? []).map((g) => ({ label: `${g.name} (GSI)`, value: g.name })),
  ...(tableInfo.value?.lsis ?? []).map((l) => ({ label: `${l.name} (LSI)`, value: l.name })),
]);

const queryTarget = computed(() => {
  if (queryForm.index) {
    const idx =
      (tableInfo.value?.gsis ?? []).find((x) => x.name === queryForm.index) ??
      (tableInfo.value?.lsis ?? []).find((x) => x.name === queryForm.index);
    if (idx) return { pk: idx.hashKey, sk: idx.rangeKey };
  }
  if (tableInfo.value) return { pk: tableInfo.value.hashKey, sk: tableInfo.value.rangeKey };
  return null;
});

watch(
  () => queryForm.index,
  () => {
    if (!queryTarget.value?.sk) {
      queryForm.skOp = "";
      queryForm.skVal1 = "";
      queryForm.skVal2 = "";
    }
  }
);

const hashKeyName = computed(() => tableInfo.value?.hashKey.name ?? "");
const rangeKeyName = computed(() => tableInfo.value?.rangeKey?.name ?? "");

function keyOf(row: DynamoItem): DynamoItem {
  const out: DynamoItem = {};
  for (const k of [hashKeyName.value, rangeKeyName.value]) {
    if (k && row[k] !== undefined) out[k] = row[k];
  }
  return out;
}

const rowKey = (row: DynamoItem) => JSON.stringify(keyOf(row));

function buildActiveFilters(): FilterCondition[] | null {
  const out: FilterCondition[] = [];
  for (const f of filters.value) {
    const attr = f.attr.trim();
    if (!attr) continue;
    if (needsFilterValue(f) && f.value === "") {
      toast(`过滤条件「${attr}」缺少比较值`, "error");
      return null;
    }
    if (f.op === "between" && f.value2 === "") {
      toast(`过滤条件「${attr}」between 需要填写两个值`, "error");
      return null;
    }
    out.push({ attr, type: f.type, op: f.op, value: f.value, value2: f.value2 });
  }
  return out;
}

async function loadPage(token: string | null, resetStack: boolean) {
  const table = currentTable.value;
  if (!table || !connName.value) return;
  const querying = scanMode.value === "query";
  if (querying && !queryForm.pkValue) {
    toast("请输入分区键值", "error");
    return;
  }
  const activeFilters = buildActiveFilters();
  if (activeFilters === null) return;

  const seq = ++loadSeq;
  loadingItems.value = true;
  try {
    let res: ScanResult;
    if (querying) {
      const t = queryTarget.value;
      if (!t) return;
      res = await DDB.QueryItems(
        connName.value,
        table,
        queryForm.index,
        t.pk.name,
        t.pk.type,
        queryForm.pkValue,
        t.sk?.name ?? "",
        t.sk?.type ?? "",
        queryForm.skOp,
        queryForm.skVal1,
        queryForm.skVal2,
        activeFilters,
        pageSize.value,
        token ?? ""
      );
    } else {
      res = await DDB.ScanItems(connName.value, table, queryForm.index, activeFilters, pageSize.value, token ?? "");
    }
    if (seq !== loadSeq || table !== currentTable.value) return;
    items.value = (res.items ?? []) as DynamoItem[];
    lastScannedCount.value = res.scannedCount ?? items.value.length;
    nextToken.value = res.nextToken ?? "";
    currentPageToken.value = token ?? "";
    if (resetStack) tokenStack.value = [];
    selected.value = [];
  } catch (e) {
    if (seq === loadSeq) toast(errMsg(e), "error");
  } finally {
    if (seq === loadSeq) loadingItems.value = false;
  }
}

function onPageSizeChange(n: number) {
  pageSize.value = n;
  localStorage.setItem(DDB_PAGE_KEY, String(n));
  if (scanMode.value === "scan" || queryForm.pkValue !== "") {
    void reload();
  }
}

function reload() {
  return loadPage(null, true);
}

function nextPage() {
  if (!nextToken.value) return;
  tokenStack.value.push(currentPageToken.value);
  void loadPage(nextToken.value, false);
}

function prevPage() {
  const prev = tokenStack.value.pop();
  if (prev === undefined) return;
  void loadPage(prev, false);
}

const canPrev = computed(() => tokenStack.value.length > 0);
const canNext = computed(() => nextToken.value !== "");

// Scan is free to run; Query waits for a partition key value.
watch(scanMode, (m) => {
  selected.value = [];
  if (m === "scan") void reload();
});

// With no rows yet, the key attributes still name the columns.
const columnNames = computed(() => {
  const names = itemColumns(items.value, hashKeyName.value, rangeKeyName.value);
  if (names.length) return names;
  return [hashKeyName.value, rangeKeyName.value].filter(Boolean);
});

const columns = computed<TableColumn<DynamoItem>[]>(() =>
  columnNames.value.map((name, i) => ({
    key: name,
    title: name,
    mono: true,
    sortable: true,
    // The partition key leads and stays pinned; key attributes read darker.
    sticky: i === 0,
    primary: name === hashKeyName.value || name === rangeKeyName.value,
    minWidth: i === 0 ? "120px" : "112px",
    sortValue: (row: DynamoItem) => attrDisplay(row[name]),
  }))
);

const selectedCount = computed(() => selected.value.length);

function onRowClick(row: DynamoItem) {
  currentRowKey.value = rowKey(row);
}

// ------------------------------------------------------------- menus
const { open: tableMenuOpen, anchor: tableMenuAnchor, toggle: toggleTableMenu } = useAnchoredMenu();
const { open: listMenuOpen, anchor: listMenuAnchor, toggle: toggleListMenu } = useAnchoredMenu();
const listMenuTable = ref("");
const { open: itemMenuOpen, anchor: itemMenuAnchor, toggle: toggleItemMenu } = useAnchoredMenu();
const menuRow = ref<DynamoItem | null>(null);

const tableMenuItems = computed<MenuItem[]>(() => [
  { label: "刷新", icon: "refresh", onSelect: () => void reload() },
  {
    label: "查询方式",
    checked: false,
    children: MODES.map((m) => ({ label: m.label, checked: scanMode.value === m.value, onSelect: () => (scanMode.value = m.value as ScanMode) })),
  },
  { label: "批量导入…", icon: "upload", separator: true, onSelect: () => (importOpen.value = true) },
  { label: "批量查询主键…", icon: "search", onSelect: () => (batchGetOpen.value = true) },
  {
    label: "删除表…",
    icon: "trash",
    separator: true,
    onSelect: () => void deleteTable(currentTable.value),
  },
]);

const listMenuItems = computed<MenuItem[]>(() => [
  { label: "删除表…", icon: "trash", onSelect: () => void deleteTable(listMenuTable.value) },
]);

const itemMenuItems = computed<MenuItem[]>(() => [
  { label: "查看 / 编辑", icon: "pen", onSelect: () => menuRow.value && openEditor(menuRow.value, "edit") },
  { label: "删除…", icon: "trash", separator: true, onSelect: () => menuRow.value && void deleteItem(menuRow.value) },
]);

// ------------------------------------------------------------- editor
const editorOpen = ref(false);
const editorItem = ref<DynamoItem | null>(null);
const editorMode = ref<"create" | "edit">("create");

function openEditor(item: DynamoItem | null, mode: "create" | "edit") {
  editorItem.value = item ? (JSON.parse(JSON.stringify(item)) as DynamoItem) : null;
  editorMode.value = mode;
  editorOpen.value = true;
}

function onSaved() {
  editorOpen.value = false;
  void reload();
}

async function deleteItem(row: DynamoItem) {
  const ok = await confirm({ title: "删除这条数据？", message: keyText(row), confirmText: "删除" });
  if (!ok) return;
  try {
    await DDB.DeleteItem(connName.value, currentTable.value, keyOf(row));
    toast("已删除");
    void reload();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

function keyText(row: DynamoItem): string {
  return Object.entries(keyOf(row))
    .map(([k, v]) => `${k} = ${attrDisplay(v)}`)
    .join(", ");
}

const keyedItems = computed(() => {
  const m = new Map<string, DynamoItem>();
  for (const it of items.value) m.set(rowKey(it), it);
  return m;
});

async function deleteSelected() {
  const keys = selected.value.map((k) => keyedItems.value.get(k)).filter((x): x is DynamoItem => !!x);
  if (keys.length === 0) return;
  const ok = await confirm({ title: `删除选中的 ${keys.length} 条数据？`, confirmText: "删除" });
  if (!ok) return;
  Object.assign(batchProgress, { done: 0, total: 0, active: true });
  try {
    const res = await DDB.BatchWriteItems(connName.value, currentTable.value, [], keys.map(keyOf));
    showBatchResult(res, `已删除 ${res.processed} 条`);
    void reload();
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    batchProgress.active = false;
  }
}

function showBatchResult(res: BatchWriteResult, okMsg: string) {
  if (!res.errors?.length && !res.unprocessed?.length) {
    toast(okMsg);
    return;
  }
  const lines = [okMsg, ...(res.errors ?? [])];
  if (res.unprocessed?.length) lines.push(`未处理 ${res.unprocessed.length} 条`);
  toast(lines.join("\n"), "error");
}

// ------------------------------------------------------------- batch import
const importOpen = ref(false);
const importText = ref("");
const importParsed = ref<DynamoItem[]>([]);
const importError = ref("");
const parsing = ref(false);
const batchBusy = ref(false);

// A fresh modal means a fresh parse, so the import button only ever sends what was validated.
watch(importOpen, (v) => {
  if (v) {
    importParsed.value = [];
    importError.value = "";
  }
});

async function parseImport() {
  parsing.value = true;
  importError.value = "";
  importParsed.value = [];
  try {
    const parsed = await ItemEdit.ParseItemLines(importText.value);
    importParsed.value = (parsed ?? []) as DynamoItem[];
    if (importParsed.value.length === 0) importError.value = "没有可导入的行";
  } catch (e) {
    importError.value = errMsg(e);
  } finally {
    parsing.value = false;
  }
}

async function runImport() {
  if (importParsed.value.length === 0) return;
  batchBusy.value = true;
  Object.assign(batchProgress, { done: 0, total: 0, active: true });
  try {
    const res = await DDB.BatchWriteItems(connName.value, currentTable.value, importParsed.value, []);
    showBatchResult(res, `已导入 ${res.processed} 条`);
    importOpen.value = false;
    void reload();
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    batchBusy.value = false;
    batchProgress.active = false;
  }
}

// ------------------------------------------------------------- batch get
const batchGetOpen = ref(false);
const batchGetText = ref("");
const batchGetResult = ref<BatchGetResult | null>(null);
const batchGetLoading = ref(false);

async function runBatchGet() {
  batchGetLoading.value = true;
  try {
    const keys = (await ItemEdit.ParseItemLines(batchGetText.value)) ?? [];
    if (keys.length === 0) {
      toast("没有可查询的主键", "error");
      return;
    }
    batchGetResult.value = await DDB.BatchGetItems(connName.value, currentTable.value, keys as DynamoItem[]);
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    batchGetLoading.value = false;
  }
}

const batchGetRows = computed<DynamoItem[]>(() => (batchGetResult.value?.items ?? []) as DynamoItem[]);

// ------------------------------------------------------------- progress
const batchProgress = reactive({ done: 0, total: 0, active: false });

const offBatch = onDdbBatch((p) => {
  batchProgress.done = p.done;
  batchProgress.total = p.total;
});
onUnmounted(offBatch);

const batchPercent = computed(() =>
  batchProgress.total > 0 ? (batchProgress.done / batchProgress.total) * 100 : 0
);
</script>

<template>
  <div v-if="!connName" class="view--empty">
    <EmptyState icon="link" title="未配置连接">
      <AppButton variant="primary" icon="plus" @click="openConnModal('dynamodb')">新建连接</AppButton>
    </EmptyState>
  </div>

  <div v-else class="view" :style="{ '--list-w': `${listWidth}px` }">
    <aside class="view__list">
      <header class="list-head">
        <ConnSwitcher service="dynamodb" />
        <AppIconButton icon="refresh" label="刷新" size="sm" class="reveal" :loading="loadingTables" @click="loadTables" />
        <AppIconButton icon="plus" label="创建表" size="sm" @click="openCreateTable" />
      </header>
      <div class="list-body">
        <EmptyState v-if="tables.length === 0 && !loadingTables" icon="database" title="没有表" compact>
          <AppButton size="sm" @click="openCreateTable">创建表</AppButton>
        </EmptyState>
        <div
          v-for="t in tables"
          :key="t"
          class="list-row reveal-host"
          :class="{ 'is-active': t === currentTable }"
          @click="selectTable(t)"
        >
          <span class="list-row__label" :title="t">{{ t }}</span>
          <span class="row-tail">
            <AppIconButton
              icon="more"
              label="表操作"
              size="sm"
              class="reveal"
              @click="listMenuTable = t; toggleListMenu($event)"
            />
          </span>
        </div>
      </div>
    </aside>
    <div
      class="view__resizer"
      :class="{ 'is-dragging': resizingList }"
      title="拖拽调整侧边栏宽度，双击重置"
      @pointerdown="onResizeStart"
      @dblclick="resetWidth"
    />

    <main class="view__detail">
      <template v-if="currentTable">
        <header class="detail-head">
          <h1 class="detail-head__title t-title">{{ currentTable }}</h1>

          <!-- Selection swaps the header's actions for batch ones. -->
          <template v-if="selectedCount > 0">
            <span class="sel-count">已选 {{ selectedCount }} 条</span>
            <AppButton variant="ghost" size="sm" @click="selected = []">取消</AppButton>
            <AppButton size="sm" icon="trash" @click="deleteSelected">删除</AppButton>
          </template>
          <template v-else>
            <AppIconButton icon="more" label="更多" @click="toggleTableMenu($event)" />
            <AppButton variant="primary" icon="plus" @click="openEditor(null, 'create')">新建条目</AppButton>
          </template>
        </header>

        <section class="search-panel" aria-label="检索条件">
          <div class="search-panel__bar">
            <AppSegmented v-model="scanMode" :options="MODES" label="查询方式" />
            <AppSelect v-if="indexOptions.length > 1" v-model="queryForm.index" :options="indexOptions" size="sm" class="search-panel__index" label="索引" />
            <div class="search-panel__actions">
              <AppButton variant="ghost" size="sm" icon="plus" @click="addFilter">添加条件</AppButton>
              <AppButton v-if="hasSearchParams" variant="ghost" size="sm" @click="resetSearch">重置</AppButton>
              <AppButton variant="primary" size="sm" icon="search" :loading="loadingItems" @click="reload">
                {{ scanMode === "query" ? "查询" : "扫描" }}
              </AppButton>
            </div>
          </div>

          <div v-if="scanMode === 'query' && queryTarget" class="search-panel__keys">
            <div class="cond-row">
              <span class="cond-badge cond-badge--pk">分区键</span>
              <span class="cond-key mono" :title="`${queryTarget.pk.name} (${queryTarget.pk.type})`">
                {{ queryTarget.pk.name }}
                <span class="cond-key__type">{{ queryTarget.pk.type }}</span>
              </span>
              <span class="cond-eq mono">=</span>
              <AppInput
                v-model="queryForm.pkValue"
                class="cond-val"
                size="sm"
                mono
                :placeholder="`输入 ${queryTarget.pk.name} 值（必填）`"
                aria-label="分区键值"
                @enter="reload"
              />
            </div>

            <div v-if="queryTarget.sk" class="cond-row">
              <span class="cond-badge cond-badge--sk">排序键</span>
              <span class="cond-key mono" :title="`${queryTarget.sk.name} (${queryTarget.sk.type})`">
                {{ queryTarget.sk.name }}
                <span class="cond-key__type">{{ queryTarget.sk.type }}</span>
              </span>
              <AppSelect v-model="queryForm.skOp" :options="SK_OPS" size="sm" class="cond-op" label="排序键条件" />
              <div v-if="queryForm.skOp === 'between'" class="cond-between">
                <AppInput v-model="queryForm.skVal1" size="sm" mono placeholder="下限 ≥" aria-label="排序键下限" @enter="reload" />
                <span class="cond-sep">~</span>
                <AppInput v-model="queryForm.skVal2" size="sm" mono placeholder="上限 ≤" aria-label="排序键上限" @enter="reload" />
              </div>
              <AppInput
                v-else-if="queryForm.skOp"
                v-model="queryForm.skVal1"
                class="cond-val"
                size="sm"
                mono
                :placeholder="`输入 ${queryTarget.sk.name} 值`"
                aria-label="排序键值"
                @enter="reload"
              />
              <span v-else class="cond-placeholder">不限制排序键</span>
            </div>
          </div>

          <div v-if="filters.length > 0" class="search-panel__filters">
            <datalist :id="attrListId">
              <option v-for="colName in columnNames" :key="colName" :value="colName" />
            </datalist>
            <div v-for="(f, idx) in filters" :key="f.id" class="cond-row cond-row--filter">
              <span class="cond-badge">{{ idx === 0 ? "过滤" : "AND" }}</span>
              <AppInput
                v-model="f.attr"
                size="sm"
                mono
                class="cond-attr"
                placeholder="属性名"
                :list="attrListId"
                aria-label="过滤属性名"
                @enter="reload"
              />
              <AppSelect
                :model-value="f.type"
                :options="FILTER_TYPES"
                size="sm"
                class="cond-type"
                label="属性类型"
                @update:model-value="(v: string) => onFilterTypeChange(f, v)"
              />
              <AppSelect
                :model-value="f.op"
                :options="FILTER_OPS"
                size="sm"
                class="cond-op"
                label="比较符"
                @update:model-value="(v: string) => onFilterOpChange(f, v)"
              />
              <span v-if="!needsFilterValue(f)" class="cond-placeholder">无需填写比较值</span>
              <AppSelect
                v-else-if="f.type === 'BOOL'"
                v-model="f.value"
                :options="BOOL_OPTIONS"
                size="sm"
                class="cond-val"
                label="布尔值"
              />
              <div v-else-if="f.op === 'between'" class="cond-between">
                <AppInput v-model="f.value" size="sm" mono placeholder="起始值" aria-label="起始值" @enter="reload" />
                <span class="cond-sep">~</span>
                <AppInput v-model="f.value2" size="sm" mono placeholder="结束值" aria-label="结束值" @enter="reload" />
              </div>
              <AppInput
                v-else
                v-model="f.value"
                size="sm"
                mono
                class="cond-val"
                placeholder="比较值"
                aria-label="过滤比较值"
                @enter="reload"
              />
              <AppIconButton icon="x" label="删除条件" size="sm" @click="removeFilter(idx)" />
            </div>
          </div>
        </section>

        <AppTable
          class="grow"
          v-model:selected="selected"
          :columns="columns"
          :rows="items"
          :row-key="rowKey"
          :loading="loadingItems"
          :current="currentRowKey"
          selectable
          :label="currentTable"
          @row-click="onRowClick"
          @row-open="(row: DynamoItem) => openEditor(row, 'edit')"
        >
          <template
            v-for="c in columns"
            :key="c.key"
            #[`cell-${c.key}`]="{ row }"
          >
            <span class="cell" :title="attrDisplay(row[c.key], 400)">{{ attrDisplay(row[c.key], 120) }}</span>
          </template>
          <template #empty>
            <EmptyState icon="database" :title="scanMode === 'query' ? '没有匹配的数据' : '没有数据'">
              <AppButton v-if="scanMode === 'scan'" variant="primary" size="sm" icon="plus" @click="openEditor(null, 'create')">
                新建条目
              </AppButton>
            </EmptyState>
          </template>
          <template #actions="{ row }">
            <AppIconButton icon="more" label="数据操作" size="sm" @click="menuRow = row; toggleItemMenu($event)" />
          </template>
        </AppTable>

        <TablePagination
          :page-size="pageSize"
          :page-size-options="PAGE_SIZES"
          :page="tokenStack.length + 1"
          :row-count="items.length"
          :extra-info="lastScannedCount !== items.length ? `已扫描 ${lastScannedCount} 条` : ''"
          :can-prev="canPrev"
          :can-next="canNext"
          :loading="loadingItems"
          @update:page-size="onPageSizeChange"
          @prev="prevPage"
          @next="nextPage"
        />
      </template>

      <div v-else class="detail-empty">
        <EmptyState icon="database" title="未选择表" />
      </div>
    </main>
  </div>

  <!-- menus -->
  <AppMenu v-model:open="tableMenuOpen" :anchor="tableMenuAnchor" :items="tableMenuItems" />
  <AppMenu v-model:open="listMenuOpen" :anchor="listMenuAnchor" :items="listMenuItems" />
  <AppMenu v-model:open="itemMenuOpen" :anchor="itemMenuAnchor" :items="itemMenuItems" />

  <!-- item editor -->
  <ItemEditor
    v-model:open="editorOpen"
    :conn-name="connName"
    :table="currentTable"
    :table-info="tableInfo"
    :item="editorItem"
    :mode="editorMode"
    @saved="onSaved"
  />

  <!-- create table -->
  <AppModal v-model:open="createOpen" title="创建表" :width="800" :close-on-overlay="!creating" :close-on-esc="!creating">
    <div class="ct">
      <AppField label="表名">
        <AppInput v-model="ctForm.name" placeholder="users" :disabled="creating" autofocus />
      </AppField>
      <AppField label="分区键">
        <AppInput v-model="ctForm.hashName" placeholder="属性名" class="grow" :disabled="creating" />
        <AppSelect v-model="ctForm.hashType" :options="KEY_TYPES" class="ct__type" label="分区键类型" :disabled="creating" />
      </AppField>
      <AppField label="排序键">
        <AppInput v-model="ctForm.rangeName" placeholder="属性名" class="grow" :disabled="creating" />
        <AppSelect v-model="ctForm.rangeType" :options="KEY_TYPES" class="ct__type" label="排序键类型" :disabled="creating" />
      </AppField>
      <AppField label="计费模式">
        <AppSegmented v-model="ctForm.billing" :options="BILLING" label="计费模式" :disabled="creating" />
        <template v-if="ctForm.billing === 'PROVISIONED'">
          <span class="ct__unit t-2">RCU</span>
          <AppNumberInput v-model="ctForm.rcu" :min="1" class="ct__num" label="RCU" :disabled="creating" />
          <span class="ct__unit t-2">WCU</span>
          <AppNumberInput v-model="ctForm.wcu" :min="1" class="ct__num" label="WCU" :disabled="creating" />
        </template>
      </AppField>

      <div class="ct__gsi">
        <div class="ct__gsi-head">
          <span class="ct__gsi-title">全局二级索引</span>
          <AppIconButton icon="plus" label="添加索引" size="sm" :disabled="creating" @click="ctForm.gsis.push(blankGsi())" />
        </div>
        <div v-for="(g, i) in ctForm.gsis" :key="i" class="ct__gsi-row reveal-host">
          <AppInput v-model="g.name" placeholder="索引名" class="ct__gsi-name" :disabled="creating" />
          <AppInput v-model="g.hashName" placeholder="分区键" class="grow" :disabled="creating" />
          <AppSelect v-model="g.hashType" :options="KEY_TYPES" class="ct__type-sm" label="分区键类型" :disabled="creating" />
          <AppInput v-model="g.rangeName" placeholder="排序键" class="grow" :disabled="creating" />
          <AppSelect v-model="g.rangeType" :options="KEY_TYPES" class="ct__type-sm" label="排序键类型" :disabled="creating" />
          <AppIconButton
            icon="x"
            label="移除索引"
            size="sm"
            class="reveal"
            :disabled="creating"
            @click="ctForm.gsis.splice(i, 1)"
          />
        </div>
      </div>
    </div>
    <template #footer>
      <AppButton :disabled="creating" @click="createOpen = false">取消</AppButton>
      <AppButton variant="primary" :loading="creating" @click="submitCreateTable">创建</AppButton>
    </template>
  </AppModal>

  <!-- batch import -->
  <AppModal v-model:open="importOpen" title="批量导入" :width="720" :close-on-overlay="!batchBusy" :close-on-esc="!batchBusy">
    <AppInput
      v-model="importText"
      type="textarea"
      :rows="14"
      mono
      class="import"
      placeholder='{"id":"1","age":30}'
      aria-label="导入内容"
      autofocus
    />
    <template #footer>
      <p v-if="importError" class="error-line"><AppIcon name="alert" :size="16" />{{ importError }}</p>
      <AppButton @click="importOpen = false">取消</AppButton>
      <AppButton :loading="parsing" @click="parseImport">校验解析</AppButton>
      <AppButton variant="primary" :disabled="importParsed.length === 0" :loading="batchBusy" @click="runImport">
        导入{{ importParsed.length ? ` ${importParsed.length} 条` : "" }}
      </AppButton>
    </template>
  </AppModal>

  <!-- batch get -->
  <AppModal v-model:open="batchGetOpen" title="批量查询主键" :width="800">
    <div class="batch-get">
      <AppInput
        v-model="batchGetText"
        type="textarea"
        :rows="5"
        mono
        placeholder='{"id":"1"}'
        aria-label="主键列表"
        autofocus
      />
      <template v-if="batchGetResult">
        <p class="batch-get__summary">
          命中 {{ batchGetRows.length }} 条 · 未找到 {{ batchGetResult.missingKeys?.length ?? 0 }} 条
        </p>
        <AppTable
          class="batch-get__table"
          :columns="columns"
          :rows="batchGetRows"
          :row-key="(r: DynamoItem) => JSON.stringify(r)"
          :label="currentTable"
        >
          <template
            v-for="c in columns"
            :key="c.key"
            #[`cell-${c.key}`]="{ row }"
          >
            <span class="cell" :title="attrDisplay(row[c.key], 400)">{{ attrDisplay(row[c.key], 120) }}</span>
          </template>
        </AppTable>
      </template>
    </div>
    <template #footer>
      <AppButton @click="batchGetOpen = false">关闭</AppButton>
      <AppButton variant="primary" :loading="batchGetLoading" @click="runBatchGet">查询</AppButton>
    </template>
  </AppModal>

  <TransferBar
    v-if="batchProgress.active && batchProgress.total > 0"
    :label="`批量处理 ${batchProgress.done}/${batchProgress.total}`"
    :value="batchPercent"
  />
</template>

<style scoped>
.grow {
  flex: 1;
  min-height: 0;
}

.cell {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
}

.sel-count {
  font-size: 14px;
  color: var(--text-2);
  margin-right: var(--s2);
}

.search-panel {
  display: flex;
  flex-direction: column;
  gap: var(--s3);
  flex: none;
  padding: var(--s3) var(--s4);
  margin-bottom: var(--s4);
  background: var(--bg-sidebar);
  border: 1px solid var(--hairline);
  border-radius: var(--r-md);
}

.search-panel__bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s3);
}

.search-panel__index {
  width: 210px;
  flex: none;
}

.search-panel__actions {
  display: flex;
  align-items: center;
  gap: var(--s2);
  margin-left: auto;
}

.search-panel__keys,
.search-panel__filters {
  display: flex;
  flex-direction: column;
  gap: var(--s2);
  padding-top: var(--s2);
  border-top: 1px solid var(--hairline);
}

.cond-row {
  display: flex;
  align-items: center;
  gap: var(--s2);
  min-width: 0;
}

.cond-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 56px;
  height: 24px;
  flex: none;
  border-radius: var(--r-sm);
  background: var(--bg-active);
  color: var(--text-2);
  font-size: 12px;
  font-weight: 500;
}

.cond-badge--pk {
  background: var(--accent-soft);
  color: var(--accent);
}

.cond-badge--sk {
  background: var(--bg-fill);
  color: var(--text);
  border: 1px solid var(--hairline);
}

.cond-key {
  display: inline-flex;
  align-items: center;
  gap: var(--s2);
  width: 180px;
  flex: none;
  height: var(--control-h-sm);
  padding: 0 var(--s3);
  border-radius: var(--r-sm);
  background: var(--bg);
  border: 1px solid var(--hairline);
  font-size: 13px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cond-key__type {
  margin-left: auto;
  font-size: 11px;
  color: var(--text-2);
}

.cond-eq {
  width: 124px;
  flex: none;
  text-align: center;
  color: var(--text-2);
}

.cond-attr {
  width: 180px;
  flex: none;
}

.cond-type {
  width: 124px;
  flex: none;
}

.cond-op {
  width: 124px;
  flex: none;
}

.cond-val {
  flex: 1;
  min-width: 140px;
}

.cond-between {
  display: flex;
  align-items: center;
  gap: var(--s2);
  flex: 1;
  min-width: 220px;
}

.cond-sep {
  color: var(--text-2);
  flex: none;
}

.cond-placeholder {
  flex: 1;
  font-size: 13px;
  color: var(--text-2);
  padding-left: var(--s2);
}

.ct {
  display: flex;
  flex-direction: column;
  gap: var(--s5);
}

.ct__type {
  width: 104px;
  flex: none;
}

.ct__type-sm {
  width: 80px;
  flex: none;
}

.ct__unit {
  padding-left: var(--s2);
  white-space: nowrap;
}

.ct__num {
  width: 104px;
  flex: none;
}

.ct__gsi {
  display: flex;
  flex-direction: column;
  gap: var(--s3);
}

.ct__gsi-head {
  display: flex;
  align-items: center;
  gap: var(--s3);
  height: var(--control-h-sm);
}

.ct__gsi-title {
  flex: 1;
  font-size: 14px;
  line-height: 20px;
  color: var(--text-2);
}

.ct__gsi-row {
  display: flex;
  align-items: center;
  gap: var(--s2);
}

.ct__gsi-name {
  width: 176px;
  flex: none;
}

.import :deep(textarea) {
  min-height: 376px;
}

.batch-get {
  display: flex;
  flex-direction: column;
  gap: var(--s5);
}

.batch-get__summary {
  font: var(--text-body);
  font-weight: 500;
}

.batch-get__table {
  max-height: 320px;
}
</style>
