<script setup lang="ts">
withDefaults(
  defineProps<{
    icon?: string;
    title: string;
    hint?: string;
    compact?: boolean;
  }>(),
  { icon: "📭", hint: "", compact: false }
);
</script>

<template>
  <div class="empty" :class="{ compact }">
    <div class="icon">{{ icon }}</div>
    <div class="title">{{ title }}</div>
    <div v-if="hint" class="hint">{{ hint }}</div>
    <div v-if="$slots.default" class="action">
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
  gap: 6px;
  padding: 48px 16px;
  color: var(--muted);
  user-select: none;
}
.empty.compact {
  padding: 20px 12px;
}
.icon {
  font-size: 34px;
  line-height: 1;
  opacity: 0.75;
}
.empty.compact .icon {
  font-size: 24px;
}
.title {
  font-size: 13px;
  color: var(--text);
}
.hint {
  font-size: 12px;
  color: var(--faint);
}
.action {
  margin-top: 6px;
}
</style>
