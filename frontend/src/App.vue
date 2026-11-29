<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import AppIcon from "./components/ui/AppIcon.vue";
import AppIconButton from "./components/ui/AppIconButton.vue";
import FeedbackHost from "./components/ui/FeedbackHost.vue";
import ConnectionModal from "./components/ConnectionModal.vue";
import DynamoDBView from "./components/DynamoDBView.vue";
import S3View from "./components/S3View.vue";
import RedisView from "./components/RedisView.vue";
import {
  activeDDBConn,
  activeRedisConn,
  activeS3Conn,
  refreshConns,
  sidebarOpen,
  toggleSidebar,
  type ServiceKey,
} from "./lib/state";
import { theme, toggleTheme } from "./lib/theme";
import type { IconName } from "./components/ui/icons";

type ViewKey = ServiceKey;

const SERVICES: ReadonlyArray<{ key: ViewKey; label: string; icon: IconName }> = [
  { key: "dynamodb", label: "DynamoDB", icon: "database" },
  { key: "s3", label: "S3", icon: "cloud" },
  { key: "redis", label: "Redis", icon: "bolt" },
];

const view = ref<ViewKey>("dynamodb");

const currentSidebarOpen = computed(() => sidebarOpen[view.value]);
const hasActiveConn = computed(() => {
  if (view.value === "s3") return !!activeS3Conn.value;
  if (view.value === "redis") return !!activeRedisConn.value;
  return !!activeDDBConn.value;
});

onMounted(refreshConns);
</script>

<template>
  <div class="app">
    <header class="topbar">
      <nav class="tabs" role="tablist" aria-label="服务">
        <button
          v-for="s in SERVICES"
          :key="s.key"
          type="button"
          role="tab"
          class="tabs__item"
          :class="{ 'is-active': view === s.key }"
          :aria-selected="view === s.key"
          @click="view = s.key"
        >
          <AppIcon :name="s.icon" />
          <span>{{ s.label }}</span>
        </button>
      </nav>
    </header>

    <main class="app__main">
      <DynamoDBView v-if="view === 'dynamodb'" />
      <S3View v-else-if="view === 's3'" />
      <RedisView v-else />
    </main>

    <footer class="statusbar" aria-label="状态栏">
      <AppIconButton
        icon="sidebar"
        :label="currentSidebarOpen ? '收起侧边栏' : '展开侧边栏'"
        size="sm"
        :disabled="!hasActiveConn"
        :aria-pressed="currentSidebarOpen"
        @click="toggleSidebar(view)"
      />
      <div class="statusbar__spacer" />
      <AppIconButton
        :icon="theme === 'dark' ? 'sun' : 'moon'"
        :label="theme === 'dark' ? '切换浅色外观' : '切换深色外观'"
        size="sm"
        @click="toggleTheme"
      />
    </footer>

    <ConnectionModal />
    <FeedbackHost />
  </div>
</template>
