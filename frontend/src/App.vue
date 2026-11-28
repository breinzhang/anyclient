<script setup lang="ts">
import { onMounted, ref } from "vue";
import AppIcon from "./components/ui/AppIcon.vue";
import AppIconButton from "./components/ui/AppIconButton.vue";
import AppMenu from "./components/ui/AppMenu.vue";
import FeedbackHost from "./components/ui/FeedbackHost.vue";
import ConnectionModal from "./components/ConnectionModal.vue";
import DynamoDBView from "./components/DynamoDBView.vue";
import S3View from "./components/S3View.vue";
import RedisView from "./components/RedisView.vue";
import { useAnchoredMenu, type MenuItem } from "./lib/menu";
import { refreshConns, openConnModal, type ServiceKey } from "./lib/state";
import { setTheme, theme } from "./lib/theme";
import type { IconName } from "./components/ui/icons";

type ViewKey = ServiceKey;

const SERVICES: ReadonlyArray<{ key: ViewKey; label: string; icon: IconName }> = [
  { key: "dynamodb", label: "DynamoDB", icon: "database" },
  { key: "s3", label: "S3", icon: "bucket" },
  { key: "redis", label: "Redis", icon: "bolt" },
];

const view = ref<ViewKey>("dynamodb");

// App menu (bottom of the rail): appearance and connections are settings that
// matter rarely, so they live one level down instead of on the surface.
const appMenu = useAnchoredMenu();
const appItems = (): MenuItem[] => [
  {
    label: "外观",
    checked: false,
    children: [
      { label: "浅色", checked: theme.value === "light", onSelect: () => setTheme("light") },
      { label: "深色", checked: theme.value === "dark", onSelect: () => setTheme("dark") },
    ],
  },
  {
    label: "连接",
    checked: false,
    children: SERVICES.map((s) => ({
      label: s.label,
      onSelect: () => openConnModal(s.key),
    })),
  },
];

onMounted(refreshConns);
</script>

<template>
  <div class="app">
    <nav class="rail" aria-label="服务">
      <ul class="rail__nav">
        <li v-for="s in SERVICES" :key="s.key">
          <button
            type="button"
            class="rail__item"
            :class="{ 'is-active': view === s.key }"
            :aria-current="view === s.key ? 'page' : undefined"
            @click="view = s.key"
          >
            <AppIcon :name="s.icon" />
            <span>{{ s.label }}</span>
          </button>
        </li>
      </ul>
      <div class="rail__foot">
        <AppIconButton icon="more" label="更多" @click="appMenu.toggle($event)" />
      </div>
    </nav>

    <main class="app__main">
      <DynamoDBView v-if="view === 'dynamodb'" />
      <S3View v-else-if="view === 's3'" />
      <RedisView v-else />
    </main>

    <AppMenu
      v-model:open="appMenu.open.value"
      :anchor="appMenu.anchor.value"
      :items="appItems()"
    />
    <ConnectionModal />
    <FeedbackHost />
  </div>
</template>
