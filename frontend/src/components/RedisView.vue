<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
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
import { toast, confirm, prompt } from "../lib/feedback";
import { fmtTTL } from "../lib/format";
import { activeRedisConn, errMsg, openConnModal } from "../lib/state";
import * as Redis from "../../bindings/github.com/brein/awstool/internal/redissvc/service";
import type { KeyInfo, KeyValue, RedisInfo, StreamEntry, ZItem } from "../../bindings/github.com/brein/awstool/internal/redissvc/models";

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

function isChecked(name: string) {
  return checkedSet.value.has(name);
}

function toggleChecked(name: string, v: boolean) {
  checked.value = v ? [...new Set([...checked.value, name])] : checked.value.filter((k) => k !== name);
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

// What the buffers looked like straight after loading; anything else is a user edit.
const snapshot = ref("");

const EDITABLE = ["string", "hash", "list", "set", "zset"];
const canEdit = computed(() => !!kv.value && EDITABLE.includes(kv.value.type));

const live = computed(
  () => JSON.stringify({ s: strEdit.value, h: hashRows.value, l: linesEdit.value, z: zsetRows.value })
);
const dirty = computed(() => canEdit.value && live.value !== snapshot.value);

function fillBuffers(v: KeyValue) {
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
  const ttl = ttlInput.value ?? 0;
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
        if (ttl !== v.ttl) await Redis.SetTTL(connName.value, key, ttl);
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
    syncListTTL();
    await loadKv();
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    savingValue.value = false;
  }
}

/** TTL is edited in place: commit only when it differs from what the server has. */
async function commitTtl() {
  const v = kv.value;
  if (!v || !selectedKey.value) return;
  const next = ttlInput.value ?? 0;
  if (next === (v.ttl > 0 ? v.ttl : 0)) return;
  try {
    await Redis.SetTTL(connName.value, selectedKey.value, next);
    toast(next > 0 ? `TTL 已设为 ${next}s` : "已移除过期时间");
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

onMounted(() => {
  scanKeys(true);
  loadInfo();
});

// ------------------------------------------------------------- menus
const { open: detailMenuOpen, anchor: detailMenuAnchor, toggle: toggleDetailMenu } = useAnchoredMenu();
const { open: keyMenuOpen, anchor: keyMenuAnchor, toggle: toggleKeyMenu } = useAnchoredMenu();
const menuKeyName = ref("");

const detailMenuItems = computed<MenuItem[]>(() => [
  { label: "刷新", icon: "refresh", onSelect: () => void loadKv() },
  { label: "重命名…", icon: "pen", onSelect: () => void renameKey(selectedKey.value) },
  { label: "删除…", icon: "trash", separator: true, onSelect: () => void deleteKeys([selectedKey.value]) },
]);

const keyMenuItems = computed<MenuItem[]>(() => [
  { label: "重命名…", icon: "pen", onSelect: () => void renameKey(menuKeyName.value) },
  { label: "删除…", icon: "trash", onSelect: () => void deleteKeys([menuKeyName.value]) },
]);

onUnmounted(() => {
  // A scan still in flight must not write into a view that is gone.
  scanSeq++;
});
</script>

<template>
  <div v-if="!connName" class="view--empty">
    <EmptyState icon="link" title="未配置连接">
      <AppButton variant="primary" icon="plus" @click="openConnModal('redis')">新建连接</AppButton>
    </EmptyState>
  </div>

  <div v-else class="view">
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
      <div class="list-body">
        <EmptyState v-if="keys.length === 0 && !loadingKeys" icon="bolt" :title="pattern ? '没有匹配的 Key' : '没有 Key'" compact />
        <div
          v-for="k in keys"
          :key="k.name"
          class="list-row reveal-host"
          :class="{ 'is-active': k.name === selectedKey }"
          @click="openKey(k.name)"
        >
          <span class="list-row__check reveal" :class="{ 'is-visible': isChecked(k.name) }" @click.stop>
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
              <span>{{ fmtTTL(k.ttl) }}</span>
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

    <main class="view__detail">
      <template v-if="kv">
        <header class="detail-head">
          <h1 class="detail-head__title t-title redis-key" :title="kv.key">{{ kv.key }}</h1>
          <AppNumberInput
            v-model="ttlInput"
            class="ttl"
            :min="0"
            placeholder="TTL 秒"
            label="TTL 秒"
            mono
            @enter="commitTtl"
            @blur="commitTtl"
          />
          <AppIconButton icon="more" label="更多" @click="toggleDetailMenu($event)" />
          <!-- Saving only matters once something changed. -->
          <AppButton v-if="dirty" variant="primary" :loading="savingValue" @click="saveValue">保存</AppButton>
        </header>

        <div class="redis-editor">
          <AppInput
            v-if="kv.type === 'string'"
            v-model="strEdit"
            type="textarea"
            area
            mono
            grow
            class="redis-editor__area"
            aria-label="值"
          />
          <HashEditor v-else-if="kv.type === 'hash'" v-model="hashRows" class="redis-editor__rows" />
          <AppInput
            v-else-if="kv.type === 'list' || kv.type === 'set'"
            v-model="linesEdit"
            type="textarea"
            area
            mono
            grow
            class="redis-editor__area"
            aria-label="元素"
          />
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
  margin-bottom: var(--s4);
}

.list-row__check {
  display: inline-flex;
  flex: none;
}

.list-row__label.mono {
  font-size: 14px;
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

.redis-key {
  font-family: var(--font-mono);
}

.ttl {
  width: 152px;
  flex: none;
}

.redis-editor {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: var(--s1) 0 var(--s6);
}

.redis-editor__area {
  min-height: 100%;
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
