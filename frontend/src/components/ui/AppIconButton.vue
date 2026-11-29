<script setup lang="ts">
import AppIcon from "./AppIcon.vue";
import type { IconName } from "./icons";

// Square icon-only button. Every use must pass a `label` — it becomes the
// tooltip and the accessible name, since the icon alone is not a name.
withDefaults(
  defineProps<{
    icon: IconName;
    label: string;
    size?: "sm" | "md";
    disabled?: boolean;
    loading?: boolean;
    active?: boolean;
  }>(),
  { size: "md" }
);
</script>

<template>
  <button
    class="icon-btn"
    :class="[`icon-btn--${size}`, { 'is-active': active }]"
    type="button"
    :disabled="disabled"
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
  --_h: var(--control-h);
  width: var(--_h);
  height: var(--_h);
  display: inline-grid;
  place-items: center;
  flex: none;
  border-radius: var(--r-md);
  color: var(--text-2);
  transition:
    background-color var(--dur-fast) var(--ease),
    color var(--dur-fast) var(--ease),
    opacity var(--dur-fast) var(--ease);
}

.icon-btn:hover {
  background: var(--bg-hover);
  color: var(--text);
}

.icon-btn:active {
  background: var(--bg-active);
}

.icon-btn.is-active {
  color: var(--text);
  background: var(--bg-active);
}

.icon-btn:disabled {
  opacity: 0.36;
}

.icon-btn--sm {
  --_h: var(--control-h-sm);
  border-radius: var(--r-sm);
}

.icon-btn__spinner {
  width: var(--s4);
  height: var(--s4);
  border-radius: 50%;
  border: 2px solid currentColor;
  border-right-color: transparent;
  animation: icon-btn-spin 0.7s linear infinite;
}

@keyframes icon-btn-spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
