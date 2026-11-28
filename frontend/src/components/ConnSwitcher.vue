<script setup lang="ts">
import { computed } from "vue";
import AppIcon from "./ui/AppIcon.vue";
import AppMenu from "./ui/AppMenu.vue";
import { useAnchoredMenu, type MenuItem } from "../lib/menu";
import { toast } from "../lib/feedback";
import {
  activeDDBConn,
  activeRedisConn,
  activeS3Conn,
  activateConn,
  ddbConns,
  errMsg,
  openConnModal,
  redisConns,
  s3Conns,
  type ServiceKey,
} from "../lib/state";
import * as DDB from "../../bindings/github.com/brein/awstool/internal/ddb/service";
import * as S3 from "../../bindings/github.com/brein/awstool/internal/s3svc/service";
import * as Redis from "../../bindings/github.com/brein/awstool/internal/redissvc/service";
import type { AWSConn, RedisConn } from "../../bindings/github.com/brein/awstool/internal/profile/models";

// Connection picker at the top of a view's list column. The active connection
// is the button's own label, so no "current" badge is needed anywhere else.
const props = defineProps<{
  service: ServiceKey;
  /** One line of server facts (version, memory…) shown at the top of the menu. */
  summary?: string;
}>();

const conns = computed(() =>
  props.service === "s3" ? s3Conns.value : props.service === "redis" ? redisConns.value : ddbConns.value
);
const active = computed(() =>
  props.service === "s3"
    ? activeS3Conn.value
    : props.service === "redis"
      ? activeRedisConn.value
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
    label: "测试连接",
    icon: "link",
    disabled: !active.value,
    separator: conns.value.length > 0,
    onSelect: () => void testConn(),
  },
  { label: "管理连接…", icon: "more", onSelect: () => openConnModal(props.service) },
]);
</script>

<template>
  <button class="conn-switch" type="button" :class="{ 'is-empty': !active }" @click="toggle($event)">
    <span class="conn-switch__name">{{ active?.name ?? "选择连接" }}</span>
    <AppIcon name="chevronDown" :size="16" class="conn-switch__chevron" />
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
  height: var(--control-h);
  padding: 0 var(--s3);
  border-radius: var(--r-md);
  color: var(--text);
  font-size: 14px;
  font-weight: 500;
  text-align: left;
  transition: background-color var(--dur-fast) var(--ease);
}

.conn-switch:hover {
  background: var(--bg-hover);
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
  color: var(--text-2);
}
</style>
