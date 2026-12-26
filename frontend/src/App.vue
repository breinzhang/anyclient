<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import AppIcon from "./components/ui/AppIcon.vue";
import AppIconButton from "./components/ui/AppIconButton.vue";
import FeedbackHost from "./components/ui/FeedbackHost.vue";
import ConnectionModal from "./components/ConnectionModal.vue";
import DynamoDBView from "./components/DynamoDBView.vue";
import S3View from "./components/S3View.vue";
import RedisView from "./components/RedisView.vue";
import MySQLView from "./components/MySQLView.vue";
import {
  activeDDBConn,
  activeMySQLConn,
  activeRedisConn,
  activeS3Conn,
  awsConnMeta,
  mysqlConnMeta,
  openConnModal,
  refreshConns,
  sidebarOpen,
  toggleSidebar,
  type ServiceKey,
} from "./lib/state";
import { resolvedTheme, themePreference, toggleTheme } from "./lib/theme";
import type { IconName } from "./components/ui/icons";

type ViewKey = ServiceKey;

const SERVICES: ReadonlyArray<{ key: ViewKey; label: string; icon: IconName }> = [
  { key: "dynamodb", label: "DynamoDB", icon: "database" },
  { key: "s3", label: "S3", icon: "cloud" },
  { key: "redis", label: "Redis", icon: "bolt" },
  { key: "mysql", label: "MySQL", icon: "server" },
];

const view = ref<ViewKey>("dynamodb");
const tabRefs = ref<HTMLButtonElement[]>([]);

const currentSidebarOpen = computed(() => sidebarOpen[view.value]);
const activeConn = computed(() => {
  if (view.value === "s3") return activeS3Conn.value;
  if (view.value === "redis") return activeRedisConn.value;
  if (view.value === "mysql") return activeMySQLConn.value;
  return activeDDBConn.value;
});
const hasActiveConn = computed(() => !!activeConn.value);

const connEndpointMeta = computed(() => {
  const c = activeConn.value;
  if (!c) return "未配置连接";
  if ("addrs" in c) {
    const addrs = (c.addrs ?? []).join(", ");
    return c.cluster ? `Cluster · ${addrs}` : addrs;
  }
  if ("host" in c) {
    return mysqlConnMeta(c);
  }
  return awsConnMeta(c);
});

const themeLabel = computed(() => {
  if (themePreference.value === "system") {
    return `跟随系统 (${resolvedTheme.value === "dark" ? "深色" : "浅色"})`;
  }
  return themePreference.value === "dark" ? "深色" : "浅色";
});

const themeToggleTitle = computed(() =>
  resolvedTheme.value === "dark" ? "切换浅色外观" : "切换深色外观"
);

const isMac = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);
const shortcutMod = isMac ? "⌘" : "Ctrl+";

function selectService(key: ViewKey) {
  view.value = key;
}

function onTabKeydown(e: KeyboardEvent, idx: number) {
  let nextIdx = -1;
  if (e.key === "ArrowRight") nextIdx = (idx + 1) % SERVICES.length;
  else if (e.key === "ArrowLeft") nextIdx = (idx - 1 + SERVICES.length) % SERVICES.length;
  else if (e.key === "Home") nextIdx = 0;
  else if (e.key === "End") nextIdx = SERVICES.length - 1;
  if (nextIdx >= 0) {
    e.preventDefault();
    view.value = SERVICES[nextIdx].key;
    tabRefs.value[nextIdx]?.focus();
  }
}

function onGlobalKeydown(e: KeyboardEvent) {
  if ((e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "b") {
    const target = e.target as HTMLElement | null;
    if (target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable)) {
      return;
    }
    if (hasActiveConn.value) {
      e.preventDefault();
      toggleSidebar(view.value);
    }
  }
}

watch(
  view,
  (v) => {
    const svc = SERVICES.find((s) => s.key === v)?.label ?? "anyclient";
    document.title = `${svc} · anyclient`;
  },
  { immediate: true }
);

onMounted(() => {
  void refreshConns();
  window.addEventListener("keydown", onGlobalKeydown);
});

onUnmounted(() => {
  window.removeEventListener("keydown", onGlobalKeydown);
});
</script>

<template>
  <div class="app">
    <header class="topbar">
      <AppIconButton
        icon="sidebar"
        :label="`${currentSidebarOpen ? '收起侧边栏' : '展开侧边栏'} (${shortcutMod}B)`"
        size="sm"
        :disabled="!hasActiveConn"
        :active="hasActiveConn && currentSidebarOpen"
        :aria-pressed="currentSidebarOpen"
        @click="toggleSidebar(view)"
      />

      <div class="topbar__brand">
        <span class="topbar__logo" aria-hidden="true">
          <AppIcon name="database" :size="13" />
        </span>
        <span>anyclient</span>
      </div>

      <nav class="tabs" aria-label="服务">
        <div
          class="tabs__list"
          role="tablist"
          v-bind="({ focusgroup: 'tablist nomemory' } as Record<string, string>)"
        >
          <button
            v-for="(s, idx) in SERVICES"
            :key="s.key"
            ref="tabRefs"
            type="button"
            role="tab"
            class="tabs__item"
            :aria-selected="view === s.key"
            :tabindex="view === s.key ? 0 : -1"
            @click="selectService(s.key)"
            @keydown="onTabKeydown($event, idx)"
          >
            <AppIcon :name="s.icon" :size="15" />
            <span>{{ s.label }}</span>
          </button>
        </div>
      </nav>
    </header>

    <div class="app__body">
      <DynamoDBView v-if="view === 'dynamodb'" />
      <S3View v-else-if="view === 's3'" />
      <RedisView v-else-if="view === 'redis'" />
      <MySQLView v-else />
    </div>

    <footer class="statusbar" aria-label="状态栏">
      <div class="statusbar__item">
        <span class="status-dot" :class="{ 'is-online': hasActiveConn }" />
        <span v-if="activeConn" class="t-medium">{{ activeConn.name }}</span>
        <span class="statusbar__meta mono">{{ connEndpointMeta }}</span>
      </div>

      <button
        type="button"
        class="statusbar__link"
        @click="openConnModal(view)"
      >
        <AppIcon name="link" :size="13" />
        <span>管理连接</span>
      </button>

      <div class="statusbar__spacer" />

      <span class="statusbar__item">
        <span class="kbd">{{ shortcutMod }}B</span>
        <span>侧边栏</span>
      </span>

      <button
        type="button"
        class="statusbar__icon-btn"
        :aria-label="themeToggleTitle"
        :title="`${themeToggleTitle}（当前：${themeLabel}）`"
        @click="toggleTheme"
      >
        <AppIcon :name="resolvedTheme === 'dark' ? 'sun' : 'moon'" :size="14" />
      </button>
    </footer>

    <ConnectionModal />
    <FeedbackHost />
  </div>
</template>
