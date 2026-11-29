<script setup lang="ts">
import AppIcon from "./AppIcon.vue";
import type { IconName } from "./icons";

withDefaults(
  defineProps<{
    icon: IconName;
    label: string;
    size?: "sm" | "md";
    variant?: "default" | "danger";
    disabled?: boolean;
    loading?: boolean;
    active?: boolean;
  }>(),
  { size: "md", variant: "default" }
);
</script>

<template>
  <button
    class="icon-btn"
    :class="[`icon-btn--${size}`, `icon-btn--${variant}`, { 'is-active': active }]"
    type="button"
    :disabled="disabled || loading"
    :aria-label="label"
    :title="label"
    :aria-busy="loading || undefined"
  >
    <span v-if="loading" class="icon-btn__spinner" aria-hidden="true" />
    <AppIcon v-else :name="icon" />
  </button>
</template>

<style scoped>
.icon-btn {
  --_size: var(--control-h);
  min-inline-size: var(--_size);
  min-block-size: var(--_size);
  display: inline-grid;
  place-items: center;
  flex: none;
  border-radius: var(--r-md);
  color: var(--text-2);
  transition:
    background-color var(--dur-fast) var(--ease),
    color var(--dur-fast) var(--ease),
    scale var(--dur-fast) var(--ease),
    opacity var(--dur-fast) var(--ease);
}

.icon-btn:hover:not(:disabled) {
  background: var(--bg-hover);
  color: var(--text);
}

.icon-btn--danger:hover:not(:disabled) {
  background: var(--danger-soft);
  color: var(--danger);
}

.icon-btn:active:not(:disabled) {
  background: var(--bg-active);
}

@media (prefers-reduced-motion: no-preference) {
  .icon-btn:active:not(:disabled) {
    scale: 0.94;
  }
}

.icon-btn.is-active {
  color: var(--accent);
  background: var(--accent-soft);
}

.icon-btn:disabled {
  opacity: 0.38;
}

.icon-btn--sm {
  --_size: var(--control-h-sm);
  border-radius: var(--r-sm);
}

.icon-btn__spinner {
  width: 14px;
  height: 14px;
  border-radius: 50%;
  border: 2px solid currentColor;
  border-right-color: transparent;
  animation: icon-btn-spin 0.7s linear infinite;
}

@media (prefers-reduced-motion: reduce) {
  .icon-btn__spinner {
    animation-duration: 3.5s;
  }
}

@keyframes icon-btn-spin {
  to {
    rotate: 360deg;
  }
}
</style>
