<script setup lang="ts">
import AppIcon from "./AppIcon.vue";
import type { IconName } from "./icons";

withDefaults(
  defineProps<{
    icon?: IconName;
    title: string;
    description?: string;
    compact?: boolean;
  }>(),
  { compact: false }
);
</script>

<template>
  <div class="empty" :class="{ 'empty--compact': compact }">
    <span v-if="icon" class="empty__badge" aria-hidden="true">
      <AppIcon :name="icon" :size="compact ? 18 : 22" />
    </span>
    <p class="empty__title">{{ title }}</p>
    <p v-if="description" class="empty__desc">{{ description }}</p>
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
  gap: var(--s2);
  padding: var(--s10) var(--s6);
  text-align: center;
  max-inline-size: 360px;
}

.empty--compact {
  gap: var(--s2);
  padding: var(--s8) var(--s3);
}

.empty__badge {
  display: inline-grid;
  place-items: center;
  width: 44px;
  height: 44px;
  margin-block-end: var(--s1);
  border-radius: var(--r-lg);
  border: 1px solid var(--border-subtle);
  background: var(--bg-subtle);
  color: var(--text-2);
}

.empty--compact .empty__badge {
  width: 36px;
  height: 36px;
  border-radius: var(--r-md);
}

.empty__title {
  font-size: var(--fs-md);
  font-weight: 600;
  color: var(--text);
  text-wrap: balance;
}

.empty--compact .empty__title {
  font-size: var(--fs-sm);
}

.empty__desc {
  font-size: var(--fs-sm);
  color: var(--text-2);
  text-wrap: pretty;
}

.empty__action {
  padding-top: var(--s2);
}
</style>
