<script setup lang="ts">
import { computed, reactive, ref, watch } from "vue";
import {
  NButton,
  NInput,
  NModal,
  NPopconfirm,
  NRadioButton,
  NRadioGroup,
  NSpace,
  NSwitch,
  NTag,
  useMessage,
} from "naive-ui";
import * as ProfileSvc from "../../bindings/github.com/brein/awstool/internal/profile/service";
import type { AWSConn } from "../../bindings/github.com/brein/awstool/internal/profile/models";
import * as DDB from "../../bindings/github.com/brein/awstool/internal/ddb/service";
import * as S3 from "../../bindings/github.com/brein/awstool/internal/s3svc/service";
import { activateDDBConn, activateS3Conn, activeDDBConn, activeS3Conn, ddbConns, errMsg, refreshConns, s3Conns } from "../lib/state";

const props = defineProps<{ service: "dynamodb" | "s3" }>();
const show = defineModel<boolean>("show", { default: false });
const message = useMessage();

const isS3 = computed(() => props.service === "s3");
const conns = computed(() => (isS3.value ? s3Conns.value : ddbConns.value));
const activeConn = computed(() => (isS3.value ? activeS3Conn.value : activeDDBConn.value));

function activate(name: string) {
  return isS3.value ? activateS3Conn(name) : activateDDBConn(name);
}

// ------------------------------------------------------------- list mode
type Mode = "list" | "form";
const mode = ref<Mode>("list");
const editingName = ref<string | null>(null); // null => creating

function blankConn(): AWSConn {
  return {
    name: "",
    endpointURL: "",
    region: "us-east-1",
    accessKeyID: "",
    secretAccessKey: "",
    sessionToken: "",
    isLocalStack: false,
    pathStyle: false,
  };
}
const form = reactive<AWSConn>(blankConn());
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
  editingName.value = null;
  testDetail.value = "";
  mode.value = "form";
}

function openEdit(c: AWSConn) {
  Object.assign(form, JSON.parse(JSON.stringify(c)));
  editingName.value = c.name;
  testDetail.value = "";
  mode.value = "form";
}

function onLocalStackToggle(v: boolean) {
  form.isLocalStack = v;
  if (v) {
    form.endpointURL = form.endpointURL || "http://localhost:4566";
    form.region = form.region || "us-east-1";
    form.accessKeyID = form.accessKeyID || "test";
    form.secretAccessKey = form.secretAccessKey || "test";
    if (isS3.value) form.pathStyle = true;
  }
}

async function save() {
  if (!form.name.trim()) {
    message.error("连接名称必填");
    return;
  }
  saving.value = true;
  try {
    if (isS3.value) {
      await ProfileSvc.SaveS3Conn({ ...form });
    } else {
      await ProfileSvc.SaveDynamoDBConn({ ...form });
    }
    message.success("已保存");
    await refreshConns();
    // first connection becomes active automatically
    if (!activeConn.value) await activate(form.name);
    mode.value = "list";
  } catch (e) {
    message.error(errMsg(e));
  } finally {
    saving.value = false;
  }
}

async function remove(c: AWSConn) {
  try {
    if (isS3.value) {
      await ProfileSvc.DeleteS3Conn(c.name);
    } else {
      await ProfileSvc.DeleteDynamoDBConn(c.name);
    }
    message.success(`已删除 ${c.name}`);
    await refreshConns();
  } catch (e) {
    message.error(errMsg(e));
  }
}

async function testConn() {
  testing.value = true;
  testDetail.value = "";
  try {
    if (isS3.value) {
      const res = await S3.TestConn({ ...form });
      testDetail.value = `连接成功：${res.buckets} 个 Bucket · ${res.elapsedMs}ms`;
    } else {
      const res = await DDB.TestConn({ ...form });
      testDetail.value = `连接成功：${res.tables} 个表 · ${res.elapsedMs}ms`;
    }
    message.success("连接正常");
  } catch (e) {
    message.error(`连接失败: ${errMsg(e)}`);
  } finally {
    testing.value = false;
  }
}

function rowTitle(c: AWSConn): string {
  return c.endpointURL || "AWS 默认 Endpoint";
}
</script>

<template>
  <NModal
    v-model:show="show"
    preset="card"
    :title="isS3 ? 'S3 连接' : 'DynamoDB 连接'"
    style="width: 640px"
  >
    <!-- list mode -->
    <div v-if="mode === 'list'">
      <div v-if="conns.length === 0" class="conn-empty">还没有连接，先创建一个</div>
      <div v-for="c in conns" :key="c.name" class="conn-row" :class="{ active: c.name === activeConn?.name }">
        <div class="conn-main">
          <div class="conn-name">
            {{ c.name }}
            <NTag v-if="c.name === activeConn?.name" size="small" type="success" :bordered="false">使用中</NTag>
            <NTag v-if="c.isLocalStack" size="small" type="warning" :bordered="false">LocalStack</NTag>
          </div>
          <div class="conn-meta">
            {{ rowTitle(c) }} · {{ c.region || "us-east-1" }}
            <template v-if="isS3"> · {{ c.pathStyle ? "Path Style" : "Virtual Host" }}</template>
          </div>
        </div>
        <NSpace :size="4">
          <NButton
            v-if="c.name !== activeConn?.name"
            size="tiny"
            type="primary"
            quaternary
            @click="activate(c.name).then(() => message.success(`已切换到 ${c.name}`))"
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
          <NInput v-model:value="form.name" placeholder="如 localstack / ddb-local / minio" :disabled="saving" />
        </div>
        <div class="field">
          <div class="label">LocalStack</div>
          <div class="row">
            <NSwitch :value="form.isLocalStack" @update:value="onLocalStackToggle" />
            <span class="sub">开启后自动补 test 凭证</span>
          </div>
        </div>
        <div class="field">
          <div class="label">Endpoint</div>
          <NInput
            v-model:value="form.endpointURL"
            :placeholder="isS3 ? '留空走真实 AWS；如 http://localhost:9000 (MinIO)' : '留空走真实 AWS；如 http://localhost:8000 (DynamoDB Local)'"
            :disabled="saving"
          />
        </div>
        <div class="field">
          <div class="label">Region</div>
          <NInput v-model:value="form.region" placeholder="us-east-1" :disabled="saving" />
        </div>
        <div class="field">
          <div class="label">Access Key</div>
          <NInput v-model:value="form.accessKeyID" placeholder="" :disabled="saving" />
        </div>
        <div class="field">
          <div class="label">Secret Key</div>
          <NInput
            v-model:value="form.secretAccessKey"
            type="password"
            show-password-on="click"
            :disabled="saving"
          />
        </div>
        <div class="field">
          <div class="label">Session Token</div>
          <NInput
            v-model:value="form.sessionToken"
            type="password"
            show-password-on="click"
            placeholder="可选"
            :disabled="saving"
          />
        </div>
        <div v-if="isS3" class="field">
          <div class="label">寻址风格</div>
          <NRadioGroup v-model:value="form.pathStyle" :disabled="saving">
            <NRadioButton :value="false">Virtual Host</NRadioButton>
            <NRadioButton :value="true">Path Style</NRadioButton>
          </NRadioGroup>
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
  width: 96px;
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
