<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import AppButton from "./ui/AppButton.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppInput from "./ui/AppInput.vue";
import AppSelect from "./ui/AppSelect.vue";
import AppTable, { type TableColumn } from "./ui/AppTable.vue";
import AppModal from "./ui/AppModal.vue";
import AppField from "./ui/AppField.vue";
import AppMenu from "./ui/AppMenu.vue";
import AppSwitch from "./ui/AppSwitch.vue";
import AppIcon from "./ui/AppIcon.vue";
import EmptyState from "./ui/EmptyState.vue";
import TransferBar from "./ui/TransferBar.vue";
import TablePagination from "./ui/TablePagination.vue";
import { useAnchoredMenu, type MenuItem } from "../lib/menu";
import { useSplitWidth } from "../lib/useSplitWidth";
import { toast, confirm } from "../lib/feedback";
import { humanSize, humanTime } from "../lib/format";
import { activeS3Conn, errMsg, openConnModal, sidebarOpen } from "../lib/state";
import { buildS3PathSegments, normalizeS3FolderName, s3DisplayName, splitS3Prefix } from "../lib/s3path";
import { onS3Progress } from "../lib/events";
import * as S3 from "../../bindings/github.com/brein/awstool/internal/s3svc/service";
import type {
  BucketInfo,
  ObjectInfo,
  ProgressEvent,
} from "../../bindings/github.com/brein/awstool/internal/s3svc/models";

const { width: listWidth, dragging: resizingList, onResizeStart, resetWidth } = useSplitWidth("s3", 268);
const connName = computed(() => activeS3Conn.value?.name ?? "");

// ------------------------------------------------------------- buckets
const buckets = ref<BucketInfo[]>([]);
const currentBucket = ref("");
const loadingBuckets = ref(false);
let bucketLoadSeq = 0;

async function loadBuckets() {
  const conn = connName.value;
  const seq = ++bucketLoadSeq;
  if (!conn) {
    buckets.value = [];
    loadingBuckets.value = false;
    return;
  }
  loadingBuckets.value = true;
  try {
    const list = (await S3.ListBuckets(conn)) ?? [];
    if (seq !== bucketLoadSeq) return;
    buckets.value = list;
    if (currentBucket.value && !list.some((b) => b.name === currentBucket.value)) selectBucket("");
  } catch (e) {
    if (seq === bucketLoadSeq) toast(errMsg(e), "error");
  } finally {
    if (seq === bucketLoadSeq) loadingBuckets.value = false;
  }
}

function selectBucket(name: string) {
  if (name === currentBucket.value) return;
  currentBucket.value = name;
  prefixParts.value = [];
  filter.value = appliedFilter.value = "";
  resetObjectPage();
  if (name) void loadObjects();
}

watch(connName, () => {
  selectBucket("");
  loadBuckets();
});
onMounted(loadBuckets);

// ------------------------------------------------------------- create / delete bucket
const createOpen = ref(false);
const creating = ref(false);
const createError = ref("");
const cbForm = reactive({ name: "", versioning: false });
const BUCKET_NAME_RE = /^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$/;

function openCreateBucket() {
  createError.value = "";
  cbForm.name = "";
  cbForm.versioning = false;
  createOpen.value = true;
}

async function submitCreateBucket() {
  createError.value = "";
  const name = cbForm.name.trim();
  if (!name) {
    createError.value = "请填写 Bucket 名称";
    return;
  }
  if (!BUCKET_NAME_RE.test(name)) {
    createError.value = "名称需为 3–63 位小写字母、数字、点或连字符，且以字母或数字开头和结尾";
    return;
  }
  creating.value = true;
  try {
    await S3.CreateBucket(connName.value, name, cbForm.versioning);
    toast(`已创建 ${name}`);
    createOpen.value = false;
    await loadBuckets();
    selectBucket(name);
  } catch (e) {
    createError.value = errMsg(e);
  } finally {
    creating.value = false;
  }
}

async function deleteBucket(name: string) {
  const ok = await confirm({
    title: `删除 Bucket ${name}？`,
    message: "只有空 Bucket 才能删除。",
    confirmText: "删除",
    destructive: true,
  });
  if (!ok) return;
  try {
    await S3.DeleteBucket(connName.value, name);
    toast(`已删除 ${name}`);
    if (name === currentBucket.value) selectBucket("");
    await loadBuckets();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// ------------------------------------------------------------- objects
type ObjectRow = ObjectInfo & { prefix?: boolean };

const S3_PAGE_KEY = "anyclient.s3.pageSize";
const PAGE_SIZES = [10, 25, 50, 100, 200];
const savedS3PageSize = Number(localStorage.getItem(S3_PAGE_KEY));
const pageSize = ref(PAGE_SIZES.includes(savedS3PageSize) ? savedS3PageSize : 50);

const rows = ref<ObjectRow[]>([]);
const prefixParts = ref<string[]>([]);
const nextToken = ref("");
const pageTokens = ref([""]);
const loading = ref(false);
const listFailure = ref<{ message: string; tokens: string[] } | null>(null);
let loadSeq = 0;

const selected = ref<string[]>([]);
const currentRowKey = ref<string | null>(null);
const filter = ref("");
const appliedFilter = ref("");

const prefix = computed(() => prefixParts.value.join(""));

function resetObjectPage() {
  ++loadSeq;
  loading.value = false;
  listFailure.value = null;
  rows.value = [];
  nextToken.value = "";
  pageTokens.value = [""];
  selected.value = [];
  currentRowKey.value = null;
}

async function loadObjects(tokens = [""]) {
  const conn = connName.value;
  const bucket = currentBucket.value;
  if (!conn || !bucket) return;
  const token = tokens[tokens.length - 1];
  const curPrefix = prefix.value;
  const seq = ++loadSeq;
  listFailure.value = null;
  loading.value = true;
  try {
    const res = await S3.ListObjects(conn, bucket, curPrefix + appliedFilter.value, token, pageSize.value);
    if (seq !== loadSeq || conn !== connName.value) return;
    const folders: ObjectRow[] = (res.prefixes ?? []).map((p) => ({
      key: p,
      size: 0,
      lastModified: 0,
      etag: "",
      prefix: true,
    }));
    const objects: ObjectRow[] = (res.objects ?? []).filter(
      (o) => !(curPrefix && o.key === curPrefix && o.size === 0)
    );
    rows.value = [...folders, ...objects].sort(
      (a, b) => Number(!!b.prefix) - Number(!!a.prefix) || displayName(a).localeCompare(displayName(b))
    );
    nextToken.value = res.nextToken ?? "";
    pageTokens.value = tokens;
    selected.value = [];
    currentRowKey.value = null;
  } catch (e) {
    if (seq === loadSeq && conn === connName.value) {
      listFailure.value = { message: errMsg(e), tokens };
    }
  } finally {
    if (seq === loadSeq) loading.value = false;
  }
}

onUnmounted(() => {
  ++loadSeq;
  ++bucketLoadSeq;
});

function displayName(row: ObjectRow): string {
  return s3DisplayName(row.key, prefix.value);
}

function refresh() {
  void loadObjects();
}

function nextPage() {
  if (loading.value || !nextToken.value) return;
  void loadObjects([...pageTokens.value, nextToken.value]);
}

function prevPage() {
  if (loading.value || pageTokens.value.length <= 1) return;
  void loadObjects(pageTokens.value.slice(0, -1));
}

const canPrev = computed(() => pageTokens.value.length > 1);
const canNext = computed(() => nextToken.value !== "");

function onPageSizeChange(n: number) {
  pageSize.value = n;
  localStorage.setItem(S3_PAGE_KEY, String(n));
  resetObjectPage();
  void loadObjects();
}

function changePrefix(parts: string[]) {
  prefixParts.value = parts;
  filter.value = appliedFilter.value = "";
  resetObjectPage();
  void loadObjects();
}

function submitFilter() {
  if (appliedFilter.value !== filter.value) {
    appliedFilter.value = filter.value;
    resetObjectPage();
  }
  refresh();
}

const pathSegments = computed(() => buildS3PathSegments(currentBucket.value, prefixParts.value));

function onFilterInput(v: string) {
  filter.value = v;
  if (v === "" && appliedFilter.value !== "") submitFilter();
}

const columns = computed<TableColumn<ObjectRow>[]>(() => [
  { key: "key", title: "名称 / Key", mono: true, sortable: true, sticky: true, primary: true, minWidth: "260px", sortValue: displayName },
  { key: "size", title: "大小", align: "right", sortable: true, width: "110px" },
  { key: "lastModified", title: "修改时间", align: "right", sortable: true, width: "168px" },
]);

const rowKey = (row: ObjectRow) => row.key;

function onRowClick(row: ObjectRow) {
  if (row.prefix) {
    changePrefix(splitS3Prefix(row.key));
    return;
  }
  currentRowKey.value = row.key;
}

const selectedCount = computed(() => selected.value.length);

// ------------------------------------------------------------- progress
const progress = reactive({ active: false, phase: "upload", key: "", detail: "", percent: 0 });
const offProgress = onS3Progress((p: ProgressEvent) => {
  progress.phase = p.phase;
  progress.key = p.key;
  progress.percent = p.percent;
  progress.detail =
    p.totalFiles && p.totalFiles > 0
      ? `${p.completedFiles ?? 0} / ${p.totalFiles} 个文件 · ${humanSize(p.loaded)} / ${humanSize(p.total)}`
      : "";
  progress.active = !p.done;
  if (p.done && p.phase === "upload" && p.bucket === currentBucket.value) refresh();
});
onUnmounted(offProgress);

// ------------------------------------------------------------- create folder
const folderOpen = ref(false);
const creatingFolder = ref(false);
const folderName = ref("");
const folderError = ref("");
const folderInputRef = ref<InstanceType<typeof AppInput> | null>(null);

const folderPreviewPath = computed(() => {
  const { normalized } = normalizeS3FolderName(folderName.value);
  return `s3://${currentBucket.value}/${prefix.value}${normalized || "new-folder"}/`;
});

function openCreateFolder() {
  folderError.value = "";
  folderName.value = "";
  folderOpen.value = true;
}

async function submitCreateFolder() {
  folderError.value = "";
  const { normalized, error } = normalizeS3FolderName(folderName.value);
  if (error) {
    folderError.value = error;
    folderInputRef.value?.focus();
    return;
  }
  creatingFolder.value = true;
  try {
    const createdKey = await S3.CreateFolder(connName.value, currentBucket.value, prefix.value, normalized);
    toast(`已创建文件夹 ${s3DisplayName(createdKey, prefix.value)}`);
    folderOpen.value = false;
    refresh();
  } catch (e) {
    folderError.value = errMsg(e);
    folderInputRef.value?.focus();
  } finally {
    creatingFolder.value = false;
  }
}

// ------------------------------------------------------------- upload / download
async function uploadFiles() {
  let files: string[] | null;
  try {
    files = await S3.PickUploadFiles();
  } catch (e) {
    toast(errMsg(e), "error");
    return;
  }
  if (!files || files.length === 0) return;
  Object.assign(progress, {
    active: true,
    phase: "upload",
    key: files[0].split(/[\\/]/).pop() ?? files[0],
    detail: files.length > 1 ? `0 / ${files.length} 个文件` : "",
    percent: 0,
  });
  let ok = 0;
  try {
    for (let i = 0; i < files.length; i++) {
      const f = files[i];
      const name = f.split(/[\\/]/).pop() ?? f;
      progress.key = name;
      if (files.length > 1) progress.detail = `${i} / ${files.length} 个文件`;
      try {
        await S3.PutObject(connName.value, currentBucket.value, prefix.value + name, f);
        ok++;
      } catch (e) {
        toast(`上传 ${name} 失败：${errMsg(e)}`, "error");
      }
    }
    if (ok) toast(`已上传 ${ok} 个文件`);
  } finally {
    progress.active = false;
  }
  refresh();
}

async function uploadDirectory() {
  let dirPath: string;
  try {
    dirPath = await S3.PickUploadDirectory();
  } catch (e) {
    toast(errMsg(e), "error");
    return;
  }
  if (!dirPath) return;
  const folderLabel = dirPath.split(/[\\/]/).filter(Boolean).pop() ?? dirPath;
  Object.assign(progress, {
    active: true,
    phase: "upload",
    key: `${folderLabel}/`,
    detail: "正在扫描目录…",
    percent: 0,
  });
  try {
    const res = await S3.UploadDirectory(connName.value, currentBucket.value, prefix.value, dirPath);
    if (res.errors?.length) {
      toast(
        `已上传 ${res.uploaded} / ${res.totalFiles} 个文件，${res.errors.length} 项失败：${res.errors[0].key} (${res.errors[0].err})`,
        "error"
      );
    } else if (res.totalFiles === 0) {
      toast(`已创建空文件夹 ${s3DisplayName(res.rootPrefix, prefix.value)}`);
    } else {
      toast(`已上传文件夹 ${s3DisplayName(res.rootPrefix, prefix.value)}（${res.uploaded} 个文件）`);
    }
    refresh();
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    progress.active = false;
  }
}

async function downloadOne(row: ObjectRow) {
  let dest: string;
  try {
    dest = await S3.PickSavePath(row.key.split("/").pop() || "download");
  } catch (e) {
    toast(errMsg(e), "error");
    return;
  }
  if (!dest) return;
  Object.assign(progress, { active: true, phase: "download", key: row.key, percent: 0 });
  try {
    await S3.DownloadObject(connName.value, currentBucket.value, row.key, dest);
    toast(`已下载到 ${dest}`);
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    progress.active = false;
  }
}

// ------------------------------------------------------------- delete
async function deleteOne(row: ObjectRow) {
  const ok = await confirm({ title: `删除 ${displayName(row)}？`, confirmText: "删除", destructive: true });
  if (!ok) return;
  try {
    await S3.DeleteObject(connName.value, currentBucket.value, row.key);
    toast("已删除");
    refresh();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

async function deleteSelected() {
  const keys = [...selected.value];
  if (keys.length === 0) return;
  const ok = await confirm({ title: `删除选中的 ${keys.length} 个对象？`, confirmText: "删除", destructive: true });
  if (!ok) return;
  try {
    const res = await S3.DeleteObjects(connName.value, currentBucket.value, keys);
    if (res.errors?.length) {
      toast(res.errors.map((e) => `${e.key}：${e.err}`).join("\n"), "error");
    } else {
      toast(`已删除 ${res.deleted} 个对象`);
    }
    refresh();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// ------------------------------------------------------------- copy
const copyOpen = ref(false);
const copyForm = reactive({ srcKey: "", dstBucket: "", dstKey: "" });
const copying = ref(false);
const copyError = ref("");

function openCopy(row: ObjectRow) {
  copyError.value = "";
  copyForm.srcKey = row.key;
  copyForm.dstBucket = currentBucket.value;
  copyForm.dstKey = `${row.key}.copy`;
  copyOpen.value = true;
}

async function runCopy() {
  copyError.value = "";
  if (!copyForm.dstKey.trim()) {
    copyError.value = "请填写目标 Key";
    return;
  }
  copying.value = true;
  try {
    await S3.CopyObject(connName.value, currentBucket.value, copyForm.srcKey, copyForm.dstBucket, copyForm.dstKey.trim());
    toast("已复制");
    copyOpen.value = false;
    if (copyForm.dstBucket === currentBucket.value) refresh();
  } catch (e) {
    copyError.value = errMsg(e);
  } finally {
    copying.value = false;
  }
}

async function copyTo(bucket: string, key: string) {
  try {
    await S3.CopyObject(connName.value, currentBucket.value, key, bucket, key);
    toast(`已复制到 ${bucket}`);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// ------------------------------------------------------------- menus
const { open: listMenuOpen, anchor: listMenuAnchor, toggle: toggleListMenu } = useAnchoredMenu();
const listMenuBucket = ref("");
const { open: rowMenuOpen, anchor: rowMenuAnchor, toggle: toggleRowMenu } = useAnchoredMenu();
const menuRow = ref<ObjectRow | null>(null);

const otherBuckets = computed(() => buckets.value.filter((b) => b.name !== currentBucket.value).map((b) => b.name));

const listMenuItems = computed<MenuItem[]>(() => [
  { label: "删除 Bucket…", icon: "trash", danger: true, onSelect: () => void deleteBucket(listMenuBucket.value) },
]);

const rowMenuItems = computed<MenuItem[]>(() => {
  const row = menuRow.value;
  if (!row) return [];
  const items: MenuItem[] = [];
  if (otherBuckets.value.length) {
    items.push({
      label: "快速复制到",
      checked: false,
      children: otherBuckets.value.map((b) => ({ label: b, onSelect: () => void copyTo(b, row.key) })),
    });
  }
  items.push({ label: "复制到…", icon: "copy", onSelect: () => openCopy(row) });
  items.push({ label: "删除…", icon: "trash", danger: true, separator: true, onSelect: () => void deleteOne(row) });
  return items;
});

const bucketOptions = computed(() => buckets.value.map((b) => ({ label: b.name, value: b.name })));
</script>

<template>
  <main v-if="!connName" class="view--empty">
    <EmptyState
      icon="link"
      title="尚未配置 S3 连接"
      description="添加一个 MinIO / LocalStack 或 AWS S3 连接以管理存储桶和对象"
    >
      <AppButton variant="primary" icon="plus" @click="openConnModal('s3')">新建连接</AppButton>
    </EmptyState>
  </main>

  <div v-else class="view" :class="{ 'is-list-collapsed': !sidebarOpen.s3 }" :style="{ '--list-w': `${listWidth}px` }">
    <aside v-show="sidebarOpen.s3" class="view__list" aria-label="Bucket 列表">
      <div class="list-section">
        <span class="list-section__title">Buckets ({{ buckets.length }})</span>
        <span class="list-section__actions">
          <AppIconButton icon="refresh" label="刷新 Bucket 列表" size="sm" :loading="loadingBuckets" @click="loadBuckets" />
          <AppIconButton icon="plus" label="创建 Bucket" size="sm" @click="openCreateBucket" />
        </span>
      </div>

      <div class="list-body">
        <EmptyState v-if="buckets.length === 0 && !loadingBuckets" icon="cloud" title="暂无 Bucket" compact>
          <AppButton size="sm" variant="primary" icon="plus" @click="openCreateBucket">创建 Bucket</AppButton>
        </EmptyState>
        <ul v-else role="list">
          <li
            v-for="b in buckets"
            :key="b.name"
            class="list-row reveal-host"
            :class="{ 'is-active': b.name === currentBucket, 'is-menu-open': listMenuOpen && listMenuBucket === b.name }"
          >
            <button type="button" class="list-row__btn" @click="selectBucket(b.name)">
              <AppIcon name="cloud" :size="14" class="t-3" />
              <span class="list-row__label mono" :title="b.name">{{ b.name }}</span>
            </button>
            <span class="row-tail">
              <AppIconButton
                icon="more"
                :label="`${b.name} Bucket 操作`"
                size="sm"
                class="row-action"
                @click="listMenuBucket = b.name; toggleListMenu($event)"
              />
            </span>
          </li>
        </ul>
      </div>
    </aside>

    <div
      v-show="sidebarOpen.s3"
      class="view__resizer"
      :class="{ 'is-dragging': resizingList }"
      title="拖拽调整侧边栏宽度，双击重置"
      @pointerdown="onResizeStart"
      @dblclick="resetWidth"
    />

    <main class="view__detail">
      <template v-if="currentBucket">
        <header class="detail-head">
          <nav class="breadcrumb detail-head__title-wrap" aria-label="路径">
            <ol class="breadcrumb__list">
              <li v-for="(seg, i) in pathSegments" :key="seg.level" class="breadcrumb__item">
                <button
                  type="button"
                  class="breadcrumb__seg"
                  :aria-current="i === pathSegments.length - 1 ? 'page' : undefined"
                  @click="changePrefix(prefixParts.slice(0, seg.level))"
                >
                  <AppIcon v-if="i === 0" name="cloud" :size="14" />
                  <span>{{ seg.name }}</span>
                </button>
              </li>
            </ol>
          </nav>

          <div v-if="selectedCount > 0" class="selection-bar">
            <span class="selection-bar__count">已选 {{ selectedCount }} 个</span>
            <AppButton variant="ghost" size="sm" @click="selected = []">取消</AppButton>
            <AppButton variant="danger-solid" size="sm" icon="trash" @click="deleteSelected">批量删除</AppButton>
          </div>
          <div v-else class="detail-head__actions">
            <search class="s3-search">
              <AppInput
                :model-value="filter"
                type="search"
                size="sm"
                class="s3-filter"
                placeholder="前缀过滤 (回车搜索)…"
                aria-label="前缀过滤"
                clearable
                @update:model-value="onFilterInput"
                @enter="submitFilter"
              >
                <template #prefix><AppIcon name="search" :size="14" /></template>
              </AppInput>
            </search>
            <AppIconButton icon="refresh" label="刷新目录" size="sm" :loading="loading" @click="refresh" />
            <AppButton variant="secondary" size="sm" icon="folderPlus" :disabled="progress.active" @click="openCreateFolder">新建文件夹</AppButton>
            <AppButton variant="secondary" size="sm" icon="folderUpload" :disabled="progress.active" @click="uploadDirectory">上传文件夹</AppButton>
            <AppButton variant="primary" size="sm" icon="upload" :disabled="progress.active" @click="uploadFiles">上传文件</AppButton>
          </div>
        </header>

        <div v-if="listFailure" class="error-banner">
          <AppIcon name="alert" :size="15" />
          <span role="alert">第 {{ listFailure.tokens.length }} 页加载失败：{{ listFailure.message }}</span>
          <AppButton variant="ghost" size="sm" @click="loadObjects(listFailure.tokens)">重试</AppButton>
        </div>

        <AppTable
          class="grow"
          v-model:selected="selected"
          :columns="columns"
          :rows="rows"
          :row-key="rowKey"
          :loading="loading"
          :current="currentRowKey"
          selectable
          :selectable-row="(row: ObjectRow) => !row.prefix"
          :label="currentBucket"
          resize-key="s3"
          @row-click="onRowClick"
        >
          <template #cell-key="{ row }">
            <span class="obj" :class="{ 'is-folder': row.prefix }">
              <AppIcon :name="row.prefix ? 'folder' : 'file'" :size="15" class="obj__icon" />
              <span class="obj__name" :title="row.key">{{ displayName(row) }}</span>
            </span>
          </template>
          <template #cell-size="{ row }">
            <span v-if="!row.prefix" class="t-2">{{ humanSize(row.size) }}</span>
          </template>
          <template #cell-lastModified="{ row }">
            <span v-if="!row.prefix" class="t-2">{{ humanTime(row.lastModified) }}</span>
          </template>
          <template #empty>
            <EmptyState
              v-if="!listFailure"
              icon="cloud"
              :title="appliedFilter ? '没有匹配的对象' : '当前目录为空'"
              :description="appliedFilter ? '尝试清空前缀过滤词或切换目录' : '可使用上方按钮上传文件、上传文件夹或新建文件夹'"
            />
          </template>
          <template #actions="{ row }">
            <template v-if="!row.prefix">
              <AppIconButton icon="download" label="下载对象" size="sm" @click="downloadOne(row)" />
              <AppIconButton icon="more" label="更多对象操作" size="sm" @click="menuRow = row; toggleRowMenu($event)" />
            </template>
          </template>
        </AppTable>

        <TablePagination
          :page-size="pageSize"
          :page-size-options="PAGE_SIZES"
          :page="pageTokens.length"
          :row-count="rows.length"
          :can-prev="canPrev"
          :can-next="canNext"
          :loading="loading"
          @update:page-size="onPageSizeChange"
          @prev="prevPage"
          @next="nextPage"
        />
      </template>

      <div v-else class="detail-empty">
        <EmptyState icon="cloud" title="未选择 Bucket" description="从左侧列表选择一个存储桶以浏览和管理文件" />
      </div>
    </main>
  </div>

  <!-- menus -->
  <AppMenu v-model:open="listMenuOpen" :anchor="listMenuAnchor" :items="listMenuItems" />
  <AppMenu v-model:open="rowMenuOpen" :anchor="rowMenuAnchor" :items="rowMenuItems" placement="bottom-end" />

  <!-- create bucket -->
  <AppModal v-model:open="createOpen" title="创建 Bucket" :width="480" :close-on-overlay="!creating" :close-on-esc="!creating">
    <form id="s3-create-bucket-form" class="cb" @submit.prevent="submitCreateBucket">
      <div v-if="createError" class="error-banner" role="alert">
        <AppIcon name="alert" :size="15" />
        <span>{{ createError }}</span>
      </div>
      <AppField label="名称" required hint="3–63 位小写字母、数字、点或连字符">
        <AppInput v-model="cbForm.name" placeholder="my-bucket" mono :disabled="creating" required autofocus />
      </AppField>
      <AppField label="版本控制">
        <AppSwitch v-model="cbForm.versioning" label="版本控制" :disabled="creating" />
      </AppField>
    </form>
    <template #footer>
      <AppButton :disabled="creating" @click="createOpen = false">取消</AppButton>
      <AppButton type="submit" form="s3-create-bucket-form" variant="primary" :loading="creating">创建</AppButton>
    </template>
  </AppModal>

  <!-- create folder -->
  <AppModal v-model:open="folderOpen" title="新建文件夹" :width="480" :close-on-overlay="!creatingFolder" :close-on-esc="!creatingFolder">
    <form id="s3-create-folder-form" class="cb" novalidate @submit.prevent="submitCreateFolder">
      <div class="folder-preview">
        <span class="folder-preview__label">目标路径</span>
        <span class="folder-preview__path mono" :title="folderPreviewPath">{{ folderPreviewPath }}</span>
      </div>
      <div v-if="folderError" id="s3-folder-error" class="error-banner" role="alert">
        <AppIcon name="alert" :size="15" />
        <span>{{ folderError }}</span>
      </div>
      <AppField label="文件夹名称" required hint="支持多级路径，如 logs/2026">
        <AppInput
          ref="folderInputRef"
          v-model="folderName"
          placeholder="new-folder"
          mono
          :disabled="creatingFolder"
          :aria-invalid="folderError ? 'true' : 'false'"
          :aria-describedby="folderError ? 's3-folder-error' : undefined"
          required
          autofocus
          @update:model-value="folderError = ''"
        />
      </AppField>
    </form>
    <template #footer>
      <AppButton :disabled="creatingFolder" @click="folderOpen = false">取消</AppButton>
      <AppButton type="submit" form="s3-create-folder-form" variant="primary" :loading="creatingFolder">创建</AppButton>
    </template>
  </AppModal>

  <!-- copy object -->
  <AppModal v-model:open="copyOpen" title="复制对象" :width="540" :close-on-overlay="!copying" :close-on-esc="!copying">
    <form id="s3-copy-form" class="copy" @submit.prevent="runCopy">
      <div v-if="copyError" class="error-banner" role="alert">
        <AppIcon name="alert" :size="15" />
        <span>{{ copyError }}</span>
      </div>
      <AppField label="源对象">
        <span class="copy__src mono">{{ currentBucket }}/{{ copyForm.srcKey }}</span>
      </AppField>
      <AppField label="目标 Bucket">
        <AppSelect v-model="copyForm.dstBucket" :options="bucketOptions" searchable label="目标 Bucket" />
      </AppField>
      <AppField label="目标 Key" required>
        <AppInput v-model="copyForm.dstKey" mono label="目标 Key" required autofocus :disabled="copying" />
      </AppField>
    </form>
    <template #footer>
      <AppButton :disabled="copying" @click="copyOpen = false">取消</AppButton>
      <AppButton type="submit" form="s3-copy-form" variant="primary" :loading="copying">复制</AppButton>
    </template>
  </AppModal>

  <TransferBar
    v-if="progress.active"
    :label="`${progress.phase === 'upload' ? '上传' : '下载'} ${progress.key}`"
    :detail="progress.detail"
    :value="progress.percent"
  />
</template>

<style scoped>
.grow {
  flex: 1;
  min-height: 0;
}

.breadcrumb {
  min-width: 0;
  overflow: hidden;
}

.breadcrumb__list {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
}

.breadcrumb__item {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.breadcrumb__item + .breadcrumb__item::before {
  content: "›" / "";
  color: var(--text-3);
  font-size: var(--fs-md);
  line-height: 1;
}

.breadcrumb__seg {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 6px;
  border-radius: var(--r-xs);
  font-size: var(--fs-md);
  font-weight: 500;
  color: var(--text-2);
  white-space: nowrap;
  transition:
    color var(--dur-fast) var(--ease),
    background-color var(--dur-fast) var(--ease);
}

.breadcrumb__seg:hover {
  color: var(--text);
  background: var(--bg-hover);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.breadcrumb__seg[aria-current="page"] {
  font-weight: 600;
  color: var(--text);
}

.s3-search {
  display: flex;
}

.detail-head__actions {
  flex-wrap: wrap;
  justify-content: flex-end;
  max-width: 100%;
}

.s3-filter {
  width: 210px;
  flex: none;
}

.obj {
  display: inline-flex;
  align-items: center;
  gap: var(--s2);
  max-width: 100%;
}

.obj__icon {
  color: var(--text-3);
}

.obj.is-folder .obj__icon {
  color: var(--warning);
}

.obj__name {
  overflow: hidden;
  text-overflow: ellipsis;
}

.obj.is-folder .obj__name {
  font-weight: 500;
  color: var(--text);
}

.cb,
.copy {
  display: flex;
  flex-direction: column;
  gap: var(--s3);
}

.copy__src {
  font-size: var(--fs-xs);
  color: var(--text-2);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.folder-preview {
  display: flex;
  flex-direction: column;
  gap: var(--s1);
  padding: var(--s2) var(--s3);
  background: var(--bg-subtle);
  border-block-end: 1px solid var(--border-subtle);
  border-radius: var(--r-sm);
}

.folder-preview__label {
  font-size: var(--fs-xs);
  font-weight: 500;
  color: var(--text-3);
}

.folder-preview__path {
  font-size: var(--fs-xs);
  color: var(--text);
  overflow-wrap: anywhere;
  line-height: 1.45;
}
</style>
