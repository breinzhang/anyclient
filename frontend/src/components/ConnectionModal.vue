<script setup lang="ts">
import { computed, reactive, ref, watch } from "vue";
import AppModal from "./ui/AppModal.vue";
import AppButton from "./ui/AppButton.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppIcon from "./ui/AppIcon.vue";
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
  awsConnMeta,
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
const title = computed(() => {
  const svc = service.value === "dynamodb" ? "DynamoDB" : service.value === "s3" ? "S3" : "Redis";
  if (mode.value === "form") return `${editingName.value ? "编辑" : "新建"} ${svc} 连接`;
  return `${svc} 连接管理`;
});

const conns = computed(() =>
  isRedis.value ? redisConns.value : isS3.value ? s3Conns.value : ddbConns.value
);
const active = computed(() =>
  isRedis.value ? activeRedisConn.value : isS3.value ? activeS3Conn.value : activeDDBConn.value
);

const mode = ref<"list" | "form">("list");
const editingName = ref("");
const saving = ref(false);
const testing = ref(false);
const formError = ref("");
const testStatus = ref<{ ok: boolean; text: string } | null>(null);

type AWSForm = Omit<AWSConn, "awsProfile" | "sessionToken"> & { awsProfile: string; sessionToken: string };
type RedisForm = Omit<RedisConn, "username" | "password"> & { username: string; password: string };

function blankAWS(): AWSForm {
  return {
    name: "",
    endpointURL: "",
    region: "us-east-1",
    awsProfile: "",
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
const useAWSProfile = ref(false);
const profileRegion = ref("");
const profileSelect = ref<HTMLSelectElement | null>(null);
const profileNames = ref<string[]>([]);
const loadingProfiles = ref(false);
const profileError = ref("");
const profileHint = computed(() => {
  if (loadingProfiles.value) return "正在读取本机 AWS Profile…";
  if (profileError.value) return "读取失败，请检查 AWS 配置文件后刷新。";
  if (profileNames.value.length === 0) return "未找到 AWS Profile。运行 aws configure sso 创建后刷新。";
  return "使用 AWS CLI 的登录会话。会话过期时运行 aws sso login --profile <profile> 后重试。";
});
const redis = reactive<RedisForm>(blankRedis());
const addrText = ref("");

watch(
  () => connModal.open,
  (v) => {
    if (v) {
      mode.value = "list";
      formError.value = "";
      testStatus.value = null;
    }
  }
);

watch(
  () => connModal.open && mode.value === "form" && !isRedis.value && useAWSProfile.value,
  (visible) => { if (visible) void loadAWSProfiles(); }
);

async function loadAWSProfiles() {
  if (loadingProfiles.value) return;
  loadingProfiles.value = true;
  profileError.value = "";
  try {
    profileNames.value = await ProfileSvc.ListAWSProfiles() ?? [];
  } catch (e) {
    profileNames.value = [];
    profileError.value = errMsg(e);
  } finally {
    loadingProfiles.value = false;
  }
}

function openCreate() {
  editingName.value = "";
  formError.value = "";
  testStatus.value = null;
  Object.assign(aws, blankAWS());
  useAWSProfile.value = false;
  profileRegion.value = "";
  Object.assign(redis, blankRedis());
  addrText.value = redis.addrs?.join("\n") ?? "";
  mode.value = "form";
}

function openEdit(c: AWSConn | RedisConn) {
  editingName.value = c.name;
  formError.value = "";
  testStatus.value = null;
  if ("addrs" in c) {
    Object.assign(redis, JSON.parse(JSON.stringify(c)));
    addrText.value = c.addrs?.join("\n") ?? "";
  } else {
    useAWSProfile.value = !!c.awsProfile;
    profileRegion.value = c.awsProfile ? c.region : "";
    Object.assign(aws, blankAWS(), { ...c, region: c.awsProfile ? blankAWS().region : c.region });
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

function awsPayload(): AWSConn {
  if (!useAWSProfile.value) return { ...aws, awsProfile: "" };
  return {
    ...blankAWS(),
    name: aws.name,
    awsProfile: aws.awsProfile,
    region: profileRegion.value.trim(),
    pathStyle: aws.pathStyle,
  };
}

function syncAddrs() {
  redis.addrs = addrText.value
    .split(/[\n,;]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

async function save() {
  if (saving.value || testing.value) return;
  formError.value = "";
  if (!isRedis.value && useAWSProfile.value && (loadingProfiles.value || !profileSelect.value?.reportValidity())) return;
  const name = (isRedis.value ? redis.name : aws.name).trim();
  if (!name) {
    formError.value = "请填写连接名称";
    return;
  }
  if (isRedis.value) {
    syncAddrs();
    if ((redis.addrs ?? []).length === 0) {
      formError.value = "至少填写一个地址，例如 127.0.0.1:6379";
      return;
    }
  }
  saving.value = true;
  try {
    if (isRedis.value) await ProfileSvc.SaveRedisConn({ ...redis });
    else if (isS3.value) await ProfileSvc.SaveS3Conn(awsPayload());
    else await ProfileSvc.SaveDynamoDBConn(awsPayload());
    toast("已保存连接");
    await refreshConns();
    if (!active.value) await activateConn(service.value, name);
    mode.value = "list";
  } catch (e) {
    formError.value = errMsg(e);
  } finally {
    saving.value = false;
  }
}

async function remove(c: AWSConn | RedisConn) {
  const ok = await confirm({ title: `删除连接 ${c.name}？`, confirmText: "删除", destructive: true });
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
  formError.value = "";
  testStatus.value = null;
  if (!isRedis.value && useAWSProfile.value && (loadingProfiles.value || !profileSelect.value?.reportValidity())) return;
  testing.value = true;
  try {
    let summary: string;
    if (isRedis.value) {
      syncAddrs();
      const r = await Redis.TestConn({ ...redis });
      summary = `${r.mode} · ${r.dbSize} 个 Key (${r.elapsedMs}ms)`;
    } else if (isS3.value) {
      const r = await S3.TestConn(awsPayload());
      summary = `${r.buckets} 个 Bucket (${r.elapsedMs}ms)`;
    } else {
      const r = await DDB.TestConn(awsPayload());
      summary = `${r.tables} 张表 (${r.elapsedMs}ms)`;
    }
    testStatus.value = { ok: true, text: `连接成功 · ${summary}` };
  } catch (e) {
    testStatus.value = { ok: false, text: `连接失败：${errMsg(e)}` };
  } finally {
    testing.value = false;
  }
}

function metaOf(c: AWSConn | RedisConn): string {
  if ("addrs" in c) {
    const addrs = (c.addrs ?? []).join(", ");
    return c.cluster ? `cluster · ${addrs}` : addrs;
  }
  const parts = [awsConnMeta(c)];
  if (isS3.value) parts.push(c.pathStyle ? "Path Style" : "Virtual Host");
  return parts.join(" · ");
}
</script>

<template>
  <AppModal v-model:open="connModal.open" :title="title" :width="600" :close-on-overlay="!saving" :close-on-esc="!saving">
    <div v-if="mode === 'list'" class="conns">
      <div v-if="conns.length === 0" class="conns__empty">
        <p class="t-2">尚未添加任何连接</p>
        <AppButton variant="primary" size="sm" icon="plus" @click="openCreate">新建连接</AppButton>
      </div>
      <div
        v-for="c in conns"
        :key="c.name"
        class="conn-row reveal-host"
        :class="{ 'is-active': c.name === active?.name }"
      >
        <button
          type="button"
          class="conn-row__select"
          @click="void activateConn(service, c.name)"
        >
          <span class="conn-row__dot" :class="{ 'is-on': c.name === active?.name }" />
          <span class="conn-row__main">
            <span class="conn-row__name">
              <span>{{ c.name }}</span>
              <span v-if="c.name === active?.name" class="badge badge--success">当前</span>
            </span>
            <span class="conn-row__meta t-2 mono">{{ metaOf(c) }}</span>
          </span>
        </button>
        <span class="conn-row__act row-action">
          <AppIconButton icon="pen" :label="`编辑 ${c.name}`" size="sm" @click="openEdit(c)" />
          <AppIconButton icon="trash" variant="danger" :label="`删除 ${c.name}`" size="sm" @click="remove(c)" />
        </span>
      </div>
    </div>

    <form v-else id="conn-modal-form" class="conn-form" @submit.prevent="save">
      <div v-if="formError" class="error-banner" role="alert">
        <AppIcon name="alert" :size="15" />
        <span>{{ formError }}</span>
      </div>
      <div v-if="testStatus" :class="testStatus.ok ? 'success-banner' : 'error-banner'" role="status">
        <AppIcon :name="testStatus.ok ? 'checkCircle' : 'alert'" :size="15" />
        <span>{{ testStatus.text }}</span>
      </div>

      <AppField label="名称" required>
        <AppInput
          :model-value="isRedis ? redis.name : aws.name"
          placeholder="localstack / minio / redis-local"
          :disabled="saving"
          required
          autofocus
          @update:model-value="(v: string) => ((isRedis ? redis : aws).name = v)"
        />
      </AppField>

      <template v-if="isRedis">
        <AppField label="Cluster 模式">
          <AppSwitch v-model="redis.cluster" label="Cluster" :disabled="saving" />
        </AppField>
        <AppField label="地址" required :hint="redis.cluster ? '每行一个节点地址，如 127.0.0.1:7000' : '主机与端口，如 127.0.0.1:6379'">
          <AppInput v-model="addrText" type="textarea" :rows="redis.cluster ? 3 : 2" mono placeholder="127.0.0.1:6379" :disabled="saving" />
        </AppField>
        <AppField label="用户名">
          <AppInput v-model="redis.username" placeholder="可选" :disabled="saving" />
        </AppField>
        <AppField label="密码">
          <AppInput v-model="redis.password" type="password" reveal placeholder="可选" :disabled="saving" />
        </AppField>
        <AppField label="DB 索引">
          <AppNumberInput v-model="redis.db" :min="0" :max="15" :disabled="saving || redis.cluster" />
        </AppField>
      </template>

      <template v-else>
        <AppField label="凭证来源">
          <AppSegmented
            :model-value="useAWSProfile ? 'profile' : 'manual'"
            :options="[
              { label: '手动配置', value: 'manual' },
              { label: 'AWS Profile', value: 'profile' },
            ]"
            label="凭证来源"
            :disabled="saving || testing"
            @update:model-value="(v: string) => { useAWSProfile = v === 'profile'; testStatus = null; }"
          />
        </AppField>
        <template v-if="useAWSProfile">
          <AppField v-slot="{ id, describedBy }" label="AWS Profile" required :hint="profileHint" :error="profileError">
            <select
              :id="id"
              ref="profileSelect"
              v-model="aws.awsProfile"
              class="field mono"
              :aria-describedby="describedBy"
              :disabled="saving || testing || loadingProfiles"
              required
              @change="testStatus = null"
            >
              <option value="" disabled>选择 Profile</option>
              <option v-if="aws.awsProfile && !profileNames.includes(aws.awsProfile)" :value="aws.awsProfile">
                {{ aws.awsProfile }}{{ loadingProfiles || profileError ? '' : '（未找到）' }}
              </option>
              <option v-for="name in profileNames" :key="name" :value="name">{{ name }}</option>
            </select>
            <AppIconButton icon="refresh" label="刷新 AWS Profile" :disabled="saving || testing" :loading="loadingProfiles" @click="loadAWSProfiles" />
          </AppField>
          <AppField label="Region" hint="留空时使用 AWS 配置中的 Region。">
            <AppInput v-model="profileRegion" placeholder="例如 ap-southeast-1" mono :disabled="saving || testing" />
          </AppField>
        </template>
        <template v-else>
          <AppField label="LocalStack" hint="开启后自动补全本地测试端点与凭证">
            <AppSwitch :model-value="aws.isLocalStack" label="LocalStack" :disabled="saving" @update:model-value="onLocalStack" />
          </AppField>
          <AppField label="Endpoint" hint="留空将使用标准 AWS 服务端点">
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
        </template>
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
    </form>

    <template #footer>
      <template v-if="mode === 'list'">
        <AppButton variant="ghost" @click="connModal.open = false">关闭</AppButton>
        <AppButton variant="primary" icon="plus" @click="openCreate">新建连接</AppButton>
      </template>
      <template v-else>
        <AppButton class="conn-form__test" :loading="testing" :disabled="saving || (useAWSProfile && !isRedis && loadingProfiles)" @click="testConn">测试连接</AppButton>
        <AppButton :disabled="saving" @click="mode = 'list'">返回列表</AppButton>
        <AppButton type="submit" form="conn-modal-form" variant="primary" :loading="saving" :disabled="testing || (useAWSProfile && !isRedis && loadingProfiles)">保存</AppButton>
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
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--s3);
  padding: var(--s8) 0;
  text-align: center;
}

.conn-row {
  display: flex;
  align-items: center;
  gap: var(--s2);
  padding: var(--s2) var(--s3);
  border-radius: var(--r-md);
  border: 1px solid transparent;
  transition:
    background-color var(--dur-fast) var(--ease),
    border-color var(--dur-fast) var(--ease);
}

.conn-row:hover {
  background: var(--bg-hover);
}

.conn-row.is-active {
  background: var(--bg-subtle);
  border-color: var(--border-subtle);
}

.conn-row__select {
  display: flex;
  align-items: center;
  gap: var(--s3);
  flex: 1;
  min-width: 0;
  text-align: left;
}

.conn-row__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex: none;
  background: var(--border);
}

.conn-row__dot.is-on {
  background: var(--success);
}

.conn-row__main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex: 1;
  min-width: 0;
}

.conn-row__name {
  display: inline-flex;
  align-items: center;
  gap: var(--s2);
  font-size: var(--fs-sm);
  font-weight: 500;
}

.conn-row.is-active .conn-row__name {
  font-weight: 600;
}

.conn-row__meta {
  font-size: var(--fs-xs);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.conn-row__act {
  display: inline-flex;
  gap: 2px;
  flex: none;
}

.conn-form {
  display: flex;
  flex-direction: column;
  gap: var(--s3);
}

.conn-form__test {
  margin-inline-end: auto;
}
</style>
