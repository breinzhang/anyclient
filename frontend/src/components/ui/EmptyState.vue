<script setup lang="ts">
import AppIcon from "./AppIcon.vue";
import type { IconName } from "./icons";

// A quiet statement of an empty list. One line of state, optional action —
// never a second line explaining the interface.
withDefaults(defineProps<{ icon?: IconName; title: string; compact?: boolean }>(), { compact: false });
</script>

<template>
  <div class="empty" :class="{ 'empty--compact': compact }">
    <AppIcon v-if="icon" :name="icon" class="empty__icon" />
    <p class="empty__title">{{ title }}</p>
    <div v-if="$slots.default" class="empty__action">
      <slot />
    </div>
  </div>
</template>

<style scoped>
.empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--s4);
  padding: var(--s12) var(--s6);
  text-align: center;
}

.empty--compact {
  gap: var(--s3);
  padding: var(--s10) var(--s3);
}

.empty__icon {
  color: var(--text-2);
}

.empty__title {
  font: var(--text-lead);
  color: var(--text-2);
}

.empty--compact .empty__title {
  font: var(--text-body);
}

.empty__action {
  padding-top: var(--s2);
}
</style>
