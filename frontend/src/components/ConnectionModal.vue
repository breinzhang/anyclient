<script setup lang="ts">
import { computed, reactive, ref, watch } from "vue";
import AppModal from "./ui/AppModal.vue";
import AppButton from "./ui/AppButton.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppIcon from "./ui/AppIcon.vue";
import AppInput from "./ui/AppInput.vue";
import AppNumberInput from "./ui/AppNumberInput.vue";
import AppSegmented from "./ui/AppSegmented.vue";
import AppSelect, { type SelectOption } from "./ui/AppSelect.vue";
import AppSwitch from "./ui/AppSwitch.vue";
import AppField from "./ui/AppField.vue";
import { toast, confirm } from "../lib/feedback";
import {
  activeDDBConn,
  activeMySQLConn,
  activeRedisConn,
  activeS3Conn,
  activateConn,
  awsConnMeta,
  connModal,
  ddbConns,
  errMsg,
  mysqlConnMeta,
  mysqlConns,
  redisConns,
  refreshConns,
  s3Conns,
} from "../lib/state";
import * as ProfileSvc from "../../bindings/github.com/brein/awstool/internal/profile/service";
import type { AWSConn, MySQLConn, RedisConn } from "../../bindings/github.com/brein/awstool/internal/profile/models";
import * as DDB from "../../bindings/github.com/brein/awstool/internal/ddb/service";
import * as S3 from "../../bindings/github.com/brein/awstool/internal/s3svc/service";
import * as Redis from "../../bindings/github.com/brein/awstool/internal/redissvc/service";
import * as MySQL from "../../bindings/github.com/brein/awstool/internal/mysqlsvc/service";
import type { AuroraCluster } from "../../bindings/github.com/brein/awstool/internal/mysqlsvc/models";

const service = computed(() => connModal.service);
const isRedis = computed(() => service.value === "redis");
const isMySQL = computed(() => service.value === "mysql");
const isS3 = computed(() => service.value === "s3");
const isAWSService = computed(() => !isRedis.value && !isMySQL.value);

const title = computed(() => {
  const svc =
    service.value === "dynamodb"
      ? "DynamoDB"
      : service.value === "s3"
        ? "S3"
        : service.value === "redis"
          ? "Redis"
          : "MySQL / Aurora";
  if (mode.value === "form") return `${editingName.value ? "编辑" : "新建"} ${svc} 连接`;
  return `${svc} 连接管理`;
});

const conns = computed(() =>
  isRedis.value
    ? redisConns.value
    : isMySQL.value
      ? mysqlConns.value
      : isS3.value
        ? s3Conns.value
        : ddbConns.value
);
const active = computed(() =>
  isRedis.value
    ? activeRedisConn.value
    : isMySQL.value
      ? activeMySQLConn.value
      : isS3.value
        ? activeS3Conn.value
        : activeDDBConn.value
);

const mode = ref<"list" | "form">("list");
const editingName = ref("");
const saving = ref(false);
const testing = ref(false);
const formError = ref("");
const testStatus = ref<{ ok: boolean; text: string } | null>(null);

type AWSForm = Omit<AWSConn, "awsProfile" | "sessionToken"> & { awsProfile: string; sessionToken: string };
type RedisForm = Omit<RedisConn, "username" | "password"> & { username: string; password: string };
type MySQLForm = {
  name: string;
  host: string;
  port: number | null;
  username: string;
  password: string;
  database: string;
  tlsMode: string;
  isAurora: boolean;
  readerHost: string;
  readOnly: boolean;
  authMode: "password" | "iam";
  region: string;
  awsProfile: string;
  accessKeyID: string;
  secretAccessKey: string;
  sessionToken: string;
  sshEnabled: boolean;
  sshHost: string;
  sshPort: number | null;
  sshUser: string;
  sshPassword: string;
  sshPrivateKeyPath: string;
  sshPassphrase: string;
};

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

function blankMySQL(): MySQLForm {
  return {
    name: "",
    host: "127.0.0.1",
    port: 3306,
    username: "root",
    password: "",
    database: "",
    tlsMode: "preferred",
    isAurora: false,
    readerHost: "",
    readOnly: false,
    authMode: "password",
    region: "us-east-1",
    awsProfile: "",
    accessKeyID: "",
    secretAccessKey: "",
    sessionToken: "",
    sshEnabled: false,
    sshHost: "",
    sshPort: 22,
    sshUser: "",
    sshPassword: "",
    sshPrivateKeyPath: "",
    sshPassphrase: "",
  };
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

const mysql = reactive<MySQLForm>(blankMySQL());
const mysqlUseAWSProfile = ref(false);
const showAuroraDiscovery = ref(false);
const discoveringClusters = ref(false);
const discoveredClusters = ref<AuroraCluster[]>([]);
const discoverError = ref("");

const needMySQLAWSCreds = computed(() => mysql.isAurora && (mysql.authMode === "iam" || showAuroraDiscovery.value));

const MYSQL_TLS_OPTIONS = computed<SelectOption[]>(() => {
  const iam = mysql.isAurora && mysql.authMode === "iam";
  return [
    { label: "AWS RDS / Aurora 证书", value: "aws-rds" },
    { label: "严格验证（系统 CA）", value: "true" },
    { label: "启用 TLS（跳过证书校验）", value: "skip-verify" },
    ...(iam ? [] : [{ label: "优先加密（回退明文）", value: "preferred" }, { label: "关闭 TLS", value: "false" }]),
  ];
});

watch(
  () => connModal.open,
  (v) => {
    if (v) {
      mode.value = "list";
      formError.value = "";
      testStatus.value = null;
      discoveredClusters.value = [];
      discoverError.value = "";
    }
  }
);

watch(
  () =>
    connModal.open &&
    mode.value === "form" &&
    ((isAWSService.value && useAWSProfile.value) || (isMySQL.value && needMySQLAWSCreds.value && mysqlUseAWSProfile.value)),
  (visible) => {
    if (visible) void loadAWSProfiles();
  }
);

async function loadAWSProfiles() {
  if (loadingProfiles.value) return;
  loadingProfiles.value = true;
  profileError.value = "";
  try {
    profileNames.value = (await ProfileSvc.ListAWSProfiles()) ?? [];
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
  Object.assign(mysql, blankMySQL());
  mysqlUseAWSProfile.value = false;
  showAuroraDiscovery.value = false;
  discoveredClusters.value = [];
  discoverError.value = "";
  mode.value = "form";
}

function openEdit(c: AWSConn | RedisConn | MySQLConn) {
  editingName.value = c.name;
  formError.value = "";
  testStatus.value = null;
  discoveredClusters.value = [];
  discoverError.value = "";
  if ("addrs" in c) {
    Object.assign(redis, JSON.parse(JSON.stringify(c)));
    addrText.value = c.addrs?.join("\n") ?? "";
  } else if ("host" in c) {
    Object.assign(mysql, blankMySQL(), {
      ...c,
      port: c.port || 3306,
      password: c.password ?? "",
      database: c.database ?? "",
      tlsMode: c.tlsMode || (c.isAurora ? "aws-rds" : "preferred"),
      isAurora: !!c.isAurora,
      readerHost: c.readerHost ?? "",
      readOnly: !!c.readOnly,
      authMode: c.authMode === "iam" ? "iam" : "password",
      region: c.region ?? (c.awsProfile ? "" : "us-east-1"),
      awsProfile: c.awsProfile ?? "",
      accessKeyID: c.accessKeyID ?? "",
      secretAccessKey: c.secretAccessKey ?? "",
      sessionToken: c.sessionToken ?? "",
      sshEnabled: !!c.sshEnabled,
      sshHost: c.sshHost ?? "",
      sshPort: c.sshPort || 22,
      sshUser: c.sshUser ?? "",
      sshPassword: c.sshPassword ?? "",
      sshPrivateKeyPath: c.sshPrivateKeyPath ?? "",
      sshPassphrase: c.sshPassphrase ?? "",
    });
    mysqlUseAWSProfile.value = !!c.awsProfile;
    showAuroraDiscovery.value = false;
  } else {
    useAWSProfile.value = !!c.awsProfile;
    profileRegion.value = c.awsProfile ? c.region : "";
    Object.assign(aws, blankAWS(), { ...c, region: c.awsProfile ? blankAWS().region : c.region });
  }
  mode.value = "form";
}

function onMySQLEngineChange(v: string) {
  const aurora = v === "aurora";
  mysql.isAurora = aurora;
  testStatus.value = null;
  if (aurora) {
    if (mysql.host === "127.0.0.1") mysql.host = "";
    if (mysql.username === "root") mysql.username = "admin";
    if (mysql.tlsMode === "preferred" || mysql.tlsMode === "false") mysql.tlsMode = "aws-rds";
  } else {
    mysql.authMode = "password";
    mysql.readerHost = "";
    showAuroraDiscovery.value = false;
    if (!mysql.host) mysql.host = "127.0.0.1";
    if (mysql.tlsMode === "aws-rds") mysql.tlsMode = "preferred";
  }
}

function onMySQLAuthModeChange(v: string) {
  mysql.authMode = v === "iam" ? "iam" : "password";
  testStatus.value = null;
  if (mysql.authMode === "iam" && (mysql.tlsMode === "false" || mysql.tlsMode === "preferred")) {
    mysql.tlsMode = "aws-rds";
  }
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

function mysqlPayload(): MySQLConn {
  const useIAM = mysql.isAurora && mysql.authMode === "iam";
  const includeAWS = needMySQLAWSCreds.value;
  return {
    name: mysql.name.trim(),
    host: mysql.host.trim(),
    port: mysql.port || 3306,
    username: mysql.username.trim(),
    password: useIAM ? "" : mysql.password,
    database: mysql.database.trim() || undefined,
    tlsMode: mysql.tlsMode || (mysql.isAurora ? "aws-rds" : "preferred"),
    isAurora: mysql.isAurora || undefined,
    readerHost: mysql.isAurora && mysql.readerHost.trim() ? mysql.readerHost.trim() : undefined,
    readOnly: mysql.readOnly || undefined,
    authMode: useIAM ? "iam" : "password",
    region: includeAWS ? mysql.region.trim() || undefined : undefined,
    awsProfile: includeAWS && mysqlUseAWSProfile.value ? mysql.awsProfile : undefined,
    accessKeyID: includeAWS && !mysqlUseAWSProfile.value ? mysql.accessKeyID.trim() || undefined : undefined,
    secretAccessKey: includeAWS && !mysqlUseAWSProfile.value ? mysql.secretAccessKey.trim() || undefined : undefined,
    sessionToken: includeAWS && !mysqlUseAWSProfile.value ? mysql.sessionToken.trim() || undefined : undefined,
    sshEnabled: mysql.sshEnabled || undefined,
    sshHost: mysql.sshEnabled ? mysql.sshHost.trim() || undefined : undefined,
    sshPort: mysql.sshEnabled ? mysql.sshPort || 22 : undefined,
    sshUser: mysql.sshEnabled ? mysql.sshUser.trim() || undefined : undefined,
    sshPassword: mysql.sshEnabled ? mysql.sshPassword || undefined : undefined,
    sshPrivateKeyPath: mysql.sshEnabled ? mysql.sshPrivateKeyPath.trim() || undefined : undefined,
    sshPassphrase: mysql.sshEnabled ? mysql.sshPassphrase || undefined : undefined,
  };
}

async function discoverAuroraClusters() {
  if (discoveringClusters.value) return;
  discoverError.value = "";
  discoveredClusters.value = [];
  discoveringClusters.value = true;
  try {
    const list = (await MySQL.DiscoverAuroraClusters(mysqlPayload())) ?? [];
    discoveredClusters.value = list;
    if (list.length === 0) {
      discoverError.value = "当前区域未发现 Aurora MySQL 集群";
    }
  } catch (e) {
    discoverError.value = errMsg(e);
  } finally {
    discoveringClusters.value = false;
  }
}

function applyAuroraCluster(cl: AuroraCluster) {
  if (!mysql.name.trim()) mysql.name = cl.identifier;
  mysql.host = cl.endpoint;
  mysql.readerHost = cl.readerEndpoint ?? "";
  mysql.port = cl.port || 3306;
  if (cl.databaseName) mysql.database = cl.databaseName;
  if (cl.masterUsername && !mysql.username.trim()) mysql.username = cl.masterUsername;
  if (cl.iamAuthEnabled) mysql.authMode = "iam";
  mysql.tlsMode = "aws-rds";
  testStatus.value = null;
  toast(`已填入 Aurora 集群 ${cl.identifier}`);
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
  if (isAWSService.value && useAWSProfile.value && (loadingProfiles.value || !profileSelect.value?.reportValidity())) return;
  const name = (isRedis.value ? redis.name : isMySQL.value ? mysql.name : aws.name).trim();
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
  if (isMySQL.value) {
    if (!mysql.host.trim()) {
      formError.value = mysql.isAurora ? "请填写 Aurora Writer Endpoint" : "请填写主机地址";
      return;
    }
    if (!mysql.username.trim()) {
      formError.value = "请填写数据库用户名";
      return;
    }
    if (mysql.isAurora && mysql.authMode === "iam" && !mysqlUseAWSProfile.value && !mysql.region.trim()) {
      formError.value = "IAM 认证需要填写 AWS Region 或选择 AWS Profile";
      return;
    }
    if (mysql.sshEnabled && (!mysql.sshHost.trim() || !mysql.sshUser.trim())) {
      formError.value = "启用 SSH 隧道时需填写跳板机主机与 SSH 用户名";
      return;
    }
  }
  saving.value = true;
  try {
    if (isRedis.value) await ProfileSvc.SaveRedisConn({ ...redis });
    else if (isMySQL.value) await ProfileSvc.SaveMySQLConn(mysqlPayload());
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

async function remove(c: AWSConn | RedisConn | MySQLConn) {
  const ok = await confirm({ title: `删除连接 ${c.name}？`, confirmText: "删除", destructive: true });
  if (!ok) return;
  try {
    if (isRedis.value) await ProfileSvc.DeleteRedisConn(c.name);
    else if (isMySQL.value) await ProfileSvc.DeleteMySQLConn(c.name);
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
  if (isAWSService.value && useAWSProfile.value && (loadingProfiles.value || !profileSelect.value?.reportValidity())) return;
  testing.value = true;
  try {
    let summary: string;
    if (isRedis.value) {
      syncAddrs();
      const r = await Redis.TestConn({ ...redis });
      summary = `${r.mode} · ${r.dbSize} 个 Key (${r.elapsedMs}ms)`;
    } else if (isMySQL.value) {
      const r = await MySQL.TestConn(mysqlPayload());
      const engine = r.auroraVersion ? `Aurora ${r.auroraVersion} (MySQL ${r.version})` : `MySQL ${r.version}`;
      summary = `${engine} · ${r.databases} 个数据库 (${r.elapsedMs}ms)`;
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

function metaOf(c: AWSConn | RedisConn | MySQLConn): string {
  if ("addrs" in c) {
    const addrs = (c.addrs ?? []).join(", ");
    return c.cluster ? `cluster · ${addrs}` : addrs;
  }
  if ("host" in c) {
    return mysqlConnMeta(c);
  }
  const parts = [awsConnMeta(c)];
  if (isS3.value) parts.push(c.pathStyle ? "Path Style" : "Virtual Host");
  return parts.join(" · ");
}
</script>

<template>
  <AppModal v-model:open="connModal.open" :title="title" :width="620" :close-on-overlay="!saving" :close-on-esc="!saving">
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
          :model-value="isRedis ? redis.name : isMySQL ? mysql.name : aws.name"
          :placeholder="isMySQL ? 'mysql-local / aurora-prod' : 'localstack / minio / redis-local'"
          :disabled="saving"
          required
          autofocus
          @update:model-value="(v: string) => ((isRedis ? redis : isMySQL ? mysql : aws).name = v)"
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

      <template v-else-if="isMySQL">
        <AppField label="引擎类型">
          <AppSegmented
            :model-value="mysql.isAurora ? 'aurora' : 'standard'"
            :options="[
              { label: '标准 MySQL', value: 'standard' },
              { label: 'AWS Aurora', value: 'aurora' },
            ]"
            label="MySQL 引擎类型"
            :disabled="saving || testing"
            @update:model-value="onMySQLEngineChange"
          />
        </AppField>

        <template v-if="mysql.isAurora">
          <AppField label="认证方式">
            <AppSegmented
              :model-value="mysql.authMode"
              :options="[
                { label: '密码认证', value: 'password' },
                { label: 'AWS IAM 认证', value: 'iam' },
              ]"
              label="Aurora 认证方式"
              :disabled="saving || testing"
              @update:model-value="onMySQLAuthModeChange"
            />
          </AppField>

          <AppField v-if="mysql.authMode === 'password'" label="集群发现">
            <AppSwitch v-model="showAuroraDiscovery" label="使用 AWS 凭证自动发现 Aurora 集群" :disabled="saving || testing" />
          </AppField>

          <template v-if="needMySQLAWSCreds">
            <AppField label="AWS 凭证">
              <AppSegmented
                :model-value="mysqlUseAWSProfile ? 'profile' : 'manual'"
                :options="[
                  { label: '手动配置', value: 'manual' },
                  { label: 'AWS Profile', value: 'profile' },
                ]"
                label="AWS 凭证来源"
                :disabled="saving || testing"
                @update:model-value="(v: string) => { mysqlUseAWSProfile = v === 'profile'; testStatus = null; }"
              />
            </AppField>

            <template v-if="mysqlUseAWSProfile">
              <AppField v-slot="{ id, describedBy }" label="AWS Profile" required :hint="profileHint" :error="profileError">
                <select
                  :id="id"
                  v-model="mysql.awsProfile"
                  class="field mono"
                  :aria-describedby="describedBy"
                  :disabled="saving || testing || loadingProfiles"
                  required
                >
                  <option value="" disabled>选择 Profile</option>
                  <option v-if="mysql.awsProfile && !profileNames.includes(mysql.awsProfile)" :value="mysql.awsProfile">
                    {{ mysql.awsProfile }}{{ loadingProfiles || profileError ? '' : '（未找到）' }}
                  </option>
                  <option v-for="name in profileNames" :key="name" :value="name">{{ name }}</option>
                </select>
                <AppIconButton icon="refresh" label="刷新 AWS Profile" :disabled="saving || testing" :loading="loadingProfiles" @click="loadAWSProfiles" />
              </AppField>
              <AppField label="Region">
                <AppInput v-model="mysql.region" mono placeholder="留空使用 Profile 配置，如 us-east-1" :disabled="saving || testing" />
              </AppField>
            </template>

            <template v-else>
              <AppField label="Region" required>
                <AppInput v-model="mysql.region" mono placeholder="us-east-1" :disabled="saving || testing" />
              </AppField>
              <AppField label="Access Key">
                <AppInput v-model="mysql.accessKeyID" mono :disabled="saving || testing" />
              </AppField>
              <AppField label="Secret Key">
                <AppInput v-model="mysql.secretAccessKey" type="password" reveal mono :disabled="saving || testing" />
              </AppField>
              <AppField label="Session Token">
                <AppInput v-model="mysql.sessionToken" type="password" reveal mono placeholder="可选" :disabled="saving || testing" />
              </AppField>
            </template>

            <div class="aurora-discover">
              <div class="aurora-discover__bar">
                <AppButton
                  type="button"
                  size="sm"
                  icon="search"
                  :loading="discoveringClusters"
                  :disabled="saving || testing"
                  @click="discoverAuroraClusters"
                >
                  发现 Aurora 集群
                </AppButton>
                <span v-if="discoverError" class="aurora-discover__err">{{ discoverError }}</span>
              </div>
              <div v-if="discoveredClusters.length > 0" class="aurora-discover__list">
                <button
                  v-for="cl in discoveredClusters"
                  :key="cl.identifier"
                  type="button"
                  class="cluster-pick"
                  @click="applyAuroraCluster(cl)"
                >
                  <span class="cluster-pick__head">
                    <span class="cluster-pick__id mono">{{ cl.identifier }}</span>
                    <span class="badge badge--mono">{{ cl.engineVersion }}</span>
                    <span v-if="cl.iamAuthEnabled" class="badge badge--success">IAM</span>
                  </span>
                  <span class="cluster-pick__ep mono">{{ cl.endpoint }}</span>
                </button>
              </div>
            </div>
          </template>
        </template>

        <AppField :label="mysql.isAurora ? 'Writer Endpoint' : '主机地址'" required>
          <AppInput
            v-model="mysql.host"
            mono
            :placeholder="mysql.isAurora ? 'my-db.cluster-xxxx.us-east-1.rds.amazonaws.com' : '127.0.0.1'"
            :disabled="saving"
            required
          />
        </AppField>
        <AppField label="端口">
          <AppNumberInput v-model="mysql.port" :min="1" :max="65535" :disabled="saving" />
        </AppField>

        <AppField v-if="mysql.isAurora" label="Reader Endpoint">
          <AppInput
            v-model="mysql.readerHost"
            mono
            placeholder="可选，如 my-db.cluster-ro-xxxx.us-east-1.rds.amazonaws.com"
            :disabled="saving"
          />
        </AppField>

        <AppField label="用户名" required>
          <AppInput v-model="mysql.username" mono :placeholder="mysql.authMode === 'iam' ? 'iam_db_user' : 'root'" :disabled="saving" required />
        </AppField>

        <AppField v-if="!mysql.isAurora || mysql.authMode === 'password'" label="密码">
          <AppInput v-model="mysql.password" type="password" reveal placeholder="可选" :disabled="saving" />
        </AppField>

        <AppField label="默认数据库">
          <AppInput v-model="mysql.database" mono placeholder="可选，连接后也可随时切换" :disabled="saving" />
        </AppField>

        <AppField label="TLS / SSL">
          <AppSelect v-model="mysql.tlsMode" :options="MYSQL_TLS_OPTIONS" label="TLS 模式" :disabled="saving" />
        </AppField>

        <AppField label="只读保护">
          <AppSwitch v-model="mysql.readOnly" label="禁止写入与 DDL，存在 Reader Endpoint 时默认连只读节点" :disabled="saving" />
        </AppField>

        <AppField label="SSH 隧道">
          <AppSwitch v-model="mysql.sshEnabled" label="通过 SSH 跳板机连接内网 MySQL 或私有 VPC Aurora" :disabled="saving" />
        </AppField>

        <template v-if="mysql.sshEnabled">
          <AppField label="SSH 主机" required>
            <AppInput v-model="mysql.sshHost" mono placeholder="bastion.example.com" :disabled="saving" required />
          </AppField>
          <AppField label="SSH 端口">
            <AppNumberInput v-model="mysql.sshPort" :min="1" :max="65535" :disabled="saving" />
          </AppField>
          <AppField label="SSH 用户名" required>
            <AppInput v-model="mysql.sshUser" mono placeholder="ec2-user / ubuntu" :disabled="saving" required />
          </AppField>
          <AppField label="SSH 私钥路径">
            <AppInput v-model="mysql.sshPrivateKeyPath" mono placeholder="~/.ssh/id_ed25519（可选，支持 PEM）" :disabled="saving" />
          </AppField>
          <AppField v-if="mysql.sshPrivateKeyPath.trim()" label="私钥密码">
            <AppInput v-model="mysql.sshPassphrase" type="password" reveal placeholder="无加密可留空" :disabled="saving" />
          </AppField>
          <AppField label="SSH 密码">
            <AppInput v-model="mysql.sshPassword" type="password" reveal placeholder="使用密码认证时填写" :disabled="saving" />
          </AppField>
        </template>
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
        <AppButton class="conn-form__test" :loading="testing" :disabled="saving || (useAWSProfile && isAWSService && loadingProfiles)" @click="testConn">测试连接</AppButton>
        <AppButton :disabled="saving" @click="mode = 'list'">返回列表</AppButton>
        <AppButton type="submit" form="conn-modal-form" variant="primary" :loading="saving" :disabled="testing || (useAWSProfile && isAWSService && loadingProfiles)">保存</AppButton>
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

.aurora-discover {
  display: flex;
  flex-direction: column;
  gap: var(--s2);
  padding: var(--s3);
  border-radius: var(--r-md);
  border: 1px solid var(--border-subtle);
  background: var(--bg-subtle);
}

.aurora-discover__bar {
  display: flex;
  align-items: center;
  gap: var(--s3);
  flex-wrap: wrap;
}

.aurora-discover__err {
  font-size: var(--fs-xs);
  color: var(--danger);
}

.aurora-discover__list {
  display: flex;
  flex-direction: column;
  gap: var(--s1);
}

.cluster-pick {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: var(--s2) var(--s3);
  border-radius: var(--r-sm);
  border: 1px solid var(--border-subtle);
  background: var(--bg);
  text-align: left;
  transition: border-color var(--dur-fast) var(--ease), background-color var(--dur-fast) var(--ease);
}

.cluster-pick:hover {
  border-color: var(--accent);
  background: var(--bg-hover);
}

.cluster-pick__head {
  display: flex;
  align-items: center;
  gap: var(--s2);
}

.cluster-pick__id {
  font-size: var(--fs-sm);
  font-weight: 600;
  color: var(--text);
}

.cluster-pick__ep {
  font-size: var(--fs-xs);
  color: var(--text-3);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
