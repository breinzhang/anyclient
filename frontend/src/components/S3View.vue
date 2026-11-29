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
import ConnSwitcher from "./ConnSwitcher.vue";
import { useAnchoredMenu, type MenuItem } from "../lib/menu";
import { useRegionReveal } from "../lib/useRegionReveal";
import { useSplitWidth } from "../lib/useSplitWidth";
import { toast, confirm } from "../lib/feedback";
import { humanSize, humanTime } from "../lib/format";
import { activeS3Conn, errMsg, openConnModal, sidebarOpen } from "../lib/state";
import { onS3Progress } from "../lib/events";
import * as S3 from "../../bindings/github.com/brein/awstool/internal/s3svc/service";
import type {
  BucketInfo,
  ObjectInfo,
  ProgressEvent,
} from "../../bindings/github.com/brein/awstool/internal/s3svc/models";

const { width: listWidth, dragging: resizingList, onResizeStart, resetWidth } = useSplitWidth("s3", 304);
const listReveal = useRegionReveal();

const connName = computed(() => activeS3Conn.value?.name ?? "");

// ------------------------------------------------------------- buckets
const buckets = ref<BucketInfo[]>([]);
const currentBucket = ref("");
const loadingBuckets = ref(false);

async function loadBuckets() {
  if (!connName.value) {
    buckets.value = [];
    return;
  }
  const conn = connName.value;
  loadingBuckets.value = true;
  try {
    const list = (await S3.ListBuckets(conn)) ?? [];
    if (conn !== connName.value) return;
    buckets.value = list;
    if (currentBucket.value && !list.some((b) => b.name === currentBucket.value)) selectBucket("");
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    loadingBuckets.value = false;
  }
}

function selectBucket(name: string) {
  if (name === currentBucket.value) return;
  currentBucket.value = name;
  prefixParts.value = [];
  filter.value = "";
  filterOpen.value = false;
  rows.value = [];
  nextToken.value = "";
  tokenStack.value = [];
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
const cbForm = reactive({ name: "", versioning: false });
const BUCKET_NAME_RE = /^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$/;

function openCreateBucket() {
  cbForm.name = "";
  cbForm.versioning = false;
  createOpen.value = true;
}

async function submitCreateBucket() {
  const name = cbForm.name.trim();
  if (!name) {
    toast("Bucket 名称必填", "error");
    return;
  }
  if (!BUCKET_NAME_RE.test(name)) {
    toast("名称需为 3–63 位小写字母、数字、点或连字符，且以字母或数字开头和结尾", "error");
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
    toast(errMsg(e), "error");
  } finally {
    creating.value = false;
  }
}

async function deleteBucket(name: string) {
  const ok = await confirm({ title: `删除 Bucket ${name}？`, message: "只有空 Bucket 才能删除。", confirmText: "删除" });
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
// Folders (common prefixes) and objects share one list so they read as a
// single directory listing.
type ObjectRow = ObjectInfo & { prefix?: boolean };

const S3_PAGE_KEY = "anyclient.s3.pageSize";
const PAGE_SIZES = [10, 25, 50, 100, 200];
const savedS3PageSize = Number(localStorage.getItem(S3_PAGE_KEY));
const pageSize = ref(PAGE_SIZES.includes(savedS3PageSize) ? savedS3PageSize : 50);

const rows = ref<ObjectRow[]>([]);
const prefixParts = ref<string[]>([]);
const nextToken = ref("");
const tokenStack = ref<string[]>([]);
const currentPageToken = ref("");
const loading = ref(false);
let loadSeq = 0;

const selected = ref<string[]>([]);
const currentRowKey = ref<string | null>(null);

const filter = ref("");
const filterOpen = ref(false);
const filterEl = ref<InstanceType<typeof AppInput> | null>(null);

const prefix = computed(() => prefixParts.value.join(""));

async function loadObjects(token = "", resetStack = true) {
  if (!currentBucket.value || !connName.value) return;
  const bucket = currentBucket.value;
  const seq = ++loadSeq;
  loading.value = true;
  try {
    const res = await S3.ListObjects(connName.value, bucket, prefix.value + filter.value, token, pageSize.value);
    if (seq !== loadSeq || bucket !== currentBucket.value) return;
    const folders: ObjectRow[] = (res.prefixes ?? []).map((p) => ({
      key: p,
      size: 0,
      lastModified: 0,
      etag: "",
      prefix: true,
    }));
    const objects: ObjectRow[] = res.objects ?? [];
    // Folders first, then objects, each group alphabetical — as in a file browser.
    rows.value = [...folders, ...objects].sort(
      (a, b) => Number(!!b.prefix) - Number(!!a.prefix) || displayName(a).localeCompare(displayName(b))
    );
    nextToken.value = res.nextToken ?? "";
    currentPageToken.value = token;
    if (resetStack) tokenStack.value = [];
    selected.value = [];
  } catch (e) {
    if (seq === loadSeq) toast(errMsg(e), "error");
  } finally {
    if (seq === loadSeq) loading.value = false;
  }
}

/** What the row shows: the part of the key below the current folder. */
function displayName(row: ObjectRow): string {
  return row.key.slice(prefix.value.length);
}

function refresh() {
  void loadObjects();
}

function nextPage() {
  if (!nextToken.value) return;
  tokenStack.value.push(currentPageToken.value);
  void loadObjects(nextToken.value, false);
}

function prevPage() {
  const prev = tokenStack.value.pop();
  if (prev === undefined) return;
  void loadObjects(prev, false);
}

const canPrev = computed(() => tokenStack.value.length > 0);
const canNext = computed(() => nextToken.value !== "");

function onPageSizeChange(n: number) {
  pageSize.value = n;
  localStorage.setItem(S3_PAGE_KEY, String(n));
  void loadObjects();
}

function enterPrefix(p: string) {
  prefixParts.value.push(p);
  filter.value = "";
  void loadObjects();
}

function gotoLevel(i: number) {
  // level 0 = bucket root; each part is one level deeper
  prefixParts.value = prefixParts.value.slice(0, i);
  filter.value = "";
  void loadObjects();
}

const pathSegments = computed(() => [
  { name: currentBucket.value, level: 0 },
  ...prefixParts.value.map((p, i) => ({ name: p.replace(/\/$/, ""), level: i + 1 })),
]);

async function toggleFilter() {
  filterOpen.value = !filterOpen.value;
  if (filterOpen.value) {
    // The input mounts with the flag; focus it on the next tick.
    await Promise.resolve();
    filterEl.value?.focus();
  } else if (filter.value) {
    filter.value = "";
    refresh();
  }
}

/** Clearing the box (its ✕) also drops the filter and folds the box away. */
function onFilterInput(v: string) {
  filter.value = v;
  if (v === "" && filterOpen.value) {
    filterOpen.value = false;
    void loadObjects();
  }
}

function onFilterEnter() {
  if (filter.value || prefix.value) void loadObjects();
}

function onFilterEsc() {
  if (filterOpen.value) void toggleFilter();
}

const columns = computed<TableColumn<ObjectRow>[]>(() => [
  { key: "key", title: "Key", mono: true, sortable: true, sticky: true, primary: true, minWidth: "280px", sortValue: displayName },
  { key: "size", title: "大小", align: "right", sortable: true, width: "120px" },
  { key: "lastModified", title: "修改时间", align: "right", sortable: true, width: "176px" },
]);

const rowKey = (row: ObjectRow) => row.key;

function onRowClick(row: ObjectRow) {
  if (row.prefix) {
    enterPrefix(row.key);
    return;
  }
  currentRowKey.value = row.key;
}

const selectedCount = computed(() => selected.value.length);

// ------------------------------------------------------------- progress
const progress = reactive({ active: false, phase: "upload", key: "", percent: 0 });
const offProgress = onS3Progress((p: ProgressEvent) => {
  progress.phase = p.phase;
  progress.key = p.key;
  progress.percent = p.percent;
  progress.active = !p.done;
  if (p.done && p.phase === "upload" && p.bucket === currentBucket.value) refresh();
});
onUnmounted(offProgress);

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
  Object.assign(progress, { active: true, phase: "upload", key: files[0].split(/[\\/]/).pop() ?? files[0], percent: 0 });
  let ok = 0;
  try {
    for (const f of files) {
      const name = f.split(/[\\/]/).pop() ?? f;
      progress.key = name;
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
  const ok = await confirm({ title: `删除 ${displayName(row)}？`, confirmText: "删除" });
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
  const ok = await confirm({ title: `删除选中的 ${keys.length} 个对象？`, confirmText: "删除" });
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

function openCopy(row: ObjectRow) {
  copyForm.srcKey = row.key;
  copyForm.dstBucket = currentBucket.value;
  copyForm.dstKey = `${row.key}.copy`;
  copyOpen.value = true;
}

async function runCopy() {
  copying.value = true;
  try {
    await S3.CopyObject(connName.value, currentBucket.value, copyForm.srcKey, copyForm.dstBucket, copyForm.dstKey);
    toast("已复制");
    copyOpen.value = false;
    if (copyForm.dstBucket === currentBucket.value) refresh();
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    copying.value = false;
  }
}

/** Quick path from the row menu: same key, another bucket. */
async function copyTo(bucket: string, key: string) {
  try {
    await S3.CopyObject(connName.value, currentBucket.value, key, bucket, key);
    toast(`已复制到 ${bucket}`);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// ------------------------------------------------------------- menus
const { open: bucketMenuOpen, anchor: bucketMenuAnchor, toggle: toggleBucketMenu } = useAnchoredMenu();
const { open: listMenuOpen, anchor: listMenuAnchor, toggle: toggleListMenu } = useAnchoredMenu();
const listMenuBucket = ref("");
const { open: rowMenuOpen, anchor: rowMenuAnchor, toggle: toggleRowMenu } = useAnchoredMenu();
const menuRow = ref<ObjectRow | null>(null);

const otherBuckets = computed(() => buckets.value.filter((b) => b.name !== currentBucket.value).map((b) => b.name));

const bucketMenuItems = computed<MenuItem[]>(() => [
  { label: "刷新", icon: "refresh", onSelect: refresh },
  { label: "前缀过滤", icon: "search", onSelect: () => void toggleFilter() },
  { label: "删除 Bucket…", icon: "trash", separator: true, onSelect: () => void deleteBucket(currentBucket.value) },
]);

const listMenuItems = computed<MenuItem[]>(() => [
  { label: "删除 Bucket…", icon: "trash", onSelect: () => void deleteBucket(listMenuBucket.value) },
]);

const rowMenuItems = computed<MenuItem[]>(() => {
  const row = menuRow.value;
  if (!row) return [];
  const items: MenuItem[] = [{ label: "下载", icon: "download", onSelect: () => void downloadOne(row) }];
  if (otherBuckets.value.length) {
    items.push({
      label: "复制到",
      checked: false,
      children: otherBuckets.value.map((b) => ({ label: b, onSelect: () => void copyTo(b, row.key) })),
    });
  }
  items.push({ label: "复制到…", icon: "copy", onSelect: () => openCopy(row) });
  items.push({ label: "删除…", icon: "trash", separator: true, onSelect: () => void deleteOne(row) });
  return items;
});

const bucketOptions = computed(() => buckets.value.map((b) => ({ label: b.name, value: b.name })));
</script>

<template>
  <div v-if="!connName" class="view--empty">
    <EmptyState icon="link" title="未配置连接">
      <AppButton variant="primary" icon="plus" @click="openConnModal('s3')">新建连接</AppButton>
    </EmptyState>
  </div>

  <div v-else class="view" :class="{ 'is-list-collapsed': !sidebarOpen.s3 }" :style="{ '--list-w': `${listWidth}px` }">
    <aside v-show="sidebarOpen.s3" class="view__list" :class="{ 'is-active-region': listReveal.active.value }">
      <header class="list-head">
        <ConnSwitcher service="s3" />
        <AppIconButton icon="refresh" label="刷新" size="sm" class="reveal" :loading="loadingBuckets" @click="loadBuckets" />
        <AppIconButton icon="plus" label="创建 Bucket" size="sm" @click="openCreateBucket" />
      </header>
      <div class="list-body" @scroll.passive="listReveal.onScroll">
        <EmptyState v-if="buckets.length === 0 && !loadingBuckets" icon="cloud" title="没有 Bucket" compact>
          <AppButton size="sm" @click="openCreateBucket">创建 Bucket</AppButton>
        </EmptyState>
        <div
          v-for="b in buckets"
          :key="b.name"
          class="list-row reveal-host"
          :class="{ 'is-active': b.name === currentBucket, 'is-menu-open': listMenuOpen && listMenuBucket === b.name }"
          @click="selectBucket(b.name)"
        >
          <span class="list-row__label" :title="b.name">{{ b.name }}</span>
          <span class="row-tail" @click.stop>
            <AppIconButton
              icon="more"
              label="Bucket 操作"
              size="sm"
              class="reveal"
              @click="listMenuBucket = b.name; toggleListMenu($event)"
            />
          </span>
        </div>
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
          <!-- The path is the title: bucket first, then one segment per folder. -->
          <nav class="path detail-head__title" aria-label="路径">
            <template v-for="(seg, i) in pathSegments" :key="seg.level">
              <AppIcon v-if="i > 0" name="chevronRight" class="path__sep" />
              <button
                type="button"
                class="path__seg"
                :class="{ 'is-current': i === pathSegments.length - 1 }"
                @click="gotoLevel(seg.level)"
              >
                {{ seg.name }}
              </button>
            </template>
          </nav>

          <template v-if="selectedCount > 0">
            <span class="sel-count">已选 {{ selectedCount }} 个</span>
            <AppButton variant="ghost" size="sm" @click="selected = []">取消</AppButton>
            <AppButton size="sm" icon="trash" @click="deleteSelected">删除</AppButton>
          </template>
          <template v-else>
            <AppInput
              v-if="filterOpen"
              ref="filterEl"
              v-model="filter"
              class="s3-filter"
              placeholder="前缀"
              aria-label="前缀过滤"
              clearable
              @update:model-value="onFilterInput"
              @enter="onFilterEnter"
              @esc="onFilterEsc"
            >
              <template #prefix><AppIcon name="search" /></template>
            </AppInput>
            <AppIconButton icon="more" label="更多" @click="toggleBucketMenu($event)" />
            <AppButton variant="primary" icon="upload" @click="uploadFiles">上传文件</AppButton>
          </template>
        </header>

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
          @row-click="onRowClick"
        >
          <template #cell-key="{ row }">
            <span class="obj" :class="{ 'is-folder': row.prefix }">
              <AppIcon v-if="row.prefix" name="folder" class="obj__icon" />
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
            <EmptyState icon="cloud" :title="filter ? '没有匹配的对象' : '空目录'">
              <AppButton variant="primary" size="sm" icon="upload" @click="uploadFiles">上传文件</AppButton>
            </EmptyState>
          </template>
          <template #actions="{ row }">
            <AppIconButton v-if="!row.prefix" icon="more" label="对象操作" size="sm" @click="menuRow = row; toggleRowMenu($event)" />
          </template>
        </AppTable>

        <TablePagination
          :page-size="pageSize"
          :page-size-options="PAGE_SIZES"
          :page="tokenStack.length + 1"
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
        <EmptyState icon="cloud" title="未选择 Bucket" />
      </div>
    </main>
  </div>

  <!-- menus -->
  <AppMenu v-model:open="bucketMenuOpen" :anchor="bucketMenuAnchor" :items="bucketMenuItems" />
  <AppMenu v-model:open="listMenuOpen" :anchor="listMenuAnchor" :items="listMenuItems" />
  <AppMenu v-model:open="rowMenuOpen" :anchor="rowMenuAnchor" :items="rowMenuItems" />

  <!-- create bucket -->
  <AppModal v-model:open="createOpen" title="创建 Bucket" :width="480" :close-on-overlay="!creating" :close-on-esc="!creating">
    <div class="cb">
      <AppField label="名称">
        <AppInput v-model="cbForm.name" placeholder="my-bucket" :disabled="creating" autofocus @enter="submitCreateBucket" />
      </AppField>
      <AppField label="版本控制">
        <AppSwitch v-model="cbForm.versioning" label="版本控制" :disabled="creating" />
      </AppField>
    </div>
    <template #footer>
      <AppButton :disabled="creating" @click="createOpen = false">取消</AppButton>
      <AppButton variant="primary" :loading="creating" @click="submitCreateBucket">创建</AppButton>
    </template>
  </AppModal>

  <!-- copy object -->
  <AppModal v-model:open="copyOpen" title="复制对象" :width="560" :close-on-overlay="!copying" :close-on-esc="!copying">
    <div class="copy">
      <AppField label="源">
        <span class="copy__src mono selectable">{{ currentBucket }}/{{ copyForm.srcKey }}</span>
      </AppField>
      <AppField label="目标 Bucket">
        <AppSelect v-model="copyForm.dstBucket" :options="bucketOptions" searchable label="目标 Bucket" />
      </AppField>
      <AppField label="目标 Key">
        <AppInput v-model="copyForm.dstKey" mono label="目标 Key" autofocus :disabled="copying" @enter="runCopy" />
      </AppField>
    </div>
    <template #footer>
      <AppButton :disabled="copying" @click="copyOpen = false">取消</AppButton>
      <AppButton variant="primary" :loading="copying" @click="runCopy">复制</AppButton>
    </template>
  </AppModal>

  <TransferBar
    v-if="progress.active"
    :label="`${progress.phase === 'upload' ? '上传' : '下载'} ${progress.key}`"
    :value="progress.percent"
  />
</template>

<style scoped>
.sel-count {
  font-size: 14px;
  color: var(--text-2);
  margin-right: var(--s2);
}

.path {
  display: flex;
  align-items: center;
  gap: var(--s2);
  overflow: hidden;
}

.path__sep {
  color: var(--text-2);
}

.path__seg {
  font: var(--text-title);
  font-weight: 400;
  color: var(--text-2);
  padding: var(--s1) 0;
  border-radius: var(--r-sm);
  white-space: nowrap;
  transition: color var(--dur-fast) var(--ease);
}

.path__seg:hover {
  color: var(--text);
}

.path__seg.is-current {
  font-weight: 600;
  color: var(--text);
}

.s3-filter {
  width: 240px;
  flex: none;
}

.obj {
  display: inline-flex;
  align-items: center;
  gap: var(--s2);
  max-width: 100%;
}

.obj__icon {
  color: var(--text-2);
}

.obj__name {
  overflow: hidden;
  text-overflow: ellipsis;
}

.obj.is-folder .obj__name {
  color: var(--text-2);
}

.cb,
.copy {
  display: flex;
  flex-direction: column;
  gap: var(--s5);
}

.copy__src {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
