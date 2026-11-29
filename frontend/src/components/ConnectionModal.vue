<script setup lang="ts">
// Single connection manager for all three services, opened through
// openConnModal(service). Shows the list of connections first; a form
// replaces it while creating or editing.
import { computed, reactive, ref, watch } from "vue";
import AppModal from "./ui/AppModal.vue";
import AppButton from "./ui/AppButton.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppInput from "./ui/AppInput.vue";
import AppNumberInput from "./ui/AppNumberInput.vue";
import AppSegmented from "./ui/AppSegmented.vue";
import AppSwitch from "./ui/AppSwitch.vue";
import AppField from "./ui/AppField.vue";
import { toast, confirm } from "../lib/feedback";
import {
  activeDDBConn,
  activeRedisConn,
  activeS3Conn,
  activateConn,
  connModal,
  ddbConns,
  errMsg,
  redisConns,
  refreshConns,
  s3Conns,
} from "../lib/state";
import * as ProfileSvc from "../../bindings/github.com/brein/awstool/internal/profile/service";
import type { AWSConn, RedisConn } from "../../bindings/github.com/brein/awstool/internal/profile/models";
import * as DDB from "../../bindings/github.com/brein/awstool/internal/ddb/service";
import * as S3 from "../../bindings/github.com/brein/awstool/internal/s3svc/service";
import * as Redis from "../../bindings/github.com/brein/awstool/internal/redissvc/service";

const service = computed(() => connModal.service);
const isRedis = computed(() => service.value === "redis");
const isS3 = computed(() => service.value === "s3");
const title = computed(
  () => `${service.value === "dynamodb" ? "DynamoDB" : service.value === "s3" ? "S3" : "Redis"} 连接`
);

const conns = computed(() =>
  isRedis.value ? redisConns.value : isS3.value ? s3Conns.value : ddbConns.value
);
const active = computed(() =>
  isRedis.value ? activeRedisConn.value : isS3.value ? activeS3Conn.value : activeDDBConn.value
);

const mode = ref<"list" | "form">("list");
const saving = ref(false);
const testing = ref(false);

// The form always carries strings for the optional fields — an empty input is "".
type AWSForm = Omit<AWSConn, "sessionToken"> & { sessionToken: string };
type RedisForm = Omit<RedisConn, "username" | "password"> & { username: string; password: string };

function blankAWS(): AWSForm {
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

function blankRedis(): RedisForm {
  return { name: "", addrs: ["127.0.0.1:6379"], username: "", password: "", db: 0, cluster: false };
}

const aws = reactive<AWSForm>(blankAWS());
const redis = reactive<RedisForm>(blankRedis());
const addrText = ref("");

// Every open starts on the list, whatever was last edited.
watch(
  () => connModal.open,
  (v) => {
    if (v) mode.value = "list";
  }
);

function openCreate() {
  Object.assign(aws, blankAWS());
  Object.assign(redis, blankRedis());
  addrText.value = redis.addrs?.join("\n") ?? "";
  mode.value = "form";
}

function openEdit(c: AWSConn | RedisConn) {
  if ("addrs" in c) {
    Object.assign(redis, JSON.parse(JSON.stringify(c)));
    addrText.value = c.addrs?.join("\n") ?? "";
  } else {
    Object.assign(aws, JSON.parse(JSON.stringify(c)));
  }
  mode.value = "form";
}

function onLocalStack(v: boolean) {
  aws.isLocalStack = v;
  if (!v) return;
  aws.endpointURL = aws.endpointURL || "http://localhost:4566";
  aws.region = aws.region || "us-east-1";
  aws.accessKeyID = aws.accessKeyID || "test";
  aws.secretAccessKey = aws.secretAccessKey || "test";
  if (isS3.value) aws.pathStyle = true;
}

function syncAddrs() {
  redis.addrs = addrText.value
    .split(/[\n,;]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

async function save() {
  const name = (isRedis.value ? redis.name : aws.name).trim();
  if (!name) {
    toast("连接名称必填", "error");
    return;
  }
  if (isRedis.value) {
    syncAddrs();
    if ((redis.addrs ?? []).length === 0) {
      toast("至少填写一个地址，如 127.0.0.1:6379", "error");
      return;
    }
  }
  saving.value = true;
  try {
    if (isRedis.value) await ProfileSvc.SaveRedisConn({ ...redis });
    else if (isS3.value) await ProfileSvc.SaveS3Conn({ ...aws });
    else await ProfileSvc.SaveDynamoDBConn({ ...aws });
    toast("已保存");
    await refreshConns();
    // The first connection becomes active on its own.
    if (!active.value) await activateConn(service.value, name);
    mode.value = "list";
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    saving.value = false;
  }
}

async function remove(c: AWSConn | RedisConn) {
  const ok = await confirm({ title: `删除连接 ${c.name}？`, confirmText: "删除" });
  if (!ok) return;
  try {
    if (isRedis.value) await ProfileSvc.DeleteRedisConn(c.name);
    else if (isS3.value) await ProfileSvc.DeleteS3Conn(c.name);
    else await ProfileSvc.DeleteDynamoDBConn(c.name);
    toast(`已删除 ${c.name}`);
    await refreshConns();
  } catch (e) {
    toast(errMsg(e), "error");
  }
}

async function testConn() {
  testing.value = true;
  try {
    let summary: string;
    if (isRedis.value) {
      syncAddrs();
      const r = await Redis.TestConn({ ...redis });
      summary = `${r.mode} · ${r.dbSize} 个 Key`;
    } else if (isS3.value) {
      const r = await S3.TestConn({ ...aws });
      summary = `${r.buckets} 个 Bucket`;
    } else {
      const r = await DDB.TestConn({ ...aws });
      summary = `${r.tables} 张表`;
    }
    toast(`连接正常 · ${summary}`);
  } catch (e) {
    toast(`连接失败：${errMsg(e)}`, "error");
  } finally {
    testing.value = false;
  }
}

function metaOf(c: AWSConn | RedisConn): string {
  if ("addrs" in c) {
    const addrs = (c.addrs ?? []).join(", ");
    return c.cluster ? `cluster · ${addrs}` : addrs;
  }
  const parts = [c.endpointURL || "AWS", c.region || "us-east-1"];
  if (isS3.value) parts.push(c.pathStyle ? "Path Style" : "Virtual Host");
  return parts.join(" · ");
}
</script>

<template>
  <AppModal v-model:open="connModal.open" :title="title" :width="640" :close-on-overlay="!saving" :close-on-esc="!saving">
    <div v-if="mode === 'list'" class="conns">
      <p v-if="conns.length === 0" class="conns__empty t-2">没有连接</p>
      <div
        v-for="c in conns"
        :key="c.name"
        class="conn-row reveal-host"
        :class="{ 'is-active': c.name === active?.name }"
        @click="void activateConn(service, c.name)"
      >
        <span class="conn-row__dot" :class="{ 'is-on': c.name === active?.name }" />
        <span class="conn-row__main">
          <span class="conn-row__name">{{ c.name }}</span>
          <span class="conn-row__meta t-2 mono">{{ metaOf(c) }}</span>
        </span>
        <span class="conn-row__act reveal" @click.stop>
          <AppIconButton icon="pen" :label="`编辑 ${c.name}`" size="sm" @click="openEdit(c)" />
          <AppIconButton icon="trash" :label="`删除 ${c.name}`" size="sm" @click="remove(c)" />
        </span>
      </div>
    </div>

    <div v-else class="conn-form">
      <AppField label="名称">
        <AppInput
          :model-value="isRedis ? redis.name : aws.name"
          placeholder="localstack / minio / redis-local"
          :disabled="saving"
          autofocus
          @update:model-value="(v: string) => ((isRedis ? redis : aws).name = v)"
        />
      </AppField>

      <template v-if="isRedis">
        <AppField label="Cluster">
          <AppSwitch v-model="redis.cluster" label="Cluster" :disabled="saving" />
        </AppField>
        <AppField label="地址">
          <AppInput v-model="addrText" type="textarea" :rows="redis.cluster ? 4 : 2" mono placeholder="127.0.0.1:6379" :disabled="saving" />
        </AppField>
        <AppField label="用户名">
          <AppInput v-model="redis.username" placeholder="可选" :disabled="saving" />
        </AppField>
        <AppField label="密码">
          <AppInput v-model="redis.password" type="password" reveal placeholder="可选" :disabled="saving" />
        </AppField>
        <AppField label="DB">
          <AppNumberInput v-model="redis.db" :min="0" :max="15" :disabled="saving || redis.cluster" />
        </AppField>
      </template>

      <template v-else>
        <AppField label="LocalStack">
          <AppSwitch :model-value="aws.isLocalStack" label="LocalStack" :disabled="saving" @update:model-value="onLocalStack" />
        </AppField>
        <AppField label="Endpoint">
          <AppInput
            v-model="aws.endpointURL"
            mono
            :placeholder="isS3 ? 'http://localhost:9000' : 'http://localhost:8000'"
            :disabled="saving"
          />
        </AppField>
        <AppField label="Region">
          <AppInput v-model="aws.region" placeholder="us-east-1" mono :disabled="saving" />
        </AppField>
        <AppField label="Access Key">
          <AppInput v-model="aws.accessKeyID" mono :disabled="saving" />
        </AppField>
        <AppField label="Secret Key">
          <AppInput v-model="aws.secretAccessKey" type="password" reveal mono :disabled="saving" />
        </AppField>
        <AppField label="Session Token">
          <AppInput v-model="aws.sessionToken" type="password" reveal mono placeholder="可选" :disabled="saving" />
        </AppField>
        <AppField v-if="isS3" label="寻址风格">
          <AppSegmented
            :model-value="aws.pathStyle ? 'path' : 'vhost'"
            :options="[
              { label: 'Virtual Host', value: 'vhost' },
              { label: 'Path Style', value: 'path' },
            ]"
            :disabled="saving"
            @update:model-value="(v: string) => (aws.pathStyle = v === 'path')"
          />
        </AppField>
      </template>
    </div>

    <template #footer>
      <template v-if="mode === 'list'">
        <AppButton variant="ghost" @click="connModal.open = false">关闭</AppButton>
        <AppButton variant="primary" icon="plus" @click="openCreate">新建连接</AppButton>
      </template>
      <template v-else>
        <AppButton class="conn-form__test" :loading="testing" @click="testConn">测试连接</AppButton>
        <AppButton :disabled="saving" @click="mode = 'list'">取消</AppButton>
        <AppButton variant="primary" :loading="saving" @click="save">保存</AppButton>
      </template>
    </template>
  </AppModal>
</template>

<style scoped>
.conns {
  display: flex;
  flex-direction: column;
  gap: var(--s1);
}

.conns__empty {
  padding: var(--s6) 0;
  text-align: center;
}

.conn-row {
  display: flex;
  align-items: center;
  gap: var(--s3);
  height: 64px;
  padding: 0 var(--s4);
  border-radius: var(--r-md);
  cursor: pointer;
  transition: background-color var(--dur-fast) var(--ease);
}

.conn-row:hover {
  background: var(--bg-hover);
}

/* The current connection is marked by the accent dot, not a badge. */
.conn-row.is-active .conn-row__dot {
  background: var(--accent);
}

.conn-row__dot {
  width: var(--s2);
  height: var(--s2);
  border-radius: 50%;
  flex: none;
  background: transparent;
}

.conn-row__main {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
}

.conn-row__name,
.conn-row__meta {
  font-size: 14px;
  line-height: 20px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.conn-row.is-active .conn-row__name {
  font-weight: 500;
}

.conn-row__act {
  display: inline-flex;
  gap: var(--s1);
}

.conn-form {
  display: flex;
  flex-direction: column;
  gap: var(--s5);
}

.conn-form__test {
  margin-right: auto;
}
</style>
