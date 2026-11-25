<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import {
  NButton,
  NConfigProvider,
  NDialogProvider,
  NLayout,
  NLayoutContent,
  NLayoutHeader,
  NLayoutSider,
  NMenu,
  NMessageProvider,
  darkTheme,
  type GlobalThemeOverrides,
} from "naive-ui";
import DynamoDBView from "./components/DynamoDBView.vue";
import S3View from "./components/S3View.vue";
import RedisView from "./components/RedisView.vue";
import { refreshConns } from "./lib/state";

type ViewKey = "ddb" | "s3" | "redis";
const currentView = ref<ViewKey>("ddb");

const menuOptions = [
  { label: "DynamoDB", key: "ddb" },
  { label: "S3", key: "s3" },
  { label: "Redis", key: "redis" },
];

type Theme = "dark" | "light";
const theme = ref<Theme>(
  (localStorage.getItem("localdevtool-theme") as Theme ?? localStorage.getItem("awstool-theme")) as Theme || "dark"
);

watch(
  theme,
  (t) => {
    document.documentElement.classList.toggle("dark", t === "dark");
    localStorage.setItem("localdevtool-theme", t);
  },
  { immediate: true }
);

const naiveTheme = computed(() => (theme.value === "dark" ? darkTheme : null));
const themeOverrides: GlobalThemeOverrides = {
  common: {
    primaryColor: "#4f8ef7",
    primaryColorHover: "#69a1f8",
    primaryColorPressed: "#3d7ae4",
    primaryColorSuppl: "#4f8ef7",
    borderRadius: "6px",
    borderRadiusSmall: "4px",
  },
  Button: {
    // quieter secondary buttons in both themes
    fontWeight: "400",
  },
};

function toggleTheme() {
  theme.value = theme.value === "dark" ? "light" : "dark";
}

onMounted(refreshConns);
</script>

<template>
  <NConfigProvider :theme="naiveTheme" :theme-overrides="themeOverrides">
    <NMessageProvider placement="top">
      <NDialogProvider>
        <NLayout style="height: 100vh; background: var(--bg)">
          <NLayoutHeader bordered style="height: 44px; display: flex; align-items: center; padding: 0 16px; gap: 10px; background: var(--bg-header)">
            <img src="/favicon.svg" alt="" style="width: 22px; height: 22px; border-radius: 6px" />
            <strong>LocalDevTool</strong>
            <div style="flex: 1" />
            <NButton quaternary circle size="small" :title="theme === 'dark' ? '切换到浅色模式' : '切换到深色模式'" @click="toggleTheme">
              {{ theme === "dark" ? "☀️" : "🌙" }}
            </NButton>
          </NLayoutHeader>
          <NLayout has-sider style="height: calc(100vh - 44px); background: var(--bg)">
            <NLayoutSider bordered :width="180" content-style="padding: 8px" style="background: var(--bg-sider)">
              <NMenu
                :value="currentView"
                :options="menuOptions"
                :collapsed-width="0"
                @update:value="(k: string) => (currentView = k as ViewKey)"
              />
            </NLayoutSider>
            <NLayoutContent content-style="padding: 16px; height: 100%; overflow: auto; background: var(--bg)">
              <div style="height: 100%">
                <DynamoDBView v-if="currentView === 'ddb'" />
                <S3View v-else-if="currentView === 's3'" />
                <RedisView v-else />
              </div>
            </NLayoutContent>
          </NLayout>
        </NLayout>
      </NDialogProvider>
    </NMessageProvider>
  </NConfigProvider>
</template>
