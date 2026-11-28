<script setup lang="ts">
import { Icons, type IconName } from "./icons";

// Icon body is 18px, centred in a 24×24 transparent frame (design spec §3).
withDefaults(defineProps<{ name: IconName; size?: number }>(), { size: 18 });
</script>

<template>
  <span class="app-icon" aria-hidden="true">
    <component :is="Icons[name]" :size="size" />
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
