<script setup lang="ts">
import { computed, h, onMounted, reactive, ref, watch } from "vue";
import {
  NAlert,
  NButton,
  NDataTable,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NModal,
  NPopconfirm,
  NProgress,
  NRadioButton,
  NRadioGroup,
  NSelect,
  NSpace,
  NTag,
  useDialog,
  useMessage,
  type DataTableColumns,
} from "naive-ui";
import * as DDB from "../../bindings/github.com/brein/awstool/internal/ddb/service";
import * as ItemEdit from "../../bindings/github.com/brein/awstool/internal/itemedit/service";
import type {
  KeyAttr,
  ScanResult,
  TableInfo,
  BatchWriteResult,
  BatchGetResult,
} from "../../bindings/github.com/brein/awstool/internal/ddb/models";
import { attrDisplay, itemColumns, keyDisplay } from "../lib/ddbfmt";
import { activeDDBConn, activateDDBConn, ddbConns, errMsg, refreshConns } from "../lib/state";
import { onDdbBatch } from "../lib/events";
import ItemEditor, { type DynamoItem } from "./ItemEditor.vue";
import EmptyState from "./EmptyState.vue";
import AwsConnModal from "./AwsConnModal.vue";

const message = useMessage();
const dialog = useDialog();

const connName = computed(() => activeDDBConn.value?.name ?? "");
const connOptions = computed(() =>
  ddbConns.value.map((c) => ({ label: c.name, value: c.name }))
);
const connManageShow = ref(false);
const connTesting = ref(false);

async function testConn() {
  if (!activeDDBConn.value) return;
  connTesting.value = true;
  try {
    const res = await DDB.TestConn(activeDDBConn.value);
    message.success(`连接正常：${res.tables} 个表 · ${res.elapsedMs}ms`);
  } catch (e) {
    message.error(`连接失败: ${errMsg(e)}`);
  } finally {
    connTesting.value = false;
  }
}

// ------------------------------------------------------------- table list
const tables = ref<string[]>([]);
const currentTable = ref<string>("");
const tableInfo = ref<TableInfo | null>(null);
const loadingTables = ref(false);

async function loadTables() {
  if (!connName.value) {
    tables.value = [];
    return;
  }
  loadingTables.value = true;
  try {
    tables.value = (await DDB.ListTables(connName.value)) ?? [];
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    loadingTables.value = false;
  }
}

async function selectTable(name: string) {
  currentTable.value = name;
  tableInfo.value = null;
  items.value = [];
  if (!name || !connName.value) return;
  try {
    tableInfo.value = await DDB.DescribeTable(connName.value, name);
    await reload();
  } catch (e) {
    message.error(errMsg(e));
  }
}

watch(connName, () => {
  currentTable.value = "";
  tableInfo.value = null;
  items.value = [];
  loadTables();
});
onMounted(loadTables);

// create / delete table
const showCreateTable = ref(false);
const creating = ref(false);
const keyTypeOptions = ["S", "N", "B"].map((v) => ({ label: v, value: v }));
const ctForm = reactive({
  name: "",
  hashName: "",
  hashType: "S",
  rangeName: "",
  rangeType: "S",
  billing: "PAY_PER_REQUEST",
  rcu: 5,
  wcu: 5,
  gsis: [] as { name: string; hashName: string; hashType: string; rangeName: string; rangeType: string }[],
});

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
  showCreateTable.value = true;
}

async function submitCreateTable() {
  if (!ctForm.name || !ctForm.hashName) {
    message.error("表名和分区键必填");
    return;
  }
  creating.value = true;
  try {
    const gsis = ctForm.gsis
      .filter((g) => g.name && g.hashName)
      .map((g) => ({
        name: g.name,
        hashKey: { name: g.hashName, type: g.hashType } as KeyAttr,
        rangeKey:
          g.rangeName ? ({ name: g.rangeName, type: g.rangeType } as KeyAttr) : null,
      }));
    await DDB.CreateTable(
      connName.value,
      ctForm.name,
      { name: ctForm.hashName, type: ctForm.hashType } as KeyAttr,
      ctForm.rangeName
        ? ({ name: ctForm.rangeName, type: ctForm.rangeType } as KeyAttr)
        : null,
      ctForm.billing,
      ctForm.rcu,
      ctForm.wcu,
      gsis
    );
    message.success(`表 ${ctForm.name} 创建成功`);
    showCreateTable.value = false;
    await loadTables();
    await selectTable(ctForm.name);
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    creating.value = false;
  }
}

function deleteCurrentTable() {
  const name = currentTable.value;
  if (!name) return;
  DDB.DeleteTable(connName.value, name)
    .then(() => {
      message.success(`表 ${name} 已删除`);
      currentTable.value = "";
      tableInfo.value = null;
      items.value = [];
      loadTables();
    })
    .catch((e) => message.error(errMsg(e)));
}

// ------------------------------------------------------------- item list
type ScanMode = "scan" | "query";
const scanMode = ref<ScanMode>("scan");
const pageSize = ref(25);
const items = ref<DynamoItem[]>([]);
const loadingItems = ref(false);
const tokenStack = ref<string[]>([]); // previous page tokens
const nextToken = ref("");
const selectedKeys = ref<DynamoItem[]>([]);

const queryForm = reactive({
  index: "",
  pkValue: "",
  skOp: "",
  skVal1: "",
  skVal2: "",
});

const skOpOptions = [
  { label: "无", value: "" },
  { label: "=", value: "=" },
  { label: "<", value: "<" },
  { label: "<=", value: "<=" },
  { label: ">", value: ">" },
  { label: ">=", value: ">=" },
  { label: "begins_with", value: "begins_with" },
  { label: "BETWEEN", value: "between" },
];

const indexOptions = computed(() => [
  { label: "基表", value: "" },
  ...(tableInfo.value?.gsis ?? []).map((g) => ({ label: `GSI: ${g.name}`, value: g.name })),
]);

const queryTarget = computed(() => {
  if (scanMode.value !== "query") return null;
  if (queryForm.index) {
    const g = (tableInfo.value?.gsis ?? []).find((x) => x.name === queryForm.index);
    if (g) return { pk: g.hashKey, sk: g.rangeKey };
  }
  if (tableInfo.value) return { pk: tableInfo.value.hashKey, sk: tableInfo.value.rangeKey };
  return null;
});

async function reload() {
  selectedKeys.value = [];
  checkedRowKeys.value = [];
  await loadPage(null, true);
}

async function loadPage(token: string | null, resetStack: boolean) {
  if (!currentTable.value) return;
  loadingItems.value = true;
  try {
    let res: ScanResult;
    if (scanMode.value === "query") {
      const t = queryTarget.value;
      if (!t) return;
      if (!queryForm.pkValue) {
        message.warning("请输入分区键值");
        return;
      }
      res = await DDB.QueryItems(
        connName.value,
        currentTable.value,
        queryForm.index,
        t.pk.name,
        t.pk.type,
        queryForm.pkValue,
        t.sk?.name ?? "",
        t.sk?.type ?? "",
        queryForm.skOp,
        queryForm.skVal1,
        queryForm.skVal2,
        pageSize.value,
        token ?? ""
      );
    } else {
      res = await DDB.ScanItems(connName.value, currentTable.value, pageSize.value, token ?? "");
    }
    items.value = (res.items ?? []) as DynamoItem[];
    nextToken.value = res.nextToken ?? "";
    if (resetStack) tokenStack.value = [];
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    loadingItems.value = false;
  }
}

async function nextPage() {
  if (!nextToken.value) return;
  tokenStack.value.push(currentPageToken.value);
  currentPageToken.value = nextToken.value;
  await loadPage(nextToken.value, false);
}

async function prevPage() {
  const prev = tokenStack.value.pop();
  if (prev === undefined) return;
  currentPageToken.value = prev;
  await loadPage(prev, false);
}

const currentPageToken = ref("");
const canPrev = computed(() => tokenStack.value.length > 0);
const canNext = computed(() => nextToken.value !== "");

// ------------------------------------------------------------- item table
const columns = computed<DataTableColumns<DynamoItem>>(() => {
  const cols: DataTableColumns<DynamoItem> = [
    {
      type: "selection",
      disabled: () => false,
    },
  ];
  for (const name of itemColumns(items.value, tableInfo.value?.hashKey.name ?? "", tableInfo.value?.rangeKey?.name)) {
    const isKey = name === tableInfo.value?.hashKey.name || name === tableInfo.value?.rangeKey?.name;
    cols.push({
      title: () => {
        if (!isKey) return name;
        const kt = name === tableInfo.value?.hashKey.name ? "HASH" : "RANGE";
        return h("span", {}, [name, h(NTag, { size: "tiny", type: "warning", bordered: false, style: "margin-left:4px" }, { default: () => kt })]);
      },
      key: name,
      sorter: (a, b) => attrDisplay(a[name]).localeCompare(attrDisplay(b[name])),
      minWidth: 140,
      render: (row) => attrDisplay(row[name]),
    });
  }
  cols.push({
    title: "操作",
    key: "__ops",
    width: 150,
    render: (row) =>
      h(NSpace, { size: 4 }, {
        default: () => [
          h(NButton, { size: "tiny", onClick: () => openEditor(row, "view") }, { default: () => "查看" }),
          h(NButton, { size: "tiny", onClick: () => openEditor(row, "edit") }, { default: () => "编辑" }),
          h(NButton, { size: "tiny", type: "error", quaternary: true, onClick: () => deleteOne(row) }, { default: () => "删除" }),
        ],
      }),
  });
  return cols;
});

const rowKey = (row: DynamoItem) => JSON.stringify(keyOf(row));
const checkedRowKeys = ref<Array<string | number>>([]);
const keyedItems = computed(() => {
  const m = new Map<string, DynamoItem>();
  for (const it of items.value) m.set(rowKey(it), it);
  return m;
});
function onCheckedChange(keys: Array<string | number>) {
  checkedRowKeys.value = keys;
  const m = keyedItems.value;
  selectedKeys.value = keys
    .map((k) => m.get(String(k)))
    .filter((x): x is DynamoItem => x !== undefined);
}

function keyOf(row: DynamoItem): DynamoItem {
  const out: DynamoItem = {};
  for (const k of [tableInfo.value?.hashKey.name ?? "", tableInfo.value?.rangeKey?.name ?? ""]) {
    if (k && row[k] !== undefined) out[k] = row[k];
  }
  return out;
}

// ------------------------------------------------------------- editor
const editorShow = ref(false);
const editorItem = ref<DynamoItem | null>(null);
const editorMode = ref<"create" | "edit" | "view">("create");

function openEditor(item: DynamoItem | null, mode: "create" | "edit" | "view") {
  editorItem.value = item ? JSON.parse(JSON.stringify(item)) : null;
  editorMode.value = mode;
  editorShow.value = true;
}

function onSaved() {
  editorShow.value = false;
  reload();
}

function deleteOne(row: DynamoItem) {
  DDB.DeleteItem(connName.value, currentTable.value, keyOf(row))
    .then(() => {
      message.success("已删除");
      reload();
    })
    .catch((e) => message.error(errMsg(e)));
}

function deleteSelected() {
  const keys = selectedKeys.value.map(keyOf);
  if (keys.length === 0) return;
  dialog.warning({
    title: "批量删除",
    content: `确定删除选中的 ${keys.length} 条数据？`,
    positiveText: "删除",
    negativeText: "取消",
    onPositiveClick: async () => {
      try {
        const res = await DDB.BatchWriteItems(connName.value, currentTable.value, [], keys);
        showBatchResult(res, `已删除 ${res.processed} 条`);
        reload();
      } catch (e) {
        message.error(errMsg(e));
      }
    },
  });
}

function showBatchResult(res: BatchWriteResult, okMsg: string) {
  if (res.errors?.length || res.unprocessed?.length) {
    dialog.error({
      title: "批量操作部分失败",
      content:
        (okMsg ? okMsg + "\n" : "") +
        (res.errors?.join("\n") ?? "") +
        (res.unprocessed?.length
          ? `\n未处理条目 ${res.unprocessed.length} 条（可重试）`
          : ""),
      positiveText: "重试未处理条目",
      negativeText: "关闭",
      onPositiveClick: async () => {
        const puts = res.unprocessed?.filter((u) => u.type === "PUT").map((u) => u.item) ?? [];
        const dels = res.unprocessed?.filter((u) => u.type === "DELETE").map((u) => u.item) ?? [];
        try {
          const retry = await DDB.BatchWriteItems(connName.value, currentTable.value, puts, dels);
          showBatchResult(retry, `重试后已处理 ${retry.processed} 条`);
        } catch (e) {
          message.error(errMsg(e));
        }
      },
    });
  } else {
    message.success(okMsg);
  }
}

// ------------------------------------------------------------- batch import
const importShow = ref(false);
const importText = ref("");
const importParsed = ref<DynamoItem[]>([]);
const importError = ref("");
const batchBusy = ref(false);
const batchProgress = reactive({ done: 0, total: 0, active: false, err: "" });

// fresh modal = fresh parse; keeps the 导入 button honest about what it sends
watch(importShow, (v) => {
  if (v) {
    importParsed.value = [];
    importError.value = "";
  }
});

async function parseImport() {
  importError.value = "";
  importParsed.value = [];
  try {
    const parsed = await ItemEdit.ParseItemLines(importText.value);
    importParsed.value = (parsed ?? []) as DynamoItem[];
    if (importParsed.value.length === 0) importError.value = "没有可导入的行";
  } catch (e) {
    importError.value = errMsg(e);
  }
}

async function runImport() {
  if (importParsed.value.length === 0) return;
  batchBusy.value = true;
  batchProgress.active = true;
  batchProgress.err = "";
  try {
    const res = await DDB.BatchWriteItems(
      connName.value,
      currentTable.value,
      importParsed.value,
      []
    );
    showBatchResult(res, `已导入 ${res.processed} 条`);
    importShow.value = false;
    reload();
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    batchBusy.value = false;
    batchProgress.active = false;
  }
}

// ------------------------------------------------------------- batch get
const batchGetShow = ref(false);
const batchGetText = ref("");
const batchGetResult = ref<BatchGetResult | null>(null);

async function runBatchGet() {
  try {
    const keys = (await ItemEdit.ParseItemLines(batchGetText.value)) ?? [];
    if (keys.length === 0) {
      message.warning("没有主键");
      return;
    }
    batchGetResult.value = await DDB.BatchGetItems(connName.value, currentTable.value, keys as DynamoItem[]);
  } catch (e) {
    message.error(errMsg(e));
  }
}

// batch progress events
onDdbBatch((p) => {
  batchProgress.done = p.done;
  batchProgress.total = p.total;
  if (p.err) batchProgress.err = p.err;
});

const selectedCount = computed(() => selectedKeys.value.length);
</script>

<template>
  <div class="ddb-view">
    <!-- connection bar -->
    <div class="conn-bar">
      <NSelect
        :value="connName || null"
        :options="connOptions"
        size="small"
        placeholder="选择连接"
        style="width: 200px"
        @update:value="(v: string) => activateDDBConn(v)"
      />
      <NButton size="small" quaternary :disabled="!connName" :loading="connTesting" @click="testConn">
        测试
      </NButton>
      <NButton size="small" quaternary type="primary" @click="connManageShow = true">管理连接</NButton>
    </div>
    <AwsConnModal v-model:show="connManageShow" service="dynamodb" />

    <div v-if="!connName" class="empty-full">
      <EmptyState
        icon="🔌"
        title="还没有可用的 DynamoDB 连接"
        hint="创建并激活一个连接后即可管理表"
      >
        <NButton type="primary" size="small" @click="connManageShow = true">新建连接</NButton>
      </EmptyState>
    </div>

    <!-- tables + items -->
    <div v-else class="body">
    <!-- tables sidebar -->
    <div class="side">
      <div class="side-head">
        <span>表</span>
        <NButton size="tiny" quaternary @click="loadTables" :loading="loadingTables">刷新</NButton>
      </div>
      <NButton size="small" type="primary" block @click="openCreateTable">
        + 创建表
      </NButton>
      <div v-if="tables.length === 0 && !loadingTables" class="side-empty">
        还没有表，点击「创建表」创建第一张
      </div>
      <div
        v-for="t in tables"
        :key="t"
        class="table-item"
        :class="{ active: t === currentTable }"
        @click="selectTable(t)"
      >
        {{ t }}
      </div>
      <NPopconfirm
        v-if="currentTable"
        positive-text="删除"
        negative-text="取消"
        @positive-click="deleteCurrentTable"
      >
        <template #trigger>
          <NButton size="small" type="error" block quaternary class="del-table">
            删除表 {{ currentTable }}
          </NButton>
        </template>
        确定删除表 {{ currentTable }}？其中所有数据将丢失。
      </NPopconfirm>
    </div>

    <!-- main area -->
    <div class="main">
      <template v-if="currentTable">
        <div class="toolbar">
          <NRadioGroup v-model:value="scanMode" size="small">
            <NRadioButton value="scan">Scan</NRadioButton>
            <NRadioButton value="query">Query</NRadioButton>
          </NRadioGroup>
          <template v-if="scanMode === 'query'">
            <NSelect
              v-model:value="queryForm.index"
              size="small"
              :options="indexOptions"
              style="width: 140px"
            />
            <span class="qk">{{ queryTarget?.pk.name }}:</span>
            <NInput
              v-model:value="queryForm.pkValue"
              size="small"
              placeholder="分区键值"
              style="width: 140px"
            />
            <template v-if="queryTarget?.sk">
              <span class="qk">{{ queryTarget.sk.name }}:</span>
              <NSelect
                v-model:value="queryForm.skOp"
                size="small"
                :options="skOpOptions"
                style="width: 110px"
              />
              <NInput
                v-if="queryForm.skOp && queryForm.skOp !== 'between'"
                v-model:value="queryForm.skVal1"
                size="small"
                placeholder="值"
                style="width: 120px"
              />
              <template v-if="queryForm.skOp === 'between'">
                <NInput v-model:value="queryForm.skVal1" size="small" placeholder="下限" style="width: 90px" />
                <NInput v-model:value="queryForm.skVal2" size="small" placeholder="上限" style="width: 90px" />
              </template>
            </template>
            <NButton size="small" type="primary" @click="reload">查询</NButton>
          </template>
          <NSpace style="margin-left: auto" :size="4">
            <NButton size="small" type="primary" @click="openEditor(null, 'create')">新建条目</NButton>
            <NButton size="small" quaternary :disabled="selectedCount === 0" @click="deleteSelected">
              批量删除 ({{ selectedCount }})
            </NButton>
            <NButton size="small" quaternary @click="importShow = true">批量导入</NButton>
            <NButton size="small" quaternary @click="batchGetShow = true">批量查询主键</NButton>
          </NSpace>
        </div>

        <NDataTable
          :columns="columns"
          :data="items"
          :row-key="rowKey"
          :loading="loadingItems"
          size="small"
          :max-height="440"
          :scroll-x="1200"
          :checked-row-keys="checkedRowKeys"
          @update:checked-row-keys="onCheckedChange"
        >
          <template #empty>
            <EmptyState
              icon="🗄️"
              :title="scanMode === 'query' ? '没有匹配的条目' : '表里还没有数据'"
              :hint="scanMode === 'query' ? '调整分区键 / 排序键条件后重试' : '点击右上角「新建条目」，或用「批量导入」灌入数据'"
            />
          </template>
        </NDataTable>

        <div class="pager">
          <NButton size="small" quaternary :disabled="!canPrev" @click="prevPage">上一页</NButton>
          <NSelect
            v-model:value="pageSize"
            size="small"
            style="width: 100px"
            :options="[10, 25, 50, 100].map((n) => ({ label: String(n) + ' 行', value: n }))"
            @update:value="reload()"
          />
          <NButton size="small" quaternary :disabled="!canNext" @click="nextPage">下一页</NButton>
          <span v-if="!canNext && items.length" class="hint">已到最后一页</span>
          <div class="progress" v-if="batchProgress.active && batchProgress.total > 0">
            <span class="progress-label">批量处理中</span>
            <NProgress
              type="line"
              :percentage="Math.min(100, Math.round((batchProgress.done / batchProgress.total) * 100))"
              :height="10"
              style="width: 220px"
              indicator-placement="inside"
            />
            <span class="progress-num">{{ batchProgress.done }}/{{ batchProgress.total }}</span>
          </div>
        </div>
      </template>
      <div v-else class="empty-full">
        <EmptyState
          icon="🗄️"
          title="从左侧选择一张表"
          hint="还没有表？点击左侧「创建表」创建第一张"
        />
      </div>
    </div>
    </div>

    <!-- create table modal -->
    <NModal v-model:show="showCreateTable" preset="card" title="创建表" style="width: 640px">
      <div class="ct-form">
        <div class="ct-field">
          <div class="ct-label">表名</div>
          <NInput
            v-model:value="ctForm.name"
            placeholder="例如 users"
            :maxlength="63"
            :disabled="creating"
          />
        </div>

        <div class="ct-section">主键</div>
        <div class="ct-field">
          <div class="ct-label">分区键</div>
          <div class="ct-row">
            <NInput
              v-model:value="ctForm.hashName"
              placeholder="属性名，例如 id"
              class="ct-grow"
              :disabled="creating"
            />
            <NSelect
              v-model:value="ctForm.hashType"
              :options="keyTypeOptions"
              class="ct-type"
              :disabled="creating"
            />
          </div>
        </div>
        <div class="ct-field">
          <div class="ct-label">排序键</div>
          <div class="ct-row">
            <NInput
              v-model:value="ctForm.rangeName"
              placeholder="属性名（可选），留空则仅用分区键"
              class="ct-grow"
              :disabled="creating"
            />
            <NSelect
              v-model:value="ctForm.rangeType"
              :options="keyTypeOptions"
              class="ct-type"
              :disabled="creating"
            />
          </div>
        </div>

        <div class="ct-section">计费</div>
        <div class="ct-field">
          <div class="ct-label">模式</div>
          <div class="ct-row ct-billing">
            <NRadioGroup v-model:value="ctForm.billing" :disabled="creating">
              <NRadioButton value="PAY_PER_REQUEST">按需</NRadioButton>
              <NRadioButton value="PROVISIONED">预置容量</NRadioButton>
            </NRadioGroup>
            <template v-if="ctForm.billing === 'PROVISIONED'">
              <NInputNumber
                v-model:value="ctForm.rcu"
                size="small"
                :min="1"
                :disabled="creating"
                style="width: 110px"
              >
                <template #suffix>RCU</template>
              </NInputNumber>
              <NInputNumber
                v-model:value="ctForm.wcu"
                size="small"
                :min="1"
                :disabled="creating"
                style="width: 110px"
              >
                <template #suffix>WCU</template>
              </NInputNumber>
            </template>
            <span v-else class="ct-opt">按请求量付费，无需预置容量</span>
          </div>
        </div>

        <div class="ct-section ct-section-head">
          <span>全局二级索引 <span class="ct-opt">可选</span></span>
          <NButton
            size="tiny"
            quaternary
            type="primary"
            :disabled="creating"
            @click="ctForm.gsis.push({ name: '', hashName: '', hashType: 'S', rangeName: '', rangeType: 'S' })"
          >
            + 添加索引
          </NButton>
        </div>
        <div
          v-for="(g, i) in ctForm.gsis"
          :key="i"
          class="ct-row ct-gsi"
        >
          <NInput v-model:value="g.name" placeholder="索引名" class="ct-gsi-name" :disabled="creating" />
          <NInput v-model:value="g.hashName" placeholder="分区键" class="ct-gsi-key" :disabled="creating" />
          <NSelect v-model:value="g.hashType" :options="keyTypeOptions" class="ct-type-sm" :disabled="creating" />
          <NInput v-model:value="g.rangeName" placeholder="排序键(可选)" class="ct-gsi-key" :disabled="creating" />
          <NSelect v-model:value="g.rangeType" :options="keyTypeOptions" class="ct-type-sm" :disabled="creating" />
          <NButton
            size="tiny"
            quaternary
            type="error"
            :disabled="creating"
            @click="ctForm.gsis.splice(i, 1)"
          >
            ✕
          </NButton>
        </div>
        <div v-if="ctForm.gsis.length === 0" class="ct-gsi-empty">
          未添加索引 — 之后仍可在需要时按主属性查询
        </div>
      </div>
      <template #footer>
        <NSpace justify="end">
          <NButton :disabled="creating" @click="showCreateTable = false">取消</NButton>
          <NButton type="primary" :loading="creating" @click="submitCreateTable">创建</NButton>
        </NSpace>
      </template>
    </NModal>

    <!-- item editor modal -->
    <NModal
      v-model:show="editorShow"
      preset="card"
      :title="`${editorMode === 'create' ? '新建条目' : editorMode === 'edit' ? '编辑条目' : '查看条目'} · ${currentTable}`"
      style="width: 780px"
    >
      <ItemEditor
        v-if="editorShow"
        :conn-name="connName"
        :table="currentTable"
        :table-info="tableInfo"
        :item="editorItem"
        :mode="editorMode"
        @saved="onSaved"
        @cancel="editorShow = false"
      />
    </NModal>

    <!-- batch import modal -->
    <NModal v-model:show="importShow" preset="card" title="批量导入（JSON Lines）" style="width: 720px">
      <div class="hint" style="margin-bottom: 8px">
        每行一个 JSON 对象，支持普通 JSON 或 DynamoDB JSON，自动识别；坏行会标注行号。
      </div>
      <NInput
        v-model:value="importText"
        type="textarea"
        :rows="10"
        placeholder='{"id":"1","age":30}
{"id":{"S":"2"},"age":{"N":"20"}}'
      />
      <NAlert v-if="importError" type="error" style="margin-top: 8px" :bordered="false">
        <pre style="white-space: pre-wrap; margin: 0">{{ importError }}</pre>
      </NAlert>
      <div v-else-if="importParsed.length" class="hint ok" style="margin-top: 8px">
        已解析 {{ importParsed.length }} 条
      </div>
      <template #footer>
        <NSpace justify="end">
          <NButton @click="importShow = false">取消</NButton>
          <NButton @click="parseImport">校验解析</NButton>
          <NButton
            type="primary"
            :disabled="importParsed.length === 0"
            :loading="batchBusy"
            @click="runImport"
          >
            导入 {{ importParsed.length }} 条
          </NButton>
        </NSpace>
      </template>
    </NModal>

    <!-- batch get modal -->
    <NModal v-model:show="batchGetShow" preset="card" title="按主键批量查询" style="width: 720px">
      <div class="hint" style="margin-bottom: 8px">
        每行一个主键对象（完整键属性），支持普通或 DynamoDB JSON。
      </div>
      <NInput
        v-model:value="batchGetText"
        type="textarea"
        :rows="8"
        placeholder='{"id":"1"}
{"id":{"S":"2"},"ts":{"N":"1"}}'
      />
      <NSpace style="margin-top: 8px">
        <NButton type="primary" @click="runBatchGet">查询</NButton>
        <span v-if="batchGetResult" class="hint ok">
          命中 {{ batchGetResult.items?.length ?? 0 }} 条，未找到 {{ batchGetResult.missingKeys?.length ?? 0 }} 条
        </span>
      </NSpace>
      <NDataTable
        v-if="batchGetResult?.items?.length"
        :columns="columns.filter((c) => (c as any).type !== 'selection' && (c as any).key !== '__ops')"
        :data="(batchGetResult.items ?? []) as DynamoItem[]"
        :row-key="(r: DynamoItem) => JSON.stringify(r)"
        size="small"
        :max-height="260"
        :scroll-x="900"
        style="margin-top: 8px"
      />
    </NModal>
  </div>
</template>

<style scoped>
.ddb-view {
  display: flex;
  flex-direction: column;
  height: 100%;
}
.conn-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}
.body {
  display: flex;
  flex: 1;
  min-height: 0;
  gap: 12px;
}
.side {
  width: 230px;
  flex-shrink: 0;
  border-right: 1px solid rgba(128, 128, 128, 0.2);
  padding-right: 10px;
  overflow: auto;
}
.side-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
  font-weight: 600;
}
.table-item {
  padding: 5px 8px;
  border-radius: 4px;
  cursor: pointer;
  font-size: 13px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.table-item:hover {
  background: rgba(128, 128, 128, 0.15);
}
.table-item.active {
  background: rgba(0, 128, 255, 0.25);
}
.del-table {
  margin-top: 10px;
}
.side-empty {
  color: var(--faint);
  font-size: 12px;
  padding: 10px 8px;
  line-height: 1.5;
}
.main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.toolbar {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 10px;
  flex-wrap: wrap;
}
.qk {
  color: var(--muted);
  font-size: 12px;
}
.pager {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 10px;
}
.hint {
  color: var(--muted);
  font-size: 12px;
}
.hint.ok {
  color: #67c23a;
}
.empty-full {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 70vh;
}
.progress {
  display: flex;
  align-items: center;
  gap: 8px;
}
.progress-label {
  color: var(--muted);
  font-size: 12px;
}
.progress-num {
  color: var(--muted);
  font-size: 12px;
}
.ct-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.ct-field {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}
.ct-label {
  width: 72px;
  flex-shrink: 0;
  padding-top: 6px;
  font-size: 13px;
  color: #b7bdc9;
  text-align: justify;
  text-align-last: justify;
}
.ct-opt {
  color: #6b7280;
  font-size: 11px;
}
.ct-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
}
.ct-grow {
  flex: 1;
}
.ct-type {
  width: 104px;
  flex-shrink: 0;
}
.ct-section {
  margin-top: 4px;
  padding-top: 12px;
  border-top: 1px solid rgba(128, 128, 128, 0.18);
  font-size: 12px;
  font-weight: 600;
  color: #9aa1ad;
  letter-spacing: 0.05em;
}
.ct-section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.ct-billing {
  flex-wrap: wrap;
}
.ct-gsi {
  flex-wrap: nowrap;
}
.ct-gsi-name {
  flex: 1.2;
}
.ct-gsi-key {
  flex: 1;
}
.ct-type-sm {
  width: 76px;
  flex-shrink: 0;
}
.ct-gsi-empty {
  color: #6b7280;
  font-size: 12px;
  padding: 2px 0;
}
</style>
