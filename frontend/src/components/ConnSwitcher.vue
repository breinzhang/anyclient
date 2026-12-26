<script setup lang="ts">
import { computed } from "vue";
import AppIcon from "./ui/AppIcon.vue";
import AppMenu from "./ui/AppMenu.vue";
import { useAnchoredMenu, type MenuItem } from "../lib/menu";
import { toast } from "../lib/feedback";
import {
  activeDDBConn,
  activeMySQLConn,
  activeRedisConn,
  activeS3Conn,
  activateConn,
  ddbConns,
  errMsg,
  mysqlConns,
  openConnModal,
  redisConns,
  s3Conns,
  type ServiceKey,
} from "../lib/state";
import * as DDB from "../../bindings/github.com/brein/awstool/internal/ddb/service";
import * as S3 from "../../bindings/github.com/brein/awstool/internal/s3svc/service";
import * as Redis from "../../bindings/github.com/brein/awstool/internal/redissvc/service";
import * as MySQL from "../../bindings/github.com/brein/awstool/internal/mysqlsvc/service";
import type { AWSConn, MySQLConn, RedisConn } from "../../bindings/github.com/brein/awstool/internal/profile/models";

const props = defineProps<{
  service: ServiceKey;
  summary?: string;
}>();

const conns = computed(() =>
  props.service === "s3"
    ? s3Conns.value
    : props.service === "redis"
      ? redisConns.value
      : props.service === "mysql"
        ? mysqlConns.value
        : ddbConns.value
);
const active = computed(() =>
  props.service === "s3"
    ? activeS3Conn.value
    : props.service === "redis"
      ? activeRedisConn.value
      : props.service === "mysql"
        ? activeMySQLConn.value
        : activeDDBConn.value
);

const { open, anchor, toggle } = useAnchoredMenu();

async function testConn() {
  const c = active.value;
  if (!c) return;
  try {
    let summary: string;
    let elapsedMs: number;
    if (props.service === "s3") {
      const r = await S3.TestConn(c as AWSConn);
      summary = `${r.buckets} 个 Bucket`;
      elapsedMs = r.elapsedMs;
    } else if (props.service === "redis") {
      const r = await Redis.TestConn(c as RedisConn);
      summary = `${r.mode} · ${r.dbSize} 个 Key`;
      elapsedMs = r.elapsedMs;
    } else if (props.service === "mysql") {
      const r = await MySQL.TestConn(c as MySQLConn);
      const engine = r.auroraVersion ? `Aurora ${r.auroraVersion}` : `MySQL ${r.version}`;
      summary = `${engine} · ${r.databases} 个数据库`;
      elapsedMs = r.elapsedMs;
    } else {
      const r = await DDB.TestConn(c as AWSConn);
      summary = `${r.tables} 张表`;
      elapsedMs = r.elapsedMs;
    }
    toast(`连接正常 · ${summary} · ${elapsedMs}ms`);
  } catch (e) {
    toast(`连接失败：${errMsg(e)}`, "error");
  }
}

const items = computed<MenuItem[]>(() => [
  ...(props.summary ? [{ id: "__summary", label: props.summary, info: true }] : []),
  ...conns.value.map((c) => ({
    label: c.name,
    checked: c.name === active.value?.name,
    onSelect: () => void activateConn(props.service, c.name),
  })),
  {
    label: "测试当前连接",
    icon: "link",
    disabled: !active.value,
    separator: conns.value.length > 0,
    onSelect: () => void testConn(),
  },
  { label: "管理连接…", icon: "more", onSelect: () => openConnModal(props.service) },
]);
</script>

<template>
  <button
    class="conn-switch"
    type="button"
    :class="{ 'is-empty': !active }"
    aria-haspopup="menu"
    :aria-expanded="open"
    @click="toggle($event)"
  >
    <span class="status-dot" :class="{ 'is-online': !!active }" />
    <span class="conn-switch__name">{{ active?.name ?? "选择连接" }}</span>
    <AppIcon name="chevronDown" :size="14" class="conn-switch__chevron" />
  </button>
  <AppMenu v-model:open="open" :anchor="anchor" :items="items" />
</template>

<style scoped>
.conn-switch {
  display: flex;
  align-items: center;
  gap: var(--s2);
  flex: 1;
  min-width: 0;
  min-block-size: var(--control-h);
  padding: 0 var(--s2);
  border-radius: var(--r-md);
  border: 1px solid var(--border-subtle);
  background: var(--bg);
  color: var(--text);
  font-size: var(--fs-sm);
  font-weight: 500;
  text-align: left;
  box-shadow: var(--shadow-sm);
  transition:
    border-color var(--dur-fast) var(--ease),
    background-color var(--dur-fast) var(--ease);
}

.conn-switch:hover {
  border-color: var(--border);
  background: var(--bg-field);
}

.conn-switch.is-empty {
  color: var(--text-2);
  font-weight: 400;
}

.conn-switch__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.conn-switch__chevron {
  color: var(--text-3);
}
</style>
