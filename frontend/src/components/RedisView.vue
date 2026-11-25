<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import {
  NButton,
  NCheckbox,
  NInput,
  NInputNumber,
  NModal,
  NPopconfirm,
  NSelect,
  NTag,
  useDialog,
  useMessage,
} from "naive-ui";
import * as Redis from "../../bindings/github.com/brein/awstool/internal/redissvc/service";
import type {
  KeyInfo,
  KeyValue,
  RedisInfo,
  StreamEntry,
  ZItem,
} from "../../bindings/github.com/brein/awstool/internal/redissvc/models";
import { activeRedisConn, activateRedisConn, errMsg, redisConns } from "../lib/state";
import EmptyState from "./EmptyState.vue";
import RedisConnModal from "./RedisConnModal.vue";

const message = useMessage();
const dialog = useDialog();

const connName = computed(() => activeRedisConn.value?.name ?? "");
const connOptions = computed(() =>
  redisConns.value.map((c) => ({ label: c.name, value: c.name }))
);
const connManageShow = ref(false);
const connTesting = ref(false);

async function testConn() {
  if (!activeRedisConn.value) return;
  connTesting.value = true;
  try {
    const res = await Redis.TestConn(activeRedisConn.value);
    message.success(`连接正常：${res.mode} · ${res.dbSize} keys · ${res.elapsedMs}ms`);
  } catch (e) {
    message.error(`连接失败: ${errMsg(e)}`);
  } finally {
    connTesting.value = false;
  }
}

// ------------------------------------------------------------- overview
const info = ref<RedisInfo | null>(null);

async function loadInfo() {
  info.value = null;
  if (!connName.value) return;
  try {
    info.value = await Redis.Info(connName.value);
  } catch (e) {
    message.error(errMsg(e));
  }
}

// ------------------------------------------------------------- key list
const keys = ref<KeyInfo[]>([]);
const cursor = ref("");
const pattern = ref("");
const loadingKeys = ref(false);
const checked = ref<string[]>([]);

function checkedSet(): Set<string> {
  return new Set(checked.value);
}

function toggleChecked(name: string, v: boolean) {
  const set = checkedSet();
  if (v) set.add(name);
  else set.delete(name);
  checked.value = [...set];
}

async function scanKeys(reset = true) {
  if (!connName.value) {
    keys.value = [];
    return;
  }
  loadingKeys.value = true;
  try {
    const res = await Redis.ScanKeys(
      connName.value,
      pattern.value,
      reset ? "0" : cursor.value,
      50
    );
    const page = res.keys ?? [];
    keys.value = reset ? page : keys.value.concat(page);
    cursor.value = res.nextCursor ?? "";
    if (reset) checked.value = [];
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    loadingKeys.value = false;
  }
}

function loadMore() {
  if (!cursor.value) return;
  scanKeys(false);
}

// ------------------------------------------------------------- key detail
const selectedKey = ref("");
const kv = ref<KeyValue | null>(null);
const loadingKv = ref(false);
const savingValue = ref(false);

// edit buffers (one per type)
const strEdit = ref("");
const hashRows = ref<{ field: string; value: string }[]>([]);
const hashOriginal = ref<Map<string, string>>(new Map());
const linesEdit = ref(""); // list & set share the one-per-line format
const zsetRows = ref<{ member: string; score: number }[]>([]);
const ttlInput = ref<number | null>(null);
const renameShow = ref(false);
const renameText = ref("");

const typeTagType = computed(() => {
  switch (kv.value?.type) {
    case "string":
      return "info";
    case "hash":
      return "success";
    case "list":
      return "warning";
    case "zset":
      return "error";
    default:
      return "default";
  }
});

async function openKey(name: string) {
  selectedKey.value = name;
  await loadKv();
}

async function loadKv() {
  if (!connName.value || !selectedKey.value) {
    kv.value = null;
    return;
  }
  loadingKv.value = true;
  try {
    kv.value = await Redis.GetKey(connName.value, selectedKey.value);
    fillBuffers(kv.value);
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    loadingKv.value = false;
  }
}

function fillBuffers(v: KeyValue) {
  ttlInput.value = v.ttl > 0 ? v.ttl : null;
  strEdit.value = v.str ?? "";
  hashOriginal.value = new Map(
    Object.entries(v.map ?? {}).map(([k, val]) => [k, val ?? ""])
  );
  hashRows.value = Object.entries(v.map ?? {}).map(([field, value]) => ({
    field,
    value: value ?? "",
  }));
  linesEdit.value = (v.list ?? v.set ?? []).join("\n");
  zsetRows.value = (v.zset ?? []).map((z) => ({
    member: z.member,
    score: z.score,
  }));
}

function addHashRow() {
  hashRows.value.push({ field: "", value: "" });
}

function addZsetRow() {
  zsetRows.value.push({ member: "", score: 0 });
}

async function saveValue() {
  if (!kv.value) return;
  const ttl = ttlInput.value ?? 0;
  savingValue.value = true;
  try {
    switch (kv.value.type) {
      case "string":
        await Redis.SetString(connName.value, selectedKey.value, strEdit.value, ttl);
        break;
      case "hash": {
        const seen = new Set<string>();
        for (const row of hashRows.value) {
          if (!row.field) {
            message.error("存在未填写的字段名");
            return;
          }
          seen.add(row.field);
          const orig = hashOriginal.value.get(row.field);
          if (orig === undefined || orig !== row.value) {
            await Redis.HashSetField(connName.value, selectedKey.value, row.field, row.value);
          }
        }
        const removed = [...hashOriginal.value.keys()].filter((f) => !seen.has(f));
        if (removed.length) {
          await Redis.HashDelFields(connName.value, selectedKey.value, removed);
        }
        if (ttl !== kv.value.ttl) await Redis.SetTTL(connName.value, selectedKey.value, ttl);
        break;
      }
      case "list":
        await Redis.SetList(connName.value, selectedKey.value, linesOf(linesEdit.value), ttl);
        break;
      case "set":
        await Redis.SetSet(connName.value, selectedKey.value, linesOf(linesEdit.value), ttl);
        break;
      case "zset": {
        const items: ZItem[] = [];
        for (const row of zsetRows.value) {
          if (!row.member) {
            message.error("存在未填写的成员");
            return;
          }
          items.push({ member: row.member, score: Number(row.score) });
        }
        await Redis.SetZSet(connName.value, selectedKey.value, items, ttl);
        break;
      }
      default:
        message.info(`暂不支持在线编辑 ${kv.value.type} 类型`);
        return;
    }
    message.success("已保存");
    syncListTTL();
    await loadKv();
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    savingValue.value = false;
  }
}

function linesOf(text: string): string[] {
  return text
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l !== "");
}

async function applyTTL() {
  if (!selectedKey.value) return;
  try {
    await Redis.SetTTL(connName.value, selectedKey.value, ttlInput.value ?? 0);
    message.success(ttlInput.value && ttlInput.value > 0 ? `TTL 已设为 ${ttlInput.value}s` : "已移除过期时间");
    syncListTTL();
    await loadKv();
  } catch (e) {
    message.error(errMsg(e));
  }
}

/** keep the sidebar TTL label in step with edits on the selected key */
function syncListTTL() {
  const it = keys.value.find((k) => k.name === selectedKey.value);
  if (it && kv.value) it.ttl = kv.value.ttl;
}

async function renameKey() {
  const newKey = renameText.value.trim();
  if (!newKey || newKey === selectedKey.value) {
    renameShow.value = false;
    return;
  }
  try {
    await Redis.RenameKey(connName.value, selectedKey.value, newKey);
    message.success(`已重命名为 ${newKey}`);
    renameShow.value = false;
    const old = selectedKey.value;
    selectedKey.value = newKey;
    await loadKv();
    await scanKeys(true);
    checked.value = checked.value.filter((k) => k !== old);
  } catch (e) {
    message.error(errMsg(e));
  }
}

async function deleteKey(name: string) {
  try {
    await Redis.DeleteKeys(connName.value, [name]);
    message.success(`已删除 ${name}`);
    if (name === selectedKey.value) {
      selectedKey.value = "";
      kv.value = null;
    }
    checked.value = checked.value.filter((k) => k !== name);
    await scanKeys(true);
    await loadInfo();
  } catch (e) {
    message.error(errMsg(e));
  }
}

const deleteSelected = () => {
  const names = [...checkedSet()];
  if (names.length === 0) return;
  dialog.warning({
    title: "批量删除",
    content: `确定删除选中的 ${names.length} 个 Key？`,
    positiveText: "删除",
    negativeText: "取消",
    onPositiveClick: async () => {
      try {
        const n = await Redis.DeleteKeys(connName.value, names);
        message.success(`已删除 ${n} 个 Key`);
        if (names.includes(selectedKey.value)) {
          selectedKey.value = "";
          kv.value = null;
        }
        await scanKeys(true);
        await loadInfo();
      } catch (e) {
        message.error(errMsg(e));
      }
    },
  });
};

// ------------------------------------------------------------- new key modal
const newShow = ref(false);
const newKey = ref("");
const newType = ref("string");
const newTTL = ref<number | null>(null);
const newStr = ref("");
const newHash = ref<{ field: string; value: string }[]>([{ field: "", value: "" }]);
const newLines = ref("");
const newZset = ref<{ member: string; score: number }[]>([{ member: "", score: 0 }]);
const newStream = ref<StreamEntry[]>([{ id: "*", fields: {} }]);
const newSaving = ref(false);
const KEY_TYPE_OPTIONS = ["string", "hash", "list", "set", "zset", "stream"].map((t) => ({
  label: t,
  value: t,
}));

function openNewKey() {
  newKey.value = "";
  newType.value = "string";
  newTTL.value = null;
  newStr.value = "";
  newHash.value = [{ field: "", value: "" }];
  newLines.value = "";
  newZset.value = [{ member: "", score: 0 }];
  newStream.value = [{ id: "*", fields: { field: "value" } }];
  newShow.value = true;
}

async function createKey() {
  if (!newKey.value.trim()) {
    message.error("Key 名称必填");
    return;
  }
  const ttl = newTTL.value ?? 0;
  newSaving.value = true;
  try {
    switch (newType.value) {
      case "string":
        await Redis.SetString(connName.value, newKey.value, newStr.value, ttl);
        break;
      case "hash": {
        const fields: Record<string, string> = {};
        for (const row of newHash.value) {
          if (!row.field) {
            message.error("存在未填写的字段名");
            return;
          }
          fields[row.field] = row.value;
        }
        await Redis.SetHash(connName.value, newKey.value, fields, ttl);
        break;
      }
      case "list":
        await Redis.SetList(connName.value, newKey.value, linesOf(newLines.value), ttl);
        break;
      case "set":
        await Redis.SetSet(connName.value, newKey.value, linesOf(newLines.value), ttl);
        break;
      case "zset": {
        const items: ZItem[] = [];
        for (const row of newZset.value) {
          if (!row.member) {
            message.error("存在未填写的成员");
            return;
          }
          items.push({ member: row.member, score: Number(row.score) });
        }
        await Redis.SetZSet(connName.value, newKey.value, items, ttl);
        break;
      }
      case "stream": {
        const entries = newStream.value.filter((e) => Object.keys(e.fields ?? {}).length > 0);
        if (entries.length === 0) {
          message.error("至少填写一条记录字段");
          return;
        }
        await Redis.SetStream(connName.value, newKey.value, entries, ttl, true);
        break;
      }
    }
    message.success(`已创建 ${newKey.value}`);
    newShow.value = false;
    await scanKeys(true);
    await loadInfo();
    await openKey(newKey.value);
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    newSaving.value = false;
  }
}

// ------------------------------------------------------------- lifecycle
watch(connName, () => {
  selectedKey.value = "";
  kv.value = null;
  checked.value = [];
  info.value = null;
  scanKeys(true);
  loadInfo();
});

onMounted(() => {
  scanKeys(true);
  loadInfo();
});

function fmtTTL(ttl: number): string {
  if (ttl === -1) return "∞";
  if (ttl < 0) return "-";
  if (ttl >= 3600) return `${Math.floor(ttl / 3600)}h`;
  if (ttl >= 60) return `${Math.floor(ttl / 60)}m`;
  return `${ttl}s`;
}
</script>

<template>
  <div class="redis-view">
    <!-- connection bar -->
    <div class="conn-bar">
      <NSelect
        :value="connName || null"
        :options="connOptions"
        size="small"
        placeholder="选择连接"
        style="width: 200px"
        @update:value="(v: string) => activateRedisConn(v)"
      />
      <NButton size="small" quaternary :disabled="!connName" :loading="connTesting" @click="testConn">
        测试
      </NButton>
      <NButton size="small" quaternary type="primary" @click="connManageShow = true">管理连接</NButton>
      <template v-if="info">
        <NTag v-if="info.mode === 'cluster'" size="small" type="warning" :bordered="false">
          cluster · {{ info.nodes?.length ?? 0 }} nodes
        </NTag>
        <NTag v-if="info.version" size="small" :bordered="false">{{ info.version }}</NTag>
        <NTag v-if="info.usedMemory" size="small" :bordered="false">{{ info.usedMemory }}</NTag>
      </template>
    </div>
    <RedisConnModal v-model:show="connManageShow" />

    <div v-if="!connName" class="empty-full">
      <EmptyState
        icon="🔌"
        title="还没有可用的 Redis 连接"
        hint="创建并激活一个连接后即可浏览和编辑 Key"
      >
        <NButton type="primary" size="small" @click="connManageShow = true">新建连接</NButton>
      </EmptyState>
    </div>

    <!-- keys + detail -->
    <div v-else class="body">
      <!-- key sidebar -->
      <div class="side">
        <div class="side-head">
          <span>Keys</span>
          <NButton size="tiny" quaternary :loading="loadingKeys" @click="scanKeys(true)">刷新</NButton>
        </div>
        <NButton size="small" type="primary" block class="new-key" @click="openNewKey">
          + 新建 Key
        </NButton>
        <div class="scan-row">
          <NInput
            v-model:value="pattern"
            size="small"
            placeholder="匹配 pattern，如 user:*"
            clearable
            @keyup.enter="scanKeys(true)"
          />
        </div>
        <div v-if="keys.length === 0 && !loadingKeys" class="side-empty">
          没有匹配的 Key，调整 pattern 后回车
        </div>
        <div
          v-for="k in keys"
          :key="k.name"
          class="key-item"
          :class="{ active: k.name === selectedKey }"
          @click="openKey(k.name)"
        >
          <NCheckbox
            :checked="checkedSet().has(k.name)"
            @click.stop
            @update:checked="(v: boolean) => toggleChecked(k.name, v)"
          />
          <div class="key-main">
            <div class="key-name">{{ k.name }}</div>
            <div class="key-meta">
              <span class="key-type" :data-type="k.type">{{ k.type }}</span>
              <span class="key-ttl">{{ fmtTTL(k.ttl) }}</span>
            </div>
          </div>
        </div>
        <NButton v-if="cursor" size="small" quaternary block class="more" :loading="loadingKeys" @click="loadMore">
          加载更多
        </NButton>
        <NPopconfirm
          v-if="checked.length"
          positive-text="删除"
          negative-text="取消"
          @positive-click="deleteSelected"
        >
          <template #trigger>
            <NButton size="small" type="error" block quaternary class="del-selected">
              删除选中 ({{ checked.length }})
            </NButton>
          </template>
          确定删除选中的 {{ checked.length }} 个 Key？
        </NPopconfirm>
      </div>

      <!-- key detail -->
      <div class="main">
        <template v-if="selectedKey && kv">
          <div class="toolbar">
            <span class="key-title">{{ kv.key }}</span>
            <NTag size="small" :type="typeTagType" :bordered="false">{{ kv.type }}</NTag>
            <span class="meta">{{ kv.len }} {{ kv.type === "string" ? "bytes" : "entries" }}</span>
            <div style="flex: 1" />
            <NInputNumber
              v-model:value="ttlInput"
              size="small"
              :min="0"
              placeholder="TTL 秒"
              style="width: 110px"
            />
            <NButton size="small" quaternary @click="applyTTL">设置 TTL</NButton>
            <NButton size="small" quaternary @click="renameText = kv.key; renameShow = true">重命名</NButton>
            <NPopconfirm positive-text="删除" negative-text="取消" @positive-click="deleteKey(selectedKey)">
              <template #trigger>
                <NButton size="small" quaternary type="error">删除</NButton>
              </template>
              确定删除 {{ kv.key }}？
            </NPopconfirm>
            <NButton size="small" quaternary :loading="loadingKv" @click="loadKv">刷新</NButton>
          </div>

          <!-- string -->
          <div v-if="kv.type === 'string'" class="value-area">
            <NInput
              v-model:value="strEdit"
              type="textarea"
              :rows="14"
              placeholder="字符串值"
              class="mono"
            />
          </div>

          <!-- hash -->
          <div v-else-if="kv.type === 'hash'" class="value-area">
            <div v-for="(row, i) in hashRows" :key="i" class="pair-row">
              <NInput v-model:value="row.field" placeholder="字段" class="pair-field mono" />
              <NInput v-model:value="row.value" placeholder="值" class="pair-value mono" />
              <NButton size="small" quaternary type="error" @click="hashRows.splice(i, 1)">✕</NButton>
            </div>
            <NButton size="small" dashed block class="add-row" @click="addHashRow">+ 添加字段</NButton>
          </div>

          <!-- list / set -->
          <div v-else-if="kv.type === 'list' || kv.type === 'set'" class="value-area">
            <NInput
              v-model:value="linesEdit"
              type="textarea"
              :rows="14"
              :placeholder="kv.type === 'list' ? '每行一个元素，按行保存顺序' : '每行一个成员，重复会自动去重'"
              class="mono"
            />
          </div>

          <!-- zset -->
          <div v-else-if="kv.type === 'zset'" class="value-area">
            <div v-for="(row, i) in zsetRows" :key="i" class="pair-row">
              <NInput v-model:value="row.member" placeholder="成员" class="pair-field mono" />
              <NInputNumber v-model:value="row.score" placeholder="score" class="pair-score" />
              <NButton size="small" quaternary type="error" @click="zsetRows.splice(i, 1)">✕</NButton>
            </div>
            <NButton size="small" dashed block class="add-row" @click="addZsetRow">+ 添加成员</NButton>
          </div>

          <!-- stream -->
          <div v-else-if="kv.type === 'stream'" class="value-area">
            <div v-if="(kv.stream ?? []).length === 0" class="side-empty">没有记录</div>
            <div v-for="e in kv.stream" :key="e.id" class="stream-row mono">
              <span class="stream-id">{{ e.id }}</span>
              <span class="stream-fields">{{ JSON.stringify(e.fields) }}</span>
            </div>
          </div>

          <!-- other types -->
          <div v-else class="value-area">
            <EmptyState icon="🧩" title="该类型暂不支持编辑" hint="模块类型（module）只能查看" />
          </div>

          <div v-if="kv.type !== 'stream'" class="save-bar">
            <NButton type="primary" size="small" :loading="savingValue" @click="saveValue">
              保存修改
            </NButton>
          </div>
        </template>

        <div v-else class="empty-full">
          <EmptyState
            icon="🔑"
            title="从左侧选择一个 Key"
            hint="支持 string / hash / list / set / zset / stream 的查看与编辑"
          />
        </div>
      </div>
    </div>

    <!-- rename modal -->
    <NModal v-model:show="renameShow" preset="card" title="重命名 Key" style="width: 460px">
      <NInput v-model:value="renameText" placeholder="新名称" @keyup.enter="renameKey" />
      <template #footer>
        <div class="modal-foot">
          <NButton quaternary @click="renameShow = false">取消</NButton>
          <NButton type="primary" @click="renameKey">重命名</NButton>
        </div>
      </template>
    </NModal>

    <!-- new key modal -->
    <NModal v-model:show="newShow" preset="card" title="新建 Key" style="width: 620px">
      <div class="new-form">
        <div class="field">
          <div class="label">Key</div>
          <NInput v-model:value="newKey" placeholder="如 user:1" :disabled="newSaving" @keyup.enter="createKey" />
        </div>
        <div class="field">
          <div class="label">类型</div>
          <NSelect v-model:value="newType" :options="KEY_TYPE_OPTIONS" style="width: 160px" :disabled="newSaving" />
        </div>
        <div class="field">
          <div class="label">TTL 秒</div>
          <NInputNumber v-model:value="newTTL" :min="0" placeholder="留空不过期" style="width: 160px" :disabled="newSaving" />
        </div>

        <NInput v-if="newType === 'string'" v-model:value="newStr" type="textarea" :rows="8" placeholder="字符串值" class="mono" />
        <template v-else-if="newType === 'hash'">
          <div v-for="(row, i) in newHash" :key="i" class="pair-row">
            <NInput v-model:value="row.field" placeholder="字段" class="pair-field mono" />
            <NInput v-model:value="row.value" placeholder="值" class="pair-value mono" />
            <NButton size="small" quaternary type="error" :disabled="newSaving" @click="newHash.splice(i, 1)">✕</NButton>
          </div>
          <NButton size="small" dashed block class="add-row" @click="newHash.push({ field: '', value: '' })">+ 添加字段</NButton>
        </template>
        <NInput
          v-else-if="newType === 'list' || newType === 'set'"
          v-model:value="newLines"
          type="textarea"
          :rows="8"
          placeholder="每行一个元素"
          class="mono"
        />
        <template v-else-if="newType === 'zset'">
          <div v-for="(row, i) in newZset" :key="i" class="pair-row">
            <NInput v-model:value="row.member" placeholder="成员" class="pair-field mono" />
            <NInputNumber v-model:value="row.score" placeholder="score" class="pair-score" />
            <NButton size="small" quaternary type="error" :disabled="newSaving" @click="newZset.splice(i, 1)">✕</NButton>
          </div>
          <NButton size="small" dashed block class="add-row" @click="newZset.push({ member: '', score: 0 })">+ 添加成员</NButton>
        </template>
        <template v-else-if="newType === 'stream'">
          <div v-for="(e, i) in newStream" :key="i" class="stream-new-row">
            <span class="stream-id mono">{{ e.id }}</span>
            <NInput
              :value="Object.entries(e.fields ?? {}).map(([k, v]) => `${k}=${v}`).join(' ')"
              placeholder="field=value field2=value2"
              class="mono"
              @update:value="(v: string) => {
                e.fields = Object.fromEntries(
                  v.split(' ').map((p) => p.split('=')).filter((kv) => kv[0])
                );
              }"
            />
            <NButton size="small" quaternary type="error" :disabled="newSaving" @click="newStream.splice(i, 1)">✕</NButton>
          </div>
          <NButton size="small" dashed block class="add-row" @click="newStream.push({ id: '*', fields: {} })">+ 添加记录</NButton>
        </template>
      </div>
      <template #footer>
        <div class="modal-foot">
          <NButton :disabled="newSaving" @click="newShow = false">取消</NButton>
          <NButton type="primary" :loading="newSaving" @click="createKey">创建</NButton>
        </div>
      </template>
    </NModal>
  </div>
</template>

<style scoped>
.redis-view {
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
  width: 300px;
  flex-shrink: 0;
  border-right: 1px solid rgba(128, 128, 128, 0.2);
  padding-right: 10px;
  overflow: auto;
  display: flex;
  flex-direction: column;
}
.side-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
  font-weight: 600;
}
.new-key {
  margin-bottom: 8px;
}
.scan-row {
  margin-bottom: 8px;
}
.side-empty {
  color: var(--faint);
  font-size: 12px;
  padding: 10px 8px;
  line-height: 1.5;
}
.key-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 5px 8px;
  border-radius: 4px;
  cursor: pointer;
}
.key-item:hover {
  background: rgba(128, 128, 128, 0.15);
}
.key-item.active {
  background: rgba(0, 128, 255, 0.25);
}
.key-main {
  flex: 1;
  min-width: 0;
}
.key-name {
  font-size: 13px;
  font-family: ui-monospace, monospace;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.key-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11px;
  color: var(--muted);
  margin-top: 1px;
}
.key-type {
  text-transform: capitalize;
}
.key-type[data-type="string"] {
  color: #4f8ef7;
}
.key-type[data-type="hash"] {
  color: #67c23a;
}
.key-type[data-type="list"] {
  color: #e6a23c;
}
.key-type[data-type="zset"] {
  color: #f56c6c;
}
.key-ttl {
  color: var(--faint);
}
.more {
  margin-top: 8px;
}
.del-selected {
  margin-top: 10px;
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
  gap: 8px;
  margin-bottom: 10px;
  flex-wrap: wrap;
}
.key-title {
  font-weight: 600;
  font-family: ui-monospace, monospace;
  word-break: break-all;
}
.meta {
  color: var(--muted);
  font-size: 12px;
}
.value-area {
  flex: 0 1 auto;
  min-height: 0;
  overflow: auto;
}
.mono {
  font-family: ui-monospace, monospace;
}
.pair-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}
.pair-field {
  width: 200px;
  flex-shrink: 0;
}
.pair-value {
  flex: 1;
}
.pair-score {
  width: 120px;
  flex-shrink: 0;
}
.add-row {
  margin-top: 4px;
}
.stream-row {
  display: flex;
  gap: 10px;
  padding: 4px 8px;
  border-radius: 4px;
  font-size: 12px;
}
.stream-row:nth-child(odd) {
  background: rgba(128, 128, 128, 0.08);
}
.stream-id {
  color: #4f8ef7;
  flex-shrink: 0;
}
.stream-fields {
  word-break: break-all;
  white-space: pre-wrap;
}
.stream-new-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}
.save-bar {
  margin-top: 10px;
}
.empty-full {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 50vh;
  width: 100%;
}
.modal-foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
.new-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.field {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}
.label {
  width: 56px;
  flex-shrink: 0;
  padding-top: 6px;
  font-size: 13px;
  color: var(--muted);
}
</style>
