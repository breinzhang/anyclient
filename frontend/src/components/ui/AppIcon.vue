<script setup lang="ts">
import { Icons, type IconName } from "./icons";

withDefaults(defineProps<{ name: IconName; size?: number }>(), { size: 16 });
</script>

<template>
  <span class="app-icon" aria-hidden="true">
    <component :is="Icons[name]" :size="size" :stroke-width="1.65" />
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
