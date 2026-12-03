<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import AppButton from "./ui/AppButton.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppInput from "./ui/AppInput.vue";
import AppNumberInput from "./ui/AppNumberInput.vue";
import AppCheckbox from "./ui/AppCheckbox.vue";
import AppSelect, { type SelectOption } from "./ui/AppSelect.vue";
import AppSegmented from "./ui/AppSegmented.vue";
import AppModal from "./ui/AppModal.vue";
import AppField from "./ui/AppField.vue";
import AppMenu from "./ui/AppMenu.vue";
import AppIcon from "./ui/AppIcon.vue";
import EmptyState from "./ui/EmptyState.vue";
import HashEditor from "./HashEditor.vue";
import ZSetEditor from "./ZSetEditor.vue";
import RedisConsole from "./RedisConsole.vue";
import { useAnchoredMenu, type MenuItem } from "../lib/menu";
import { useSplitWidth } from "../lib/useSplitWidth";
import { copyText } from "../lib/clipboard";
import { toast, confirm, prompt } from "../lib/feedback";
import { fmtTTL, humanSize } from "../lib/format";
import { activeRedisConn, errMsg, openConnModal, sidebarOpen } from "../lib/state";
import * as Redis from "../../bindings/github.com/brein/awstool/internal/redissvc/service";
import type { KeyInfo, KeyValue, RedisInfo, StreamEntry, ZItem } from "../../bindings/github.com/brein/awstool/internal/redissvc/models";

const { width: listWidth, dragging: resizingList, onResizeStart, resetWidth } = useSplitWidth("redis", 284);
const {
  width: streamIdWidth,
  dragging: resizingStreamCol,
  onResizeStart: onStreamColStart,
  resetWidth: resetStreamColWidth,
} = useSplitWidth("colw.redis.stream", 168, 120, 480);
const connName = computed(() => activeRedisConn.value?.name ?? "");

function typeBadgeClass(type: string): string {
  switch (type.toLowerCase()) {
    case "string":
      return "badge--str";
    case "hash":
      return "badge--hash";
    case "list":
      return "badge--list";
    case "set":
      return "badge--set";
    case "zset":
      return "badge--zset";
    case "stream":
      return "badge--stream";
    default:
      return "";
  }
}

// ------------------------------------------------------------- overview
const info = ref<RedisInfo | null>(null);
const summary = computed(() => {
  const i = info.value;
  if (!i) return "";
  return [
    i.mode === "cluster" ? `cluster · ${i.nodes?.length ?? 0} 节点` : "standalone",
    i.version,
    i.usedMemory,
  ]
    .filter(Boolean)
    .join(" · ");
});

async function loadInfo() {
  info.value = null;
  if (!connName.value) return;
  try {
    info.value = await Redis.Info(connName.value);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// ------------------------------------------------------------- key list
const keys = ref<KeyInfo[]>([]);
const cursor = ref("");
const pattern = ref("");
const loadingKeys = ref(false);
const checked = ref<string[]>([]);
let scanSeq = 0;

const checkedSet = computed(() => new Set(checked.value));
const allKeysChecked = computed(() => keys.value.length > 0 && keys.value.every((k) => checkedSet.value.has(k.name)));
const someKeysChecked = computed(() => !allKeysChecked.value && keys.value.some((k) => checkedSet.value.has(k.name)));

function isChecked(name: string) {
  return checkedSet.value.has(name);
}

function toggleChecked(name: string, v: boolean) {
  checked.value = v ? [...new Set([...checked.value, name])] : checked.value.filter((k) => k !== name);
}

function toggleAllKeys() {
  checked.value = allKeysChecked.value ? [] : keys.value.map((k) => k.name);
}

async function scanKeys(reset = true) {
  if (!connName.value) {
    keys.value = [];
    return;
  }
  const seq = ++scanSeq;
  loadingKeys.value = true;
  try {
    const res = await Redis.ScanKeys(connName.value, pattern.value, reset ? "0" : cursor.value, 50);
    if (seq !== scanSeq) return;
    const page = res.keys ?? [];
    keys.value = reset ? page : keys.value.concat(page);
    cursor.value = res.nextCursor ?? "";
    if (reset) checked.value = [];
  } catch (e) {
    if (seq === scanSeq) toast(errMsg(e), "error");
  } finally {
    if (seq === scanSeq) loadingKeys.value = false;
  }
}

function loadMore() {
  if (!cursor.value) return;
  void scanKeys(false);
}

async function rescan() {
  await scanKeys(true);
  await loadInfo();
}

const detailMode = ref<"browser" | "console">("browser");
const consoleRef = ref<InstanceType<typeof RedisConsole> | null>(null);
const consoleEntryCount = ref(0);
const DETAIL_MODES = [
  { label: "键值浏览", value: "browser" },
  { label: "命令控制台", value: "console" },
] as const;

function onConsoleMutated() {
  void scanKeys(true);
  void loadInfo();
  if (selectedKey.value) void loadKv();
}

// ------------------------------------------------------------- key detail
const selectedKey = ref("");
const kv = ref<KeyValue | null>(null);
const loadingKv = ref(false);
const savingValue = ref(false);

const strEdit = ref("");
const hashRows = ref<{ field: string; value: string }[]>([]);
const hashOriginal = ref<Map<string, string>>(new Map());
const linesEdit = ref("");
const zsetRows = ref<{ member: string; score: number }[]>([]);
const ttlInput = ref<number | null>(null);
const ttlEditing = ref(false);
const ttlUserChanged = ref(false);

const valBoxRef = ref<HTMLElement | null>(null);
const valTextareaRef = ref<HTMLTextAreaElement | null>(null);
const valBoxHeight = ref<number | null>(null);
const valBoxWidth = ref<number | null>(null);
const resizingVal = ref(false);

const snapshot = ref("");

const EDITABLE = ["string", "hash", "list", "set", "zset"];
const canEdit = computed(() => !!kv.value && EDITABLE.includes(kv.value.type));

const live = computed(
  () => JSON.stringify({ s: strEdit.value, h: hashRows.value, l: linesEdit.value, z: zsetRows.value })
);
const dirty = computed(() => canEdit.value && live.value !== snapshot.value);

const parsedJson = computed(() => {
  if (kv.value?.type !== "string") return null;
  const trimmed = strEdit.value.trim();
  if (!trimmed || (!trimmed.startsWith("{") && !trimmed.startsWith("["))) return null;
  try {
    const parsed = JSON.parse(trimmed);
    return typeof parsed === "object" && parsed !== null ? parsed : null;
  } catch {
    return null;
  }
});

const valueMeta = computed(() => {
  const v = kv.value;
  if (!v) return "";
  switch (v.type) {
    case "string":
      return humanSize(new TextEncoder().encode(strEdit.value).length);
    case "hash":
      return `${hashRows.value.length} 个字段`;
    case "list":
    case "set":
      return `${linesOf(linesEdit.value).length} 项`;
    case "zset":
      return `${zsetRows.value.length} 个成员`;
    case "stream":
      return `${(v.stream ?? []).length} 条记录`;
    default:
      return "";
  }
});

function formatJson() {
  if (parsedJson.value === null) return;
  strEdit.value = JSON.stringify(parsedJson.value, null, 2);
  void fitValBoxHeight(false);
}

function minifyJson() {
  if (parsedJson.value === null) return;
  strEdit.value = JSON.stringify(parsedJson.value);
  void fitValBoxHeight(false);
}

function copyValue() {
  const v = kv.value;
  if (!v) return;
  switch (v.type) {
    case "string":
      void copyText(strEdit.value, "Value");
      break;
    case "hash": {
      const obj: Record<string, string> = {};
      for (const r of hashRows.value) {
        if (r.field) obj[r.field] = r.value;
      }
      void copyText(JSON.stringify(obj, null, 2), "Value");
      break;
    }
    case "list":
    case "set":
      void copyText(linesEdit.value, "Value");
      break;
    case "zset":
      void copyText(JSON.stringify(zsetRows.value, null, 2), "Value");
      break;
    case "stream":
      void copyText(JSON.stringify(v.stream ?? [], null, 2), "Value");
      break;
  }
}

async function fitValBoxHeight(resetWidth = false) {
  await nextTick();
  if (resetWidth) valBoxWidth.value = null;
  const ta = valTextareaRef.value;
  const box = valBoxRef.value;
  if (!ta || !box) return;
  const prev = ta.style.height;
  ta.style.height = "0px";
  const natural = ta.scrollHeight + 8;
  ta.style.height = prev;
  const top = box.getBoundingClientRect().top;
  const maxH = Math.max(180, window.innerHeight - top - 56);
  valBoxHeight.value = Math.max(160, Math.min(natural, maxH));
}

let valDragStartX = 0;
let valDragStartY = 0;
let valDragStartW = 0;
let valDragStartH = 0;
let valDragParentW = 0;
let valHandleEl: HTMLElement | null = null;

function onValResizeMove(e: PointerEvent) {
  if (!resizingVal.value) return;
  valBoxHeight.value = Math.round(Math.max(140, Math.min(2400, valDragStartH + (e.clientY - valDragStartY))));
  const dx = e.clientX - valDragStartX;
  if (Math.abs(dx) > 4 && valDragParentW > 0) {
    const nextW = Math.round(Math.max(320, Math.min(valDragParentW, valDragStartW + dx)));
    valBoxWidth.value = nextW >= valDragParentW - 8 ? null : nextW;
  }
}

function stopValResize(e?: PointerEvent) {
  if (!resizingVal.value) return;
  resizingVal.value = false;
  if (e && valHandleEl?.hasPointerCapture(e.pointerId)) {
    valHandleEl.releasePointerCapture(e.pointerId);
  }
  valHandleEl = null;
  window.removeEventListener("pointermove", onValResizeMove);
  window.removeEventListener("pointerup", stopValResize);
  window.removeEventListener("pointercancel", stopValResize);
}

function onValResizeStart(e: PointerEvent) {
  if (e.button !== 0 || !valBoxRef.value) return;
  e.preventDefault();
  resizingVal.value = true;
  valDragStartX = e.clientX;
  valDragStartY = e.clientY;
  valDragStartW = valBoxRef.value.offsetWidth;
  valDragStartH = valBoxRef.value.offsetHeight;
  valDragParentW = valBoxRef.value.parentElement?.clientWidth ?? valDragStartW;
  valHandleEl = e.currentTarget as HTMLElement | null;
  valHandleEl?.setPointerCapture(e.pointerId);
  window.addEventListener("pointermove", onValResizeMove);
  window.addEventListener("pointerup", stopValResize);
  window.addEventListener("pointercancel", stopValResize);
}

function fillBuffers(v: KeyValue) {
  ttlEditing.value = false;
  ttlUserChanged.value = false;
  ttlInput.value = v.ttl > 0 ? v.ttl : null;
  strEdit.value = v.str ?? "";
  hashOriginal.value = new Map(Object.entries(v.map ?? {}).map(([k, val]) => [k, val ?? ""]));
  hashRows.value = Object.entries(v.map ?? {}).map(([field, value]) => ({ field, value: value ?? "" }));
  linesEdit.value = (v.list ?? v.set ?? []).join("\n");
  zsetRows.value = (v.zset ?? []).map((z) => ({ member: z.member, score: z.score }));
  snapshot.value = JSON.stringify({ s: strEdit.value, h: hashRows.value, l: linesEdit.value, z: zsetRows.value });
}

function revertChanges() {
  if (kv.value) fillBuffers(kv.value);
}

async function openKey(name: string) {
  detailMode.value = "browser";
  if (name === selectedKey.value) return;
  selectedKey.value = name;
  await loadKv();
}

async function loadKv() {
  if (!connName.value || !selectedKey.value) {
    kv.value = null;
    return;
  }
  const name = selectedKey.value;
  loadingKv.value = true;
  try {
    const v = await Redis.GetKey(connName.value, name);
    if (name !== selectedKey.value) return;
    kv.value = v;
    fillBuffers(v);
    syncListTTL();
    if (v.type === "string" || v.type === "list" || v.type === "set") {
      void fitValBoxHeight(true);
    }
  } catch (e) {
    if (name === selectedKey.value) toast(errMsg(e), "error");
  } finally {
    loadingKv.value = false;
  }
}

function syncListTTL() {
  const it = keys.value.find((k) => k.name === selectedKey.value);
  if (it && kv.value) it.ttl = kv.value.ttl;
}

function linesOf(text: string): string[] {
  return text
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l !== "");
}

async function saveValue() {
  const v = kv.value;
  if (!v) return;
  const key = selectedKey.value;
  const ttl = ttlUserChanged.value ? (ttlInput.value ?? 0) : (v.ttl > 0 ? v.ttl : 0);
  savingValue.value = true;
  try {
    switch (v.type) {
      case "string":
        await Redis.SetString(connName.value, key, strEdit.value, ttl);
        break;
      case "hash": {
        const seen = new Set<string>();
        for (const row of hashRows.value) {
          if (!row.field) {
            toast("存在未填写的字段名", "error");
            return;
          }
          seen.add(row.field);
          const orig = hashOriginal.value.get(row.field);
          if (orig === undefined || orig !== row.value) {
            await Redis.HashSetField(connName.value, key, row.field, row.value);
          }
        }
        const removed = [...hashOriginal.value.keys()].filter((f) => !seen.has(f));
        if (removed.length) await Redis.HashDelFields(connName.value, key, removed);
        if (ttl !== (v.ttl > 0 ? v.ttl : 0)) await Redis.SetTTL(connName.value, key, ttl);
        break;
      }
      case "list":
        await Redis.SetList(connName.value, key, linesOf(linesEdit.value), ttl);
        break;
      case "set":
        await Redis.SetSet(connName.value, key, linesOf(linesEdit.value), ttl);
        break;
      case "zset": {
        const items: ZItem[] = [];
        for (const row of zsetRows.value) {
          if (!row.member) {
            toast("存在未填写的成员", "error");
            return;
          }
          items.push({ member: row.member, score: Number(row.score) });
        }
        await Redis.SetZSet(connName.value, key, items, ttl);
        break;
      }
    }
    toast("已保存");
    await loadKv();
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    savingValue.value = false;
  }
}

function onTtlFocus() {
  ttlEditing.value = true;
  ttlUserChanged.value = false;
}

function onTtlInput(v: number | null) {
  ttlInput.value = v;
  if (ttlEditing.value) ttlUserChanged.value = true;
}

function onTtlBlur() {
  ttlEditing.value = false;
  if (ttlUserChanged.value) {
    void commitTtl();
  } else if (kv.value) {
    ttlInput.value = kv.value.ttl > 0 ? kv.value.ttl : null;
  }
}

async function commitTtl() {
  const v = kv.value;
  if (!v || !selectedKey.value) return;
  const next = ttlInput.value ?? 0;
  ttlUserChanged.value = false;
  ttlEditing.value = false;
  if (next === (v.ttl > 0 ? v.ttl : 0)) {
    ttlInput.value = v.ttl > 0 ? v.ttl : null;
    return;
  }
  try {
    await Redis.SetTTL(connName.value, selectedKey.value, next);
    toast(next > 0 ? `TTL 已设为 ${next}s` : "已移除过期时间");
    v.ttl = next > 0 ? next : -1;
    ttlInput.value = next > 0 ? next : null;
    syncListTTLAfterTtl(next);
    await loadKv();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

function syncListTTLAfterTtl(next: number) {
  const it = keys.value.find((k) => k.name === selectedKey.value);
  if (it) it.ttl = next > 0 ? next : -1;
}

async function renameKey(name: string) {
  const next = await prompt({ title: "重命名 Key", label: "新名称", value: name, mono: true, confirmText: "重命名" });
  if (next === null) return;
  const renamed = next.trim();
  if (!renamed || renamed === name) return;
  try {
    await Redis.RenameKey(connName.value, name, renamed);
    toast(`已重命名为 ${renamed}`);
    if (name === selectedKey.value) {
      selectedKey.value = renamed;
      await loadKv();
    }
    await scanKeys(true);
    checked.value = checked.value.filter((k) => k !== name);
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

async function deleteKeys(names: string[]) {
  if (names.length === 0) return;
  const title = names.length === 1 ? `删除 ${names[0]}？` : `删除选中的 ${names.length} 个 Key？`;
  const ok = await confirm({ title, confirmText: "删除", destructive: true });
  if (!ok) return;
  try {
    const n = await Redis.DeleteKeys(connName.value, names);
    toast(`已删除 ${n} 个 Key`);
    if (names.includes(selectedKey.value)) {
      selectedKey.value = "";
      kv.value = null;
    }
    checked.value = checked.value.filter((k) => !names.includes(k));
    await rescan();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

// ------------------------------------------------------------- new key
const newOpen = ref(false);
const newError = ref("");
const newKey = ref("");
const newType = ref("string");
const newTTL = ref<number | null>(null);
const newStr = ref("");
const newHash = ref<{ field: string; value: string }[]>([]);
const newLines = ref("");
const newZset = ref<{ member: string; score: number }[]>([]);
const newStream = ref<{ id: string; text: string }[]>([]);
const newSaving = ref(false);

const KEY_TYPES: SelectOption[] = ["string", "hash", "list", "set", "zset", "stream"].map((t) => ({
  label: t,
  value: t,
}));

function openNewKey() {
  newError.value = "";
  newKey.value = "";
  newType.value = "string";
  newTTL.value = null;
  newStr.value = "";
  newHash.value = [];
  newLines.value = "";
  newZset.value = [];
  newStream.value = [];
  newOpen.value = true;
}

function parseFields(text: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const part of text.split(/\s+/).filter(Boolean)) {
    const i = part.indexOf("=");
    if (i > 0) out[part.slice(0, i)] = part.slice(i + 1);
  }
  return out;
}

async function createKey() {
  newError.value = "";
  const key = newKey.value.trim();
  if (!key) {
    newError.value = "请填写 Key 名称";
    return;
  }
  const ttl = newTTL.value ?? 0;
  newSaving.value = true;
  try {
    switch (newType.value) {
      case "string":
        await Redis.SetString(connName.value, key, newStr.value, ttl);
        break;
      case "hash": {
        const fields: Record<string, string> = {};
        for (const row of newHash.value) {
          if (!row.field) {
            newError.value = "存在未填写的字段名";
            return;
          }
          fields[row.field] = row.value;
        }
        await Redis.SetHash(connName.value, key, fields, ttl);
        break;
      }
      case "list":
        await Redis.SetList(connName.value, key, linesOf(newLines.value), ttl);
        break;
      case "set":
        await Redis.SetSet(connName.value, key, linesOf(newLines.value), ttl);
        break;
      case "zset": {
        const items: ZItem[] = [];
        for (const row of newZset.value) {
          if (!row.member) {
            newError.value = "存在未填写的成员";
            return;
          }
          items.push({ member: row.member, score: Number(row.score) });
        }
        await Redis.SetZSet(connName.value, key, items, ttl);
        break;
      }
      case "stream": {
        const entries: StreamEntry[] = newStream.value
          .map((e) => ({ id: e.id.trim() || "*", fields: parseFields(e.text) }))
          .filter((e) => Object.keys(e.fields).length > 0);
        if (entries.length === 0) {
          newError.value = "至少填写一条记录的字段 (field=value)";
          return;
        }
        await Redis.SetStream(connName.value, key, entries, ttl, true);
        break;
      }
    }
    toast(`已创建 ${key}`);
    newOpen.value = false;
    await rescan();
    await openKey(key);
  } catch (e) {
    newError.value = errMsg(e);
  } finally {
    newSaving.value = false;
  }
}

// ------------------------------------------------------------- lifecycle
watch(connName, () => {
  selectedKey.value = "";
  kv.value = null;
  checked.value = [];
  keys.value = [];
  cursor.value = "";
  scanKeys(true);
  loadInfo();
});

let ttlTimer: number | null = null;

function tickTtlCountdown() {
  for (const k of keys.value) {
    if (k.ttl > 0) k.ttl = Math.max(0, k.ttl - 1);
  }
  if (kv.value && kv.value.ttl > 0) {
    kv.value.ttl = Math.max(0, kv.value.ttl - 1);
    if (!ttlEditing.value) {
      ttlInput.value = kv.value.ttl;
    }
  }
}

function onShortcutSave(e: KeyboardEvent) {
  if (
    detailMode.value === "browser" &&
    (e.metaKey || e.ctrlKey) &&
    e.key.toLowerCase() === "s" &&
    dirty.value &&
    !savingValue.value &&
    !newOpen.value
  ) {
    e.preventDefault();
    void saveValue();
  }
}

onMounted(() => {
  scanKeys(true);
  loadInfo();
  ttlTimer = window.setInterval(tickTtlCountdown, 1000);
  window.addEventListener("keydown", onShortcutSave);
});

// ------------------------------------------------------------- menus
const { open: keyMenuOpen, anchor: keyMenuAnchor, toggle: toggleKeyMenu } = useAnchoredMenu();
const menuKeyName = ref("");

const keyMenuItems = computed<MenuItem[]>(() => [
  { label: "复制 Key", icon: "copy", onSelect: () => void copyText(menuKeyName.value, "Key") },
  { label: "重命名…", icon: "pen", onSelect: () => void renameKey(menuKeyName.value) },
  { label: "删除…", icon: "trash", danger: true, separator: true, onSelect: () => void deleteKeys([menuKeyName.value]) },
]);

onUnmounted(() => {
  scanSeq++;
  if (ttlTimer !== null) {
    clearInterval(ttlTimer);
    ttlTimer = null;
  }
  window.removeEventListener("keydown", onShortcutSave);
  stopValResize();
});
</script>

<template>
  <main v-if="!connName" class="view--empty">
    <EmptyState
      icon="link"
      title="尚未配置 Redis 连接"
      description="添加一个本地或远程 Redis 实例连接以浏览和编辑键值"
    >
      <AppButton variant="primary" icon="plus" @click="openConnModal('redis')">新建连接</AppButton>
    </EmptyState>
  </main>

  <div v-else class="view" :class="{ 'is-list-collapsed': !sidebarOpen.redis }" :style="{ '--list-w': `${listWidth}px` }">
    <aside v-show="sidebarOpen.redis" class="view__list" aria-label="Key 列表">
      <div v-if="summary" class="redis-summary mono" :title="summary">{{ summary }}</div>

      <div class="list-section">
        <template v-if="checked.length > 0">
          <div class="redis-batch-bar">
            <AppCheckbox
              :model-value="allKeysChecked"
              :indeterminate="someKeysChecked"
              :disabled="keys.length === 0"
              label="全选"
              @update:model-value="toggleAllKeys"
            />
            <span class="list-head__count">已选 {{ checked.length }}</span>
            <AppButton variant="ghost" size="sm" @click="checked = []">取消</AppButton>
            <AppButton variant="danger-solid" size="sm" icon="trash" @click="deleteKeys([...checked])">删除</AppButton>
          </div>
        </template>
        <template v-else>
          <span class="list-section__title">Keys ({{ keys.length }}{{ cursor ? "+" : "" }})</span>
          <span class="list-section__actions">
            <AppIconButton icon="refresh" label="刷新 Keys" size="sm" :loading="loadingKeys" @click="rescan" />
            <AppIconButton icon="plus" label="新建 Key" size="sm" @click="openNewKey" />
          </span>
        </template>
      </div>

      <search class="list-search">
        <AppInput v-model="pattern" type="search" size="sm" placeholder="匹配 pattern，如 user:*" aria-label="匹配 pattern" clearable @enter="scanKeys(true)">
          <template #prefix><AppIcon name="search" :size="14" /></template>
        </AppInput>
      </search>

      <div class="list-body">
        <EmptyState v-if="keys.length === 0 && !loadingKeys" icon="bolt" :title="pattern ? '没有匹配的 Key' : '暂无 Key'" compact />
        <ul v-else role="list">
          <li
            v-for="k in keys"
            :key="k.name"
            class="list-row redis-key-row reveal-host"
            :class="{ 'is-active': k.name === selectedKey, 'is-menu-open': keyMenuOpen && menuKeyName === k.name }"
          >
            <span
              class="list-row__check row-action"
              :class="{ 'is-visible': isChecked(k.name) || checked.length > 0 }"
            >
              <AppCheckbox
                :model-value="isChecked(k.name)"
                :label="`选择 ${k.name}`"
                @update:model-value="(v: boolean) => toggleChecked(k.name, v)"
              />
            </span>
            <button type="button" class="redis-key-btn" @click="openKey(k.name)">
              <span class="redis-key-btn__name mono" :title="k.name">{{ k.name }}</span>
              <span class="redis-key-btn__meta">
                <span class="badge badge--mono" :class="typeBadgeClass(k.type)">{{ k.type }}</span>
                <span
                  class="ttl-tag"
                  :class="{ 'is-expired': k.ttl === 0, 'is-soon': k.ttl > 0 && k.ttl < 60 }"
                >
                  {{ fmtTTL(k.ttl) }}
                </span>
              </span>
            </button>
            <span class="row-tail">
              <AppIconButton
                icon="more"
                :label="`${k.name} Key 操作`"
                size="sm"
                class="row-action"
                @click="menuKeyName = k.name; toggleKeyMenu($event)"
              />
            </span>
          </li>
        </ul>
        <button v-if="cursor" type="button" class="load-more" :disabled="loadingKeys" @click="loadMore">
          {{ loadingKeys ? "加载中…" : "加载更多 Key" }}
        </button>
      </div>
    </aside>

    <div
      v-show="sidebarOpen.redis"
      class="view__resizer"
      :class="{ 'is-dragging': resizingList }"
      title="拖拽调整侧边栏宽度，双击重置"
      @pointerdown="onResizeStart"
      @dblclick="resetWidth"
    />

    <main class="view__detail">
      <div class="redis-mode-bar">
        <AppSegmented v-model="detailMode" :options="DETAIL_MODES" label="工作区模式" />
        <div v-if="detailMode === 'console'" class="redis-mode-bar__right">
          <span v-if="summary" class="redis-mode-bar__meta mono">{{ summary }}</span>
          <AppButton
            v-if="consoleEntryCount > 0"
            variant="ghost"
            size="sm"
            icon="eraser"
            @click="consoleRef?.clearFeed()"
          >
            清空输出
          </AppButton>
        </div>
      </div>

      <div v-show="detailMode === 'browser'" class="redis-pane">
        <template v-if="kv">
        <header class="detail-head">
          <div class="detail-head__title-wrap">
            <span class="badge badge--mono" :class="typeBadgeClass(kv.type)">{{ kv.type }}</span>
            <h1 class="detail-head__title t-title redis-key" :title="kv.key">{{ kv.key }}</h1>
            <AppIconButton icon="copy" label="复制 Key" size="sm" @click="copyText(kv.key, 'Key')" />
            <span v-if="dirty" class="badge badge--warning">未保存</span>
          </div>

          <div class="detail-head__actions">
            <div class="ttl-wrap">
              <label for="redis-ttl-input" class="ttl-wrap__label">TTL</label>
              <AppNumberInput
                id="redis-ttl-input"
                :model-value="ttlInput"
                class="ttl"
                size="sm"
                :min="0"
                placeholder="∞"
                label="TTL 秒 (回车生效)"
                mono
                @update:model-value="onTtlInput"
                @focus="onTtlFocus"
                @blur="onTtlBlur"
                @enter="commitTtl"
              />
              <span class="ttl-wrap__unit">s</span>
            </div>
            <AppIconButton icon="refresh" label="刷新键值" size="sm" :loading="loadingKv" @click="loadKv" />
            <AppIconButton icon="pen" label="重命名 Key" size="sm" @click="renameKey(selectedKey)" />
            <AppIconButton icon="trash" variant="danger" label="删除 Key" size="sm" @click="deleteKeys([selectedKey])" />
            <template v-if="dirty">
              <AppButton variant="ghost" size="sm" :disabled="savingValue" @click="revertChanges">还原</AppButton>
              <AppButton variant="primary" size="sm" :loading="savingValue" @click="saveValue">保存</AppButton>
            </template>
          </div>
        </header>

        <section class="redis-detail-region">
          <div class="redis-toolbar" role="toolbar" aria-label="值操作">
            <span class="redis-toolbar__info t-2 mono">{{ valueMeta }}</span>
            <div class="redis-toolbar__actions">
              <template v-if="kv.type === 'string' && parsedJson !== null">
                <AppButton variant="ghost" size="sm" icon="code" @click="formatJson">格式化 JSON</AppButton>
                <AppButton variant="ghost" size="sm" icon="minimize" @click="minifyJson">压缩 JSON</AppButton>
              </template>
              <AppButton variant="secondary" size="sm" icon="copy" @click="copyValue">复制值</AppButton>
            </div>
          </div>

          <div class="redis-editor">
            <div
              v-if="kv.type === 'string' || kv.type === 'list' || kv.type === 'set'"
              ref="valBoxRef"
              class="redis-val-box"
              :style="{
                height: valBoxHeight ? `${valBoxHeight}px` : undefined,
                width: valBoxWidth ? `${valBoxWidth}px` : '100%',
              }"
            >
              <textarea
                v-if="kv.type === 'string'"
                ref="valTextareaRef"
                v-model="strEdit"
                class="redis-val-textarea mono"
                aria-label="值"
                spellcheck="false"
              />
              <textarea
                v-else
                ref="valTextareaRef"
                v-model="linesEdit"
                class="redis-val-textarea mono"
                aria-label="元素列表 (每行一项)"
                spellcheck="false"
              />
              <div
                class="redis-val-box__handle"
                :class="{ 'is-visible': resizingVal }"
                title="拖拽调整尺寸，双击自适应"
                @pointerdown="onValResizeStart"
                @dblclick="fitValBoxHeight(true)"
              >
                <AppIcon name="resizeHandle" :size="14" />
              </div>
            </div>
            <HashEditor v-else-if="kv.type === 'hash'" v-model="hashRows" class="redis-editor__rows" />
            <ZSetEditor v-else-if="kv.type === 'zset'" v-model="zsetRows" class="redis-editor__rows" />
            <div v-else-if="kv.type === 'stream'" class="stream">
              <div v-if="(kv.stream ?? []).length > 0" class="stream__head">
                <span class="stream__id mono" :style="{ width: `${streamIdWidth}px` }">Entry ID</span>
                <span
                  class="stream__col-resizer"
                  :class="{ 'is-dragging': resizingStreamCol }"
                  role="separator"
                  aria-orientation="vertical"
                  aria-label="调整 ID 列宽"
                  title="拖拽调整列宽，双击重置"
                  @pointerdown="onStreamColStart"
                  @dblclick="resetStreamColWidth"
                />
                <span class="stream__fields-head">Fields</span>
              </div>
              <div v-for="e in kv.stream ?? []" :key="e.id" class="stream__row">
                <span class="stream__id mono t-2" :style="{ width: `${streamIdWidth}px` }">{{ e.id }}</span>
                <span class="stream__fields mono">{{ JSON.stringify(e.fields) }}</span>
              </div>
              <EmptyState v-if="(kv.stream ?? []).length === 0" icon="bolt" title="暂无 Stream 记录" compact />
            </div>
            <EmptyState v-else icon="bolt" title="该类型暂不支持在线编辑" />
          </div>
        </section>
        </template>

        <div v-else class="detail-empty">
          <EmptyState icon="bolt" title="未选择 Key" description="从左侧列表选择一个 Redis Key 以查看或编辑其内容">
            <AppButton variant="secondary" size="sm" icon="terminal" @click="detailMode = 'console'">
              打开命令控制台
            </AppButton>
          </EmptyState>
        </div>
      </div>

      <RedisConsole
        v-show="detailMode === 'console'"
        ref="consoleRef"
        :conn-name="connName"
        :endpoint-label="summary"
        :visible="detailMode === 'console'"
        @mutated="onConsoleMutated"
        @update:count="consoleEntryCount = $event"
      />
    </main>
  </div>

  <!-- menus -->
  <AppMenu v-model:open="keyMenuOpen" :anchor="keyMenuAnchor" :items="keyMenuItems" />

  <!-- new key -->
  <AppModal v-model:open="newOpen" title="新建 Redis Key" :width="680" :close-on-overlay="!newSaving" :close-on-esc="!newSaving">
    <form id="redis-new-key-form" class="nk" @submit.prevent="createKey">
      <div v-if="newError" class="error-banner" role="alert">
        <AppIcon name="alert" :size="15" />
        <span>{{ newError }}</span>
      </div>
      <AppField label="Key" required>
        <AppInput v-model="newKey" placeholder="user:1" mono :disabled="newSaving" required autofocus />
      </AppField>
      <div class="nk__pair">
        <AppField label="类型">
          <AppSelect v-model="newType" :options="KEY_TYPES" label="类型" :disabled="newSaving" />
        </AppField>
        <AppField label="TTL 秒">
          <AppNumberInput v-model="newTTL" :min="0" placeholder="可选 (留空永不过期)" label="TTL 秒" :disabled="newSaving" />
        </AppField>
      </div>
      <AppInput
        v-if="newType === 'string'"
        v-model="newStr"
        type="textarea"
        :rows="7"
        mono
        placeholder="输入字符串或 JSON 值"
        aria-label="值"
        :disabled="newSaving"
      />
      <AppInput
        v-else-if="newType === 'list' || newType === 'set'"
        v-model="newLines"
        type="textarea"
        :rows="7"
        mono
        placeholder="每行一个元素"
        aria-label="元素"
        :disabled="newSaving"
      />
      <div v-else class="nk__value">
        <HashEditor v-if="newType === 'hash'" v-model="newHash" :disabled="newSaving" />
        <ZSetEditor v-else-if="newType === 'zset'" v-model="newZset" :disabled="newSaving" />
        <div v-else-if="newType === 'stream'" class="kv-rows">
          <div v-for="(e, i) in newStream" :key="i" class="kv-row reveal-host">
            <AppInput v-model="e.id" bare mono size="sm" class="nk__stream-id" placeholder="ID (默认 *)" aria-label="记录 ID" :disabled="newSaving" />
            <AppInput v-model="e.text" bare mono size="sm" class="grow" placeholder="field=value field2=value2" aria-label="字段" :disabled="newSaving" />
            <AppIconButton icon="x" variant="danger" label="删除记录" size="sm" class="row-action" :disabled="newSaving" @click="newStream.splice(i, 1)" />
          </div>
          <AppButton variant="secondary" size="sm" icon="plus" class="nk__add" :disabled="newSaving" @click="newStream.push({ id: '*', text: '' })">
            添加记录
          </AppButton>
        </div>
      </div>
    </form>
    <template #footer>
      <AppButton :disabled="newSaving" @click="newOpen = false">取消</AppButton>
      <AppButton type="submit" form="redis-new-key-form" variant="primary" :loading="newSaving">创建</AppButton>
    </template>
  </AppModal>
</template>

<style scoped>
.redis-summary {
  padding: 2px var(--s1);
  font-size: var(--fs-xs);
  color: var(--text-3);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.redis-mode-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--s2);
  flex: none;
  padding-bottom: var(--s3);
  margin-bottom: var(--s3);
  border-block-end: 1px solid var(--border-subtle);
}

.redis-mode-bar__right {
  display: inline-flex;
  align-items: center;
  gap: var(--s2);
  min-width: 0;
  margin-inline-start: auto;
}

.redis-mode-bar__meta {
  font-size: var(--fs-xs);
  color: var(--text-3);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.redis-pane {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  min-width: 0;
}

.redis-batch-bar {
  display: flex;
  align-items: center;
  gap: var(--s2);
  width: 100%;
  padding: 2px var(--s2);
  border-radius: var(--r-sm);
  background: var(--accent-soft);
}

.list-head__count {
  flex: 1;
  min-width: 0;
  font-size: var(--fs-xs);
  font-weight: 600;
  color: var(--accent);
  font-variant-numeric: tabular-nums;
}

.list-search {
  flex: none;
}

.redis-key-row {
  align-items: flex-start;
  padding-block: 6px;
}

.list-row__check {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  margin-top: 2px;
}

.redis-key-btn {
  display: flex;
  flex-direction: column;
  gap: 3px;
  flex: 1;
  min-width: 0;
  text-align: left;
}

.redis-key-btn__name {
  font-size: var(--fs-sm);
  line-height: 1.3;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.list-row.is-active .redis-key-btn__name {
  font-weight: 600;
  color: var(--accent);
}

.redis-key-btn__meta {
  display: flex;
  align-items: center;
  gap: 6px;
}

.ttl-tag {
  font-size: var(--fs-xs);
  color: var(--text-3);
  font-variant-numeric: tabular-nums;
}

.ttl-tag.is-soon {
  color: var(--warning);
  font-weight: 500;
}

.ttl-tag.is-expired {
  color: var(--danger);
  font-weight: 500;
}

.load-more {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  min-block-size: var(--control-h);
  margin-top: var(--s1);
  border-radius: var(--r-sm);
  border: 1px dashed var(--border-subtle);
  font-size: var(--fs-xs);
  font-weight: 500;
  color: var(--text-2);
  transition:
    background-color var(--dur-fast) var(--ease),
    color var(--dur-fast) var(--ease);
}

.load-more:hover:not(:disabled) {
  background: var(--bg-hover);
  color: var(--text);
}

.redis-key {
  font-family: var(--font-mono);
}

.ttl-wrap {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex: none;
}

.ttl-wrap__label {
  font-size: var(--fs-xs);
  font-weight: 600;
  color: var(--text-2);
}

.ttl {
  width: 84px;
  flex: none;
}

.ttl-wrap__unit {
  font-size: var(--fs-xs);
  color: var(--text-3);
}

.redis-detail-region {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}

.redis-toolbar {
  display: flex;
  align-items: center;
  gap: var(--s2);
  flex: none;
  min-block-size: var(--control-h-sm);
  padding: var(--s1) var(--s2);
  margin-block-end: var(--s2);
  border: 1px solid var(--border-subtle);
  border-radius: var(--r-md);
  background: var(--bg-subtle);
}

.redis-toolbar__info {
  font-size: var(--fs-xs);
  font-variant-numeric: tabular-nums;
}

.redis-toolbar__actions {
  display: flex;
  align-items: center;
  gap: var(--s1);
  margin-inline-start: auto;
}

.redis-editor {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.redis-val-box {
  position: relative;
  min-height: 140px;
  min-width: 320px;
  max-width: 100%;
  border: 1px solid var(--border-subtle);
  border-radius: var(--r-lg);
  background: var(--bg-subtle);
  overflow: hidden;
  transition: border-color var(--dur-fast) var(--ease), box-shadow var(--dur-fast) var(--ease);
}

.redis-val-box:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.redis-val-textarea {
  display: block;
  width: 100%;
  height: 100%;
  padding: var(--s3) var(--s4) var(--s5);
  border: 0;
  background: transparent;
  color: var(--text);
  font-size: var(--fs-sm);
  line-height: 1.6;
  resize: none;
  overflow: auto;
}

.redis-val-textarea:focus {
  outline: none;
}

.redis-val-box__handle {
  position: absolute;
  right: 4px;
  bottom: 4px;
  width: 20px;
  height: 20px;
  display: grid;
  place-items: center;
  color: var(--text-3);
  cursor: nwse-resize;
  touch-action: none;
  user-select: none;
  border-radius: var(--r-xs);
  opacity: 0.65;
  transition:
    opacity var(--dur-fast) var(--ease),
    color var(--dur-fast) var(--ease),
    background-color var(--dur-fast) var(--ease);
}

.redis-val-box__handle:hover,
.redis-val-box__handle.is-visible {
  opacity: 1;
  color: var(--text);
  background: var(--bg-hover);
}

.redis-editor__rows {
  padding-top: var(--s1);
}

.stream {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--border-subtle);
  border-radius: var(--r-lg);
  overflow: hidden;
}

.stream__head {
  display: flex;
  align-items: center;
  padding: var(--s2) var(--s3);
  background: var(--bg-subtle);
  border-block-end: 1px solid var(--border-subtle);
  font-size: var(--fs-xs);
  font-weight: 600;
  color: var(--text-2);
}

.stream__col-resizer {
  position: relative;
  width: var(--s3);
  height: 18px;
  flex: none;
  cursor: col-resize;
  touch-action: none;
  user-select: none;
}

.stream__col-resizer::after {
  content: "";
  position: absolute;
  inset-block: 2px;
  left: 50%;
  transform: translateX(-50%);
  width: 1px;
  background: var(--border);
  transition: background-color var(--dur-fast) var(--ease), width var(--dur-fast) var(--ease);
}

.stream__col-resizer:hover::after,
.stream__col-resizer.is-dragging::after {
  width: 2px;
  background: var(--accent);
}

.stream__fields-head {
  flex: 1;
  min-width: 0;
}

.stream__row {
  display: flex;
  gap: var(--s3);
  padding: var(--s2) var(--s3);
  border-block-end: 1px solid var(--border-subtle);
  line-height: 1.5;
}

.stream__row:last-child {
  border-block-end: 0;
}

.stream__row:hover {
  background: var(--row-hover);
}

.stream__id {
  flex: none;
  font-size: var(--fs-xs);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.stream__fields {
  flex: 1;
  min-width: 0;
  font-size: var(--fs-xs);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.nk {
  display: flex;
  flex-direction: column;
  gap: var(--s3);
}

.nk__pair {
  display: grid;
  grid-template-columns: 1fr 1fr;
  column-gap: var(--s4);
}

.nk__value {
  padding: var(--s3);
  background: var(--bg-subtle);
  border: 1px solid var(--border-subtle);
  border-radius: var(--r-lg);
  min-height: 220px;
}

.nk__stream-id {
  flex: none;
  width: 148px;
}

.grow {
  flex: 1;
  min-width: 0;
}

.nk__add {
  align-self: flex-start;
}
</style>
