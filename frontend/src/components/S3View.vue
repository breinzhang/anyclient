<script setup lang="ts">
import { computed, h, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import {
  NBreadcrumb,
  NBreadcrumbItem,
  NButton,
  NDataTable,
  NInput,
  NModal,
  NPopconfirm,
  NProgress,
  NSelect,
  NSpace,
  NSwitch,
  NTag,
  useDialog,
  useMessage,
  type DataTableColumns,
} from "naive-ui";
import * as S3 from "../../bindings/github.com/brein/awstool/internal/s3svc/service";
import type {
  BucketInfo,
  ObjectInfo,
  ProgressEvent,
} from "../../bindings/github.com/brein/awstool/internal/s3svc/models";
import { humanSize, humanTime } from "../lib/ddbfmt";
import { activeS3Conn, activateS3Conn, errMsg, s3Conns } from "../lib/state";
import { onS3Progress } from "../lib/events";
import EmptyState from "./EmptyState.vue";
import AwsConnModal from "./AwsConnModal.vue";

const message = useMessage();
const dialog = useDialog();

const connName = computed(() => activeS3Conn.value?.name ?? "");
const connOptions = computed(() =>
  s3Conns.value.map((c) => ({ label: c.name, value: c.name }))
);
const connManageShow = ref(false);
const connTesting = ref(false);

async function testConn() {
  if (!activeS3Conn.value) return;
  connTesting.value = true;
  try {
    const res = await S3.TestConn(activeS3Conn.value);
    message.success(`连接正常：${res.buckets} 个 Bucket · ${res.elapsedMs}ms`);
  } catch (e) {
    message.error(`连接失败: ${errMsg(e)}`);
  } finally {
    connTesting.value = false;
  }
}

// ------------------------------------------------------------- buckets
const buckets = ref<BucketInfo[]>([]);
const currentBucket = ref("");
const loadingBuckets = ref(false);

async function loadBuckets() {
  if (!connName.value) {
    buckets.value = [];
    return;
  }
  loadingBuckets.value = true;
  try {
    buckets.value = (await S3.ListBuckets(connName.value)) ?? [];
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    loadingBuckets.value = false;
  }
}

const createShow = ref(false);
const creating = ref(false);
const cbForm = reactive({ name: "", versioning: false });

function openCreateBucket() {
  cbForm.name = "";
  cbForm.versioning = false;
  createShow.value = true;
}

const BUCKET_NAME_RE = /^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$/;

async function submitCreateBucket() {
  const name = cbForm.name.trim();
  if (!name) {
    message.error("Bucket 名称必填");
    return;
  }
  if (!BUCKET_NAME_RE.test(name)) {
    message.error("名称需为 3-63 位小写字母/数字/点/连字符，且以字母或数字开头结尾");
    return;
  }
  creating.value = true;
  try {
    await S3.CreateBucket(connName.value, name, cbForm.versioning);
    message.success(`Bucket ${name} 创建成功`);
    createShow.value = false;
    await loadBuckets();
    selectBucket(name);
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    creating.value = false;
  }
}

function deleteCurrentBucket() {
  const name = currentBucket.value;
  if (!name) return;
  S3.DeleteBucket(connName.value, name)
    .then(() => {
      message.success(`Bucket ${name} 已删除`);
      currentBucket.value = "";
      objects.value = [];
      loadBuckets();
    })
    .catch((e) => message.error(errMsg(e)));
}

function selectBucket(name: string) {
  currentBucket.value = name;
  prefixParts.value = [];
  objects.value = [];
  if (name) loadObjects();
}

watch(connName, () => {
  currentBucket.value = "";
  objects.value = [];
  loadBuckets();
});
onMounted(loadBuckets);

// ------------------------------------------------------------- objects
const objects = ref<ObjectInfo[]>([]);
const prefixes = ref<string[]>([]);
const prefixParts = ref<string[]>([]);
const nextToken = ref("");
const tokenStack = ref<string[]>([]);
const currentPageToken = ref("");
const loading = ref(false);
const selectedKeys = ref<string[]>([]);
const checkedKeys = ref<Array<string | number>>([]);
const filterPrefix = ref("");

const prefix = computed(() => prefixParts.value.join(""));

async function loadObjects(token?: string, resetStack = true) {
  if (!currentBucket.value) return;
  loading.value = true;
  try {
    const res = await S3.ListObjects(
      connName.value,
      currentBucket.value,
      prefix.value + (filterPrefix.value ?? ""),
      token ?? "",
      50
    );
    objects.value = res.objects ?? [];
    prefixes.value = res.prefixes ?? [];
    nextToken.value = res.nextToken ?? "";
    currentPageToken.value = token ?? "";
    if (resetStack) tokenStack.value = [];
    checkedKeys.value = [];
    selectedKeys.value = [];
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    loading.value = false;
  }
}

function nextPage() {
  if (!nextToken.value) return;
  tokenStack.value.push(currentPageToken.value);
  loadObjects(nextToken.value, false);
}

function prevPage() {
  const prev = tokenStack.value.pop();
  if (prev === undefined) return;
  loadObjects(prev, false);
}

function enterPrefix(p: string) {
  prefixParts.value.push(p);
  loadObjects();
}

function gotoLevel(i: number) {
  prefixParts.value = prefixParts.value.slice(0, i);
  loadObjects();
}

const objColumns = computed<DataTableColumns<ObjectInfo>>(() => [
  { type: "selection" },
  {
    title: "Key",
    key: "key",
    minWidth: 280,
    render: (row) =>
      h("span", { style: "word-break: break-all" }, row.key),
  },
  {
    title: "大小",
    key: "size",
    width: 100,
    render: (row) => humanSize(row.size),
    sorter: (a, b) => a.size - b.size,
  },
  {
    title: "修改时间",
    key: "lastModified",
    width: 170,
    render: (row) => humanTime(row.lastModified),
    sorter: (a, b) => a.lastModified - b.lastModified,
  },
  {
    title: "操作",
    key: "__ops",
    width: 190,
    render: (row) =>
      h(NSpace, { size: 4 }, {
        default: () => [
          h(NButton, { size: "tiny", onClick: () => downloadOne(row) }, { default: () => "下载" }),
          h(NButton, { size: "tiny", onClick: () => openCopy(row) }, { default: () => "复制" }),
          h(
            NPopconfirm,
            { onPositiveClick: () => deleteOne(row) },
            {
              trigger: () =>
                h(NButton, { size: "tiny", type: "error", quaternary: true }, { default: () => "删除" }),
              default: () => `删除 ${row.key}？`,
            }
          ),
        ],
      }),
  },
]);

const objRowKey = (row: ObjectInfo) => row.key;
function onObjChecked(keys: Array<string | number>) {
  checkedKeys.value = keys;
  selectedKeys.value = keys.map(String);
}

// ------------------------------------------------------------- progress
const progress = reactive({
  active: false,
  phase: "",
  key: "",
  percent: 0,
  err: "",
});
let offProgress: (() => void) | null = null;
onMounted(() => {
  offProgress = onS3Progress((p: ProgressEvent) => {
    progress.active = !p.done;
    progress.phase = p.phase;
    progress.key = p.key;
    progress.percent = p.percent;
    if (p.err) progress.err = p.err;
    if (p.done) {
      setTimeout(() => (progress.active = false), 800);
      if (p.phase === "upload" && currentBucket.value && p.bucket === currentBucket.value) {
        loadObjects(); // refresh listing after upload
      }
    }
  });
});
onUnmounted(() => offProgress?.());

// ------------------------------------------------------------- upload
async function uploadFiles() {
  let files: string[] | null;
  try {
    files = await S3.PickUploadFiles();
  } catch (e) {
    message.error(errMsg(e));
    return;
  }
  if (!files || files.length === 0) return;
  progress.active = true;
  progress.phase = "upload";
  progress.err = "";
  let ok = 0;
  for (const f of files) {
    const name = f.split(/[\\/]/).pop() ?? f;
    const key = prefix.value + name;
    try {
      await S3.PutObject(connName.value, currentBucket.value, key, f);
      ok++;
    } catch (e) {
      message.error(`上传 ${name}: ${errMsg(e)}`);
    }
  }
  progress.active = false;
  message.success(`已上传 ${ok}/${files.length} 个文件`);
  loadObjects();
}

// ------------------------------------------------------------- download
async function downloadOne(row: ObjectInfo) {
  let dest: string;
  try {
    dest = await S3.PickSavePath(row.key.split("/").pop() ?? "download");
  } catch (e) {
    message.error(errMsg(e));
    return;
  }
  if (!dest) return;
  progress.active = true;
  progress.phase = "download";
  progress.key = row.key;
  progress.err = "";
  try {
    await S3.DownloadObject(connName.value, currentBucket.value, row.key, dest);
    message.success(`已下载到 ${dest}`);
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    progress.active = false;
  }
}

// ------------------------------------------------------------- delete / copy
function deleteOne(row: ObjectInfo) {
  S3.DeleteObject(connName.value, currentBucket.value, row.key)
    .then(() => {
      message.success("已删除");
      loadObjects();
    })
    .catch((e) => message.error(errMsg(e)));
}

function deleteSelected() {
  const keys = [...selectedKeys.value];
  if (keys.length === 0) return;
  S3.DeleteObjects(connName.value, currentBucket.value, keys)
    .then((res) => {
      if (res.errors?.length) {
        dialog.error({
          title: "部分删除失败",
          content: res.errors.map((e) => `${e.key}: ${e.err}`).join("\n"),
        });
      } else {
        message.success(`已删除 ${res.deleted} 个对象`);
      }
      loadObjects();
    })
    .catch((e) => message.error(errMsg(e)));
}

const copyShow = ref(false);
const copyForm = reactive({ srcKey: "", dstBucket: "", dstKey: "" });

function openCopy(row: ObjectInfo) {
  copyForm.srcKey = row.key;
  copyForm.dstBucket = currentBucket.value;
  copyForm.dstKey = row.key + ".copy";
  copyShow.value = true;
}

async function runCopy() {
  try {
    await S3.CopyObject(
      connName.value,
      currentBucket.value,
      copyForm.srcKey,
      copyForm.dstBucket,
      copyForm.dstKey
    );
    message.success("复制成功");
    copyShow.value = false;
    loadObjects();
  } catch (e) {
    message.error(errMsg(e));
  }
}
</script>

<template>
  <div class="s3-view">
    <!-- connection bar -->
    <div class="conn-bar">
      <NSelect
        :value="connName || null"
        :options="connOptions"
        size="small"
        placeholder="选择连接"
        style="width: 200px"
        @update:value="(v: string) => activateS3Conn(v)"
      />
      <NButton size="small" quaternary :disabled="!connName" :loading="connTesting" @click="testConn">
        测试
      </NButton>
      <NButton size="small" quaternary type="primary" @click="connManageShow = true">管理连接</NButton>
    </div>
    <AwsConnModal v-model:show="connManageShow" service="s3" />

    <div v-if="!connName" class="empty-full">
      <EmptyState
        icon="🔌"
        title="还没有可用的 S3 连接"
        hint="创建并激活一个连接后即可管理 Bucket 与对象"
      >
        <NButton type="primary" size="small" @click="connManageShow = true">新建连接</NButton>
      </EmptyState>
    </div>

    <!-- buckets + objects -->
    <div v-else class="body">
    <!-- buckets sidebar -->
    <div class="side">
      <div class="side-head">
        <span>Buckets</span>
        <NButton size="tiny" quaternary :loading="loadingBuckets" @click="loadBuckets">刷新</NButton>
      </div>
      <NButton size="small" type="primary" block @click="openCreateBucket">
        + 创建 Bucket
      </NButton>
      <div v-if="buckets.length === 0 && !loadingBuckets" class="side-empty">
        还没有 Bucket，输入名称后点「创建」
      </div>
      <div
        v-for="b in buckets"
        :key="b.name"
        class="table-item"
        :class="{ active: b.name === currentBucket }"
        @click="selectBucket(b.name)"
      >
        {{ b.name }}
      </div>
      <NPopconfirm
        v-if="currentBucket"
        positive-text="删除"
        negative-text="取消"
        @positive-click="deleteCurrentBucket"
      >
        <template #trigger>
          <NButton size="small" type="error" block quaternary class="del-table">
            删除 Bucket {{ currentBucket }}
          </NButton>
        </template>
        确定删除 {{ currentBucket }}？非空 Bucket 将删除失败。
      </NPopconfirm>
    </div>

    <!-- objects -->
    <div class="main">
      <template v-if="currentBucket">
        <div class="toolbar">
          <NBreadcrumb>
            <NBreadcrumbItem @click="gotoLevel(0)">{{ currentBucket }}</NBreadcrumbItem>
            <NBreadcrumbItem
              v-for="(p, i) in prefixParts"
              :key="i"
              @click="gotoLevel(i + 1)"
            >
              {{ p }}
            </NBreadcrumbItem>
          </NBreadcrumb>
          <NInput
            v-model:value="filterPrefix"
            size="small"
            placeholder="前缀过滤"
            style="width: 160px"
            clearable
            @keyup.enter="loadObjects()"
          />
          <NButton size="small" quaternary @click="loadObjects()">刷新</NButton>
          <NSpace style="margin-left: auto" :size="4">
            <NButton size="small" type="primary" @click="uploadFiles">上传文件</NButton>
            <NButton size="small" quaternary type="error" :disabled="selectedKeys.length === 0" @click="deleteSelected">
              批量删除 ({{ selectedKeys.length }})
            </NButton>
          </NSpace>
        </div>

        <div v-if="prefixes.length" class="prefixes">
          <NTag
            v-for="p in prefixes"
            :key="p"
            size="small"
            checkable
            :bordered="false"
            @click="enterPrefix(p)"
          >
            📁 {{ p.slice(prefix.length, -1) }}
          </NTag>
        </div>

        <NDataTable
          :columns="objColumns"
          :data="objects"
          :row-key="objRowKey"
          :loading="loading"
          size="small"
          :max-height="420"
          :checked-row-keys="checkedKeys"
          @update:checked-row-keys="onObjChecked"
        >
          <template #empty>
            <EmptyState
              icon="🪣"
              title="此前缀下没有对象"
              hint="点「上传文件」添加，或切换到其他前缀"
            />
          </template>
        </NDataTable>

        <div class="pager">
          <NButton size="small" quaternary :disabled="!nextToken" @click="loadObjects(nextToken)">下一页</NButton>
          <span v-if="!nextToken" class="hint">已到最后一页</span>
          <div v-if="progress.active" class="progress-box">
            <span>{{ progress.phase === "upload" ? "上传" : "下载" }} {{ progress.key }}</span>
            <NProgress
              type="line"
              :percentage="Math.min(100, Math.round(progress.percent))"
              :height="10"
              style="width: 240px"
              indicator-placement="inside"
            />
          </div>
        </div>
      </template>
      <div v-else class="empty-full">
        <EmptyState
          icon="☁️"
          title="从左侧选择一个 Bucket"
          hint="或输入名称创建新的 Bucket，即可浏览和管理对象"
        />
      </div>
    </div>
    </div>

    <!-- create bucket modal -->
    <NModal v-model:show="createShow" preset="card" title="创建 Bucket" style="width: 520px">
      <div class="cb-form">
        <div class="cb-field">
          <div class="cb-label">名称</div>
          <NInput
            v-model:value="cbForm.name"
            placeholder="例如 my-bucket"
            :maxlength="63"
            :disabled="creating"
            @keyup.enter="submitCreateBucket"
          />
        </div>
        <div class="cb-field">
          <div class="cb-label">版本控制</div>
          <div class="cb-row">
            <NSwitch v-model:value="cbForm.versioning" :disabled="creating" />
          </div>
        </div>
      </div>
      <template #footer>
        <NSpace justify="end">
          <NButton quaternary :disabled="creating" @click="createShow = false">取消</NButton>
          <NButton type="primary" :loading="creating" @click="submitCreateBucket">创建</NButton>
        </NSpace>
      </template>
    </NModal>

    <!-- copy modal -->
    <NModal v-model:show="copyShow" preset="card" title="复制对象" style="width: 480px">
      <div class="copy-form">
        <div class="row"><span class="lbl">源</span><span>{{ currentBucket }}/{{ copyForm.srcKey }}</span></div>
        <div class="row">
          <span class="lbl">目标 Bucket</span>
          <NSelect
            v-model:value="copyForm.dstBucket"
            :options="buckets.map((b) => ({ label: b.name, value: b.name }))"
            filterable
          />
        </div>
        <div class="row">
          <span class="lbl">目标 Key</span>
          <NInput v-model:value="copyForm.dstKey" />
        </div>
      </div>
      <template #footer>
        <NSpace justify="end">
          <NButton quaternary @click="copyShow = false">取消</NButton>
          <NButton type="primary" @click="runCopy">复制</NButton>
        </NSpace>
      </template>
    </NModal>
  </div>
</template>

<style scoped>
.s3-view {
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
.cb-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.cb-field {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}
.cb-label {
  width: 64px;
  flex-shrink: 0;
  padding-top: 6px;
  font-size: 13px;
  color: var(--muted);
}
.cb-row {
  display: flex;
  align-items: center;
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
.main {
  flex: 1;
  min-width: 0;
}
.toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
  flex-wrap: wrap;
}
.prefixes {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 10px;
}
.prefixes .n-tag {
  cursor: pointer;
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
.progress-box {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
}
.empty-full {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 60vh;
}
.side-empty {
  color: var(--faint);
  font-size: 12px;
  padding: 10px 8px;
  line-height: 1.5;
}
.copy-form .row {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 10px;
}
.copy-form .lbl {
  width: 90px;
  color: #999;
  font-size: 13px;
}
</style>
