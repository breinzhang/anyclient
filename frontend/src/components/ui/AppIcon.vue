<script setup lang="ts">
import { Icons, type IconName } from "./icons";

// Icon body is strictly 18px with 1.5px stroke, centred in a 24×24 transparent frame (design spec §3).
defineProps<{ name: IconName }>();
</script>

<template>
  <span class="app-icon" aria-hidden="true">
    <component :is="Icons[name]" :size="18" :stroke-width="1.5" />
  </span>
</template>

<style scoped>
.app-icon {
  width: var(--icon-frame);
  height: var(--icon-frame);
  display: inline-grid;
  place-items: center;
  flex: none;
  color: currentColor;
  line-height: 0;
}

.app-icon :deep(svg) {
  display: block;
}
</style>
