<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import AppButton from "./ui/AppButton.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppInput from "./ui/AppInput.vue";
import AppNumberInput from "./ui/AppNumberInput.vue";
import AppCheckbox from "./ui/AppCheckbox.vue";
import AppSelect, { type SelectOption } from "./ui/AppSelect.vue";
import AppModal from "./ui/AppModal.vue";
import AppField from "./ui/AppField.vue";
import AppMenu from "./ui/AppMenu.vue";
import AppIcon from "./ui/AppIcon.vue";
import EmptyState from "./ui/EmptyState.vue";
import ConnSwitcher from "./ConnSwitcher.vue";
import HashEditor from "./HashEditor.vue";
import ZSetEditor from "./ZSetEditor.vue";
import { useAnchoredMenu, type MenuItem } from "../lib/menu";
import { useSplitWidth } from "../lib/useSplitWidth";
import { copyText } from "../lib/clipboard";
import { toast, confirm, prompt } from "../lib/feedback";
import { fmtTTL, humanSize } from "../lib/format";
import { activeRedisConn, errMsg, openConnModal } from "../lib/state";
import * as Redis from "../../bindings/github.com/brein/awstool/internal/redissvc/service";
import type { KeyInfo, KeyValue, RedisInfo, StreamEntry, ZItem } from "../../bindings/github.com/brein/awstool/internal/redissvc/models";

const { width: listWidth, dragging: resizingList, onResizeStart, resetWidth } = useSplitWidth("redis", 320);
const connName = computed(() => activeRedisConn.value?.name ?? "");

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

// ------------------------------------------------------------- key detail
const selectedKey = ref("");
const kv = ref<KeyValue | null>(null);
const loadingKv = ref(false);
const savingValue = ref(false);

// Edit buffers, one per value type.
const strEdit = ref("");
const hashRows = ref<{ field: string; value: string }[]>([]);
const hashOriginal = ref<Map<string, string>>(new Map());
const linesEdit = ref(""); // list and set share the one-per-line format
const zsetRows = ref<{ member: string; score: number }[]>([]);
const ttlInput = ref<number | null>(null);
const ttlEditing = ref(false);
const ttlUserChanged = ref(false);

// Value box sizing (string / list / set)
const valBoxRef = ref<HTMLElement | null>(null);
const valTextareaRef = ref<HTMLTextAreaElement | null>(null);
const valBoxHeight = ref<number | null>(null);
const valBoxWidth = ref<number | null>(null);
const resizingVal = ref(false);

// What the buffers looked like straight after loading; anything else is a user edit.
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
  const maxH = Math.max(180, window.innerHeight - top - 28);
  valBoxHeight.value = Math.max(120, Math.min(natural, maxH));
}

let valDragStartX = 0;
let valDragStartY = 0;
let valDragStartW = 0;
let valDragStartH = 0;
let valDragParentW = 0;
let valHandleEl: HTMLElement | null = null;

function onValResizeMove(e: PointerEvent) {
  if (!resizingVal.value) return;
  valBoxHeight.value = Math.round(Math.max(120, Math.min(2400, valDragStartH + (e.clientY - valDragStartY))));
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

async function openKey(name: string) {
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

/** Keep the list's TTL in step with what was just written for the selected key. */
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

/** TTL is edited in place: commit only when the user actually changed it. */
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
  const ok = await confirm({ title, confirmText: "删除" });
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
const newKey = ref("");
const newType = ref("string");
const newTTL = ref<number | null>(null);
const newStr = ref("");
const newHash = ref<{ field: string; value: string }[]>([]);
const newLines = ref("");
const newZset = ref<{ member: string; score: number }[]>([]);
// Stream drafts keep their raw "a=1 b=2" text so typing is not re-parsed mid-way.
const newStream = ref<{ id: string; text: string }[]>([]);
const newSaving = ref(false);

const KEY_TYPES: SelectOption[] = ["string", "hash", "list", "set", "zset", "stream"].map((t) => ({
  label: t,
  value: t,
}));

function openNewKey() {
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
  const key = newKey.value.trim();
  if (!key) {
    toast("Key 名称必填", "error");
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
            toast("存在未填写的字段名", "error");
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
            toast("存在未填写的成员", "error");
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
          toast("至少填写一条记录的字段", "error");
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
    toast(errMsg(e), "error");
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

onMounted(() => {
  scanKeys(true);
  loadInfo();
  ttlTimer = window.setInterval(tickTtlCountdown, 1000);
});

// ------------------------------------------------------------- menus
const { open: detailMenuOpen, anchor: detailMenuAnchor, toggle: toggleDetailMenu } = useAnchoredMenu();
const { open: keyMenuOpen, anchor: keyMenuAnchor, toggle: toggleKeyMenu } = useAnchoredMenu();
const menuKeyName = ref("");

const detailMenuItems = computed<MenuItem[]>(() => [
  { label: "刷新", icon: "refresh", onSelect: () => void loadKv() },
  { label: "复制 Key", icon: "copy", onSelect: () => void copyText(selectedKey.value, "Key") },
  { label: "重命名…", icon: "pen", onSelect: () => void renameKey(selectedKey.value) },
  { label: "删除…", icon: "trash", separator: true, onSelect: () => void deleteKeys([selectedKey.value]) },
]);

const keyMenuItems = computed<MenuItem[]>(() => [
  { label: "复制 Key", icon: "copy", onSelect: () => void copyText(menuKeyName.value, "Key") },
  { label: "重命名…", icon: "pen", onSelect: () => void renameKey(menuKeyName.value) },
  { label: "删除…", icon: "trash", onSelect: () => void deleteKeys([menuKeyName.value]) },
]);

onUnmounted(() => {
  // A scan still in flight must not write into a view that is gone.
  scanSeq++;
  if (ttlTimer !== null) {
    clearInterval(ttlTimer);
    ttlTimer = null;
  }
  stopValResize();
});
</script>

<template>
  <div v-if="!connName" class="view--empty">
    <EmptyState icon="link" title="未配置连接">
      <AppButton variant="primary" icon="plus" @click="openConnModal('redis')">新建连接</AppButton>
    </EmptyState>
  </div>

  <div v-else class="view" :style="{ '--list-w': `${listWidth}px` }">
    <aside class="view__list">
      <header class="list-head">
        <ConnSwitcher service="redis" :summary="summary" />
        <!-- Checking keys swaps the head's tools for the batch action. -->
        <template v-if="checked.length > 0">
          <span class="list-head__count t-2">{{ checked.length }}</span>
          <AppIconButton icon="trash" label="删除选中" size="sm" @click="deleteKeys([...checked])" />
        </template>
        <template v-else>
          <AppIconButton icon="refresh" label="刷新" size="sm" class="reveal" :loading="loadingKeys" @click="rescan" />
          <AppIconButton icon="plus" label="新建 Key" size="sm" @click="openNewKey" />
        </template>
      </header>
      <div class="list-search">
        <AppInput v-model="pattern" placeholder="pattern" aria-label="匹配 pattern" clearable @enter="scanKeys(true)">
          <template #prefix><AppIcon name="search" :size="16" /></template>
        </AppInput>
      </div>
      <div class="list-toolbar">
        <span class="list-row__check">
          <AppCheckbox
            :model-value="allKeysChecked"
            :indeterminate="someKeysChecked"
            :disabled="keys.length === 0"
            label="全选"
            @update:model-value="toggleAllKeys"
          />
        </span>
        <span class="list-toolbar__count t-2">已加载 {{ keys.length }}</span>
      </div>
      <div class="list-body">
        <EmptyState v-if="keys.length === 0 && !loadingKeys" icon="bolt" :title="pattern ? '没有匹配的 Key' : '没有 Key'" compact />
        <div
          v-for="k in keys"
          :key="k.name"
          class="list-row reveal-host"
          :class="{ 'is-active': k.name === selectedKey }"
          @click="openKey(k.name)"
        >
          <span class="list-row__check" @click.stop>
            <AppCheckbox
              :model-value="isChecked(k.name)"
              :label="`选择 ${k.name}`"
              @update:model-value="(v: boolean) => toggleChecked(k.name, v)"
            />
          </span>
          <span class="list-row__label mono" :title="k.name">{{ k.name }}</span>
          <span class="row-tail">
            <span class="row-tail__meta">
              <span>{{ k.type }}</span>
              <span class="ttl-tag" :class="{ 'is-expired': k.ttl === 0 }">{{ fmtTTL(k.ttl) }}</span>
            </span>
            <AppIconButton
              icon="more"
              label="Key 操作"
              size="sm"
              class="reveal"
              @click="menuKeyName = k.name; toggleKeyMenu($event)"
            />
          </span>
        </div>
        <button v-if="cursor" type="button" class="load-more" :disabled="loadingKeys" @click="loadMore">加载更多</button>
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
      <template v-if="kv">
        <header class="detail-head">
          <div class="detail-head__key">
            <h1 class="detail-head__title t-title redis-key" :title="kv.key">{{ kv.key }}</h1>
            <AppIconButton icon="copy" label="复制 Key" size="sm" @click="copyText(kv.key, 'Key')" />
          </div>
          <div class="ttl-wrap">
            <span class="ttl-wrap__label t-2">TTL</span>
            <AppNumberInput
              :model-value="ttlInput"
              class="ttl"
              :min="0"
              placeholder="无过期"
              label="TTL 秒"
              mono
              @update:model-value="onTtlInput"
              @focus="onTtlFocus"
              @blur="onTtlBlur"
              @enter="commitTtl"
            />
          </div>
          <AppIconButton icon="more" label="更多" @click="toggleDetailMenu($event)" />
          <!-- Saving only matters once something changed. -->
          <AppButton v-if="dirty" variant="primary" :loading="savingValue" @click="saveValue">保存</AppButton>
        </header>

        <div class="redis-val-bar">
          <span class="val-badge">{{ kv.type.toUpperCase() }}</span>
          <span v-if="parsedJson !== null" class="val-badge val-badge--accent">JSON</span>
          <span class="val-meta t-2">{{ valueMeta }}</span>
          <div class="redis-val-bar__actions">
            <template v-if="kv.type === 'string' && parsedJson !== null">
              <AppButton variant="ghost" size="sm" icon="code" @click="formatJson">格式化 JSON</AppButton>
              <AppButton variant="ghost" size="sm" @click="minifyJson">压缩</AppButton>
            </template>
            <AppButton variant="ghost" size="sm" icon="copy" @click="copyValue">复制 Value</AppButton>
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
              aria-label="元素"
              spellcheck="false"
            />
            <div
              class="redis-val-box__handle"
              title="拖拽调整高度与宽度，双击自适应高度"
              @pointerdown="onValResizeStart"
              @dblclick="fitValBoxHeight(true)"
            >
              <svg width="14" height="14" viewBox="0 0 14 14" aria-hidden="true">
                <path d="M12 4L4 12M12 8L8 12" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
              </svg>
            </div>
          </div>
          <HashEditor v-else-if="kv.type === 'hash'" v-model="hashRows" class="redis-editor__rows" />
          <ZSetEditor v-else-if="kv.type === 'zset'" v-model="zsetRows" class="redis-editor__rows" />
          <div v-else-if="kv.type === 'stream'" class="stream selectable">
            <div v-for="e in kv.stream ?? []" :key="e.id" class="stream__row">
              <span class="stream__id mono t-2">{{ e.id }}</span>
              <span class="stream__fields mono">{{ JSON.stringify(e.fields) }}</span>
            </div>
            <p v-if="(kv.stream ?? []).length === 0" class="t-2">没有记录</p>
          </div>
          <EmptyState v-else icon="bolt" title="该类型不支持编辑" />
        </div>
      </template>

      <div v-else class="detail-empty">
        <EmptyState icon="bolt" title="未选择 Key" />
      </div>
    </main>
  </div>

  <!-- menus -->
  <AppMenu v-model:open="detailMenuOpen" :anchor="detailMenuAnchor" :items="detailMenuItems" />
  <AppMenu v-model:open="keyMenuOpen" :anchor="keyMenuAnchor" :items="keyMenuItems" />

  <!-- new key -->
  <AppModal v-model:open="newOpen" title="新建 Key" :width="720" :close-on-overlay="!newSaving" :close-on-esc="!newSaving">
    <div class="nk">
      <AppField label="Key">
        <AppInput v-model="newKey" placeholder="user:1" mono :disabled="newSaving" autofocus />
      </AppField>
      <div class="nk__pair">
        <AppField label="类型">
          <AppSelect v-model="newType" :options="KEY_TYPES" label="类型" :disabled="newSaving" />
        </AppField>
        <AppField label="TTL 秒">
          <AppNumberInput v-model="newTTL" :min="0" placeholder="可选" label="TTL 秒" :disabled="newSaving" />
        </AppField>
      </div>
      <div class="nk__value">
        <AppInput
          v-if="newType === 'string'"
          v-model="newStr"
          type="textarea"
          :rows="8"
          mono
          placeholder="值"
          aria-label="值"
          :disabled="newSaving"
        />
        <HashEditor v-else-if="newType === 'hash'" v-model="newHash" :disabled="newSaving" />
        <AppInput
          v-else-if="newType === 'list' || newType === 'set'"
          v-model="newLines"
          type="textarea"
          :rows="8"
          mono
          placeholder="每行一个元素"
          aria-label="元素"
          :disabled="newSaving"
        />
        <ZSetEditor v-else-if="newType === 'zset'" v-model="newZset" :disabled="newSaving" />
        <div v-else-if="newType === 'stream'" class="kv-rows">
          <div v-for="(e, i) in newStream" :key="i" class="kv-row reveal-host">
            <AppInput v-model="e.id" bare mono class="nk__stream-id" placeholder="ID" aria-label="记录 ID" :disabled="newSaving" />
            <AppInput v-model="e.text" bare mono class="grow" placeholder="field=value field2=value2" aria-label="字段" :disabled="newSaving" />
            <AppIconButton icon="x" label="删除记录" size="sm" class="reveal" :disabled="newSaving" @click="newStream.splice(i, 1)" />
          </div>
          <AppButton variant="ghost" size="sm" icon="plus" class="nk__add" :disabled="newSaving" @click="newStream.push({ id: '*', text: '' })">
            记录
          </AppButton>
        </div>
      </div>
    </div>
    <template #footer>
      <AppButton :disabled="newSaving" @click="newOpen = false">取消</AppButton>
      <AppButton variant="primary" :loading="newSaving" @click="createKey">创建</AppButton>
    </template>
  </AppModal>
</template>

<style scoped>
.list-head__count {
  padding-right: var(--s2);
}

.list-search {
  flex: none;
  padding: 0 var(--s4);
  margin-bottom: var(--s2);
}

.list-toolbar {
  display: flex;
  align-items: center;
  gap: var(--s3);
  flex: none;
  height: 36px;
  padding: 0 calc(var(--s4) + var(--s3));
  margin-bottom: var(--s1);
  border-bottom: 1px solid var(--hairline);
}

.list-toolbar__count {
  flex: 1;
  min-width: 0;
  font-size: 12.5px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.list-row__check {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  line-height: 0;
}

.list-row__label.mono {
  font-size: 14px;
}

.ttl-tag {
  font-variant-numeric: tabular-nums;
}

.ttl-tag.is-expired {
  color: var(--text-2);
  opacity: 0.7;
}

.load-more {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: var(--row-h);
  margin-top: var(--s2);
  border-radius: var(--r-md);
  font-size: 14px;
  color: var(--text-2);
  transition:
    background-color var(--dur-fast) var(--ease),
    color var(--dur-fast) var(--ease);
}

.load-more:hover:not(:disabled) {
  background: var(--bg-hover);
  color: var(--text);
}

.detail-head__key {
  display: flex;
  align-items: center;
  gap: var(--s2);
  flex: 1;
  min-width: 0;
}

.detail-head__key .detail-head__title {
  flex: 0 1 auto;
}

.redis-key {
  font-family: var(--font-mono);
}

.ttl-wrap {
  display: flex;
  align-items: center;
  gap: var(--s2);
  flex: none;
}

.ttl-wrap__label {
  font-size: 12.5px;
  font-weight: 500;
}

.ttl {
  width: 128px;
  flex: none;
}

.redis-val-bar {
  display: flex;
  align-items: center;
  gap: var(--s2);
  flex: none;
  min-height: 36px;
  padding: 0 0 var(--s2);
  border-bottom: 1px solid var(--hairline);
  margin-bottom: var(--s3);
}

.val-badge {
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 var(--s2);
  border-radius: var(--r-sm);
  background: var(--bg-fill);
  color: var(--text-2);
  font-size: 11.5px;
  font-weight: 600;
  letter-spacing: 0.03em;
}

.val-badge--accent {
  background: var(--accent-soft);
  color: var(--accent);
}

.val-meta {
  font-size: 12.5px;
  font-variant-numeric: tabular-nums;
}

.redis-val-bar__actions {
  display: flex;
  align-items: center;
  gap: var(--s1);
  margin-left: auto;
}

.redis-editor {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: var(--s1) 0 var(--s4);
}

.redis-val-box {
  position: relative;
  min-height: 120px;
  min-width: 320px;
  max-width: 100%;
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  background: var(--bg-field);
  overflow: hidden;
  transition:
    border-color var(--dur-fast) var(--ease),
    box-shadow var(--dur-fast) var(--ease);
}

.redis-val-box:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.redis-val-textarea {
  display: block;
  width: 100%;
  height: 100%;
  padding: var(--s3) var(--s4) var(--s5) var(--s4);
  border: 0;
  background: transparent;
  color: var(--text);
  font-size: 14px;
  line-height: 22px;
  resize: none;
  overflow: auto;
}

.redis-val-textarea:focus {
  outline: none;
}

.redis-val-box__handle {
  position: absolute;
  right: 2px;
  bottom: 2px;
  width: 20px;
  height: 20px;
  display: grid;
  place-items: center;
  color: var(--text-2);
  cursor: nwse-resize;
  touch-action: none;
  user-select: none;
  border-radius: var(--r-sm);
  transition:
    color var(--dur-fast) var(--ease),
    background-color var(--dur-fast) var(--ease);
}

.redis-val-box__handle:hover {
  color: var(--text);
  background: var(--bg-hover);
}

.redis-editor__rows {
  padding-top: var(--s2);
}

.stream {
  display: flex;
  flex-direction: column;
  gap: var(--s2);
  padding: var(--s2) 0;
}

.stream__row {
  display: flex;
  gap: var(--s6);
  line-height: 24px;
}

.stream__id {
  flex: none;
  width: 176px;
}

.stream__fields {
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.nk {
  display: flex;
  flex-direction: column;
  gap: var(--s5);
}

.nk__pair {
  display: grid;
  grid-template-columns: 1fr 1fr;
  column-gap: var(--s6);
}

.nk__value {
  padding: var(--s3) var(--s3) var(--s3) var(--s5);
  background: var(--bg-canvas);
  border-radius: var(--r-lg);
  min-height: 272px;
}

.nk__stream-id {
  flex: none;
  width: 176px;
}

.grow {
  flex: 1;
  min-width: 0;
}

.nk__add {
  align-self: flex-start;
}
</style>
