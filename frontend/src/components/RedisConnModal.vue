<script setup lang="ts">
import { computed, reactive, ref, watch } from "vue";
import {
  NButton,
  NInput,
  NInputNumber,
  NModal,
  NPopconfirm,
  NSpace,
  NSwitch,
  NTag,
  useMessage,
} from "naive-ui";
import * as ProfileSvc from "../../bindings/github.com/brein/awstool/internal/profile/service";
import * as Redis from "../../bindings/github.com/brein/awstool/internal/redissvc/service";
import type { RedisConn } from "../../bindings/github.com/brein/awstool/internal/profile/models";
import { activeRedisConn, errMsg, redisConns, refreshConns } from "../lib/state";

const show = defineModel<boolean>("show", { default: false });
const message = useMessage();

const conns = computed(() => redisConns.value);

// ------------------------------------------------------------- list mode
type Mode = "list" | "form";
const mode = ref<Mode>("list");
const editingName = ref<string | null>(null);

function blankConn(): RedisConn {
  return {
    name: "",
    addrs: ["127.0.0.1:6379"],
    username: "",
    password: "",
    db: 0,
    cluster: false,
  };
}
const form = reactive<RedisConn>(blankConn());
const addrText = ref("");
const saving = ref(false);
const testing = ref(false);
const testDetail = ref("");

watch(show, (v) => {
  if (v) {
    mode.value = "list";
    testDetail.value = "";
  }
});

function openCreate() {
  Object.assign(form, blankConn());
  addrText.value = (form.addrs ?? []).join("\n");
  editingName.value = null;
  testDetail.value = "";
  mode.value = "form";
}

function openEdit(c: RedisConn) {
  Object.assign(form, JSON.parse(JSON.stringify(c)));
  addrText.value = (c.addrs ?? []).join("\n");
  editingName.value = c.name;
  testDetail.value = "";
  mode.value = "form";
}

function syncAddrs() {
  form.addrs = addrText.value
    .split(/[\n,;]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

async function save() {
  if (!form.name.trim()) {
    message.error("连接名称必填");
    return;
  }
  syncAddrs();
  if ((form.addrs ?? []).length === 0) {
    message.error("至少填写一个地址，如 127.0.0.1:6379");
    return;
  }
  saving.value = true;
  try {
    await ProfileSvc.SaveRedisConn({ ...form });
    message.success("已保存");
    await refreshConns();
    if (!activeRedisConn.value) {
      await ProfileSvc.ActivateRedisConn(form.name);
      await refreshConns();
    }
    mode.value = "list";
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    saving.value = false;
  }
}

async function remove(c: RedisConn) {
  try {
    await ProfileSvc.DeleteRedisConn(c.name);
    message.success(`已删除 ${c.name}`);
    await refreshConns();
  } catch (e) {
    message.error(errMsg(e));
  }
}

async function testConn() {
  syncAddrs();
  testing.value = true;
  testDetail.value = "";
  try {
    const res = await Redis.TestConn({ ...form });
    testDetail.value = `连接成功：${res.mode} · ${res.dbSize} keys · ${res.elapsedMs}ms`;
    message.success("连接正常");
  } catch (e) {
    message.error(`连接失败: ${errMsg(e)}`);
  } finally {
    testing.value = false;
  }
}

function rowTitle(c: RedisConn): string {
  const addrs = (c.addrs ?? []).join(", ");
  return c.cluster ? `cluster · ${addrs}` : addrs;
}
</script>

<template>
  <NModal v-model:show="show" preset="card" title="Redis 连接" style="width: 620px">
    <!-- list mode -->
    <div v-if="mode === 'list'">
      <div v-if="conns.length === 0" class="conn-empty">还没有连接，先创建一个</div>
      <div
        v-for="c in conns"
        :key="c.name"
        class="conn-row"
        :class="{ active: c.name === activeRedisConn?.name }"
      >
        <div class="conn-main">
          <div class="conn-name">
            {{ c.name }}
            <NTag v-if="c.name === activeRedisConn?.name" size="small" type="success" :bordered="false">使用中</NTag>
            <NTag v-if="c.cluster" size="small" type="warning" :bordered="false">Cluster</NTag>
          </div>
          <div class="conn-meta">{{ rowTitle(c) }}</div>
        </div>
        <NSpace :size="4">
          <NButton
            v-if="c.name !== activeRedisConn?.name"
            size="tiny"
            type="primary"
            quaternary
            @click="ProfileSvc.ActivateRedisConn(c.name).then(refreshConns).then(() => message.success(`已切换到 ${c.name}`))"
          >
            激活
          </NButton>
          <NButton size="tiny" quaternary @click="openEdit(c)">编辑</NButton>
          <NPopconfirm @positive-click="remove(c)">
            <template #trigger>
              <NButton size="tiny" type="error" quaternary>删除</NButton>
            </template>
            删除连接 {{ c.name }}？
          </NPopconfirm>
        </NSpace>
      </div>
    </div>

    <!-- form mode -->
    <div v-else class="form">
        <div class="field">
          <div class="label">名称</div>
          <NInput v-model:value="form.name" placeholder="如 local / redis-cluster" :disabled="saving" />
        </div>
        <div class="field">
          <div class="label">Cluster</div>
          <div class="row">
            <NSwitch v-model:value="form.cluster" :disabled="saving" />
            <span class="sub">集群模式：每行一个节点地址</span>
          </div>
        </div>
        <div class="field">
          <div class="label">地址</div>
          <NInput
            v-model:value="addrText"
            type="textarea"
            :rows="form.cluster ? 4 : 2"
            placeholder="127.0.0.1:6379"
            :disabled="saving"
            @blur="syncAddrs"
          />
        </div>
        <div class="field">
          <div class="label">用户名</div>
          <NInput v-model:value="form.username" placeholder="可选（ACL）" :disabled="saving" />
        </div>
        <div class="field">
          <div class="label">密码</div>
          <NInput
            v-model:value="form.password"
            type="password"
            show-password-on="click"
            placeholder="可选"
            :disabled="saving"
          />
        </div>
        <div class="field">
          <div class="label">DB</div>
          <div class="row">
            <NInputNumber v-model:value="form.db" :min="0" :max="15" :disabled="saving || form.cluster" style="width: 120px" />
            <span v-if="form.cluster" class="sub">集群模式不支持多 DB</span>
          </div>
        </div>
        <div v-if="testDetail" class="test-ok">{{ testDetail }}</div>
    </div>

    <template #footer>
      <NSpace v-if="mode === 'list'" justify="end">
        <NButton quaternary @click="show = false">关闭</NButton>
        <NButton type="primary" @click="openCreate">新建连接</NButton>
      </NSpace>
      <NSpace v-else justify="space-between" style="width: 100%">
        <NButton :loading="testing" @click="testConn">测试连接</NButton>
        <NSpace>
          <NButton :disabled="saving" @click="mode = 'list'">取消</NButton>
          <NButton type="primary" :loading="saving" @click="save">保存</NButton>
        </NSpace>
      </NSpace>
    </template>
  </NModal>
</template>

<style scoped>
.conn-empty {
  color: var(--faint);
  font-size: 12px;
  padding: 12px 0;
}
.conn-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: 6px;
}
.conn-row + .conn-row {
  margin-top: 2px;
}
.conn-row:hover {
  background: rgba(128, 128, 128, 0.12);
}
.conn-row.active {
  background: rgba(79, 142, 247, 0.14);
}
.conn-main {
  flex: 1;
  min-width: 0;
}
.conn-name {
  display: flex;
  align-items: center;
  gap: 6px;
  font-weight: 600;
  font-size: 13px;
}
.conn-meta {
  color: var(--muted);
  font-size: 12px;
  margin-top: 2px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.form {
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
  width: 72px;
  flex-shrink: 0;
  padding-top: 6px;
  font-size: 13px;
  color: var(--muted);
}
.row {
  display: flex;
  align-items: center;
  gap: 10px;
}
.sub {
  color: var(--faint);
  font-size: 12px;
}
.test-ok {
  color: #67c23a;
  font-size: 12px;
}
</style>
