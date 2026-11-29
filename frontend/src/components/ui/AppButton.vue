<script setup lang="ts">
import AppIcon from "./AppIcon.vue";
import type { IconName } from "./icons";

withDefaults(
  defineProps<{
    variant?: "primary" | "secondary" | "ghost" | "danger" | "danger-solid";
    size?: "sm" | "md" | "lg";
    icon?: IconName;
    loading?: boolean;
    disabled?: boolean;
    type?: "button" | "submit";
  }>(),
  { variant: "secondary", size: "md", type: "button" }
);
</script>

<template>
  <button
    class="btn"
    :class="[`btn--${variant}`, `btn--${size}`]"
    :type="type"
    :disabled="disabled || loading"
    :aria-busy="loading || undefined"
  >
    <span v-if="loading" class="btn__spinner" aria-hidden="true" />
    <AppIcon v-else-if="icon" :name="icon" />
    <span v-if="$slots.default" class="btn__label"><slot /></span>
  </button>
</template>

<style scoped>
.btn {
  --_min-h: var(--control-h);
  --_px: var(--control-px);
  --_r: var(--r-md);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-block-size: var(--_min-h);
  padding: 0.25rem var(--_px);
  border-radius: var(--_r);
  border: 1px solid transparent;
  font-size: var(--fs-sm);
  font-weight: 500;
  line-height: 1.2;
  white-space: nowrap;
  color: var(--text);
  background: transparent;
  transition:
    background-color var(--dur-fast) var(--ease),
    border-color var(--dur-fast) var(--ease),
    color var(--dur-fast) var(--ease),
    scale var(--dur-fast) var(--ease),
    opacity var(--dur-fast) var(--ease);
}

.btn:hover:not(:disabled) {
  background: var(--bg-hover);
}

.btn:active:not(:disabled) {
  background: var(--bg-active);
}

@media (prefers-reduced-motion: no-preference) {
  .btn:active:not(:disabled) {
    scale: 0.98;
  }
}

.btn:disabled {
  opacity: 0.42;
}

.btn--primary {
  background: var(--accent);
  color: var(--accent-ink);
}

.btn--primary:hover:not(:disabled) {
  background: var(--accent-hover);
}

.btn--primary:active:not(:disabled) {
  background: var(--accent-active);
}

.btn--secondary {
  background: var(--bg-field);
  border-color: var(--border);
  box-shadow: var(--shadow-sm);
}

.btn--secondary:hover:not(:disabled) {
  background: var(--bg-subtle);
  border-color: var(--border-control);
}

.btn--secondary:active:not(:disabled) {
  background: var(--bg-fill);
}

.btn--danger {
  color: var(--danger);
  background: var(--danger-soft);
  border-color: color-mix(in oklab, var(--danger) 28%, transparent);
}

.btn--danger:hover:not(:disabled) {
  background: color-mix(in oklab, var(--danger) 18%, transparent);
  border-color: color-mix(in oklab, var(--danger) 45%, transparent);
}

.btn--danger-solid {
  background: var(--danger);
  color: var(--danger-ink);
}

.btn--danger-solid:hover:not(:disabled) {
  background: var(--danger-hover);
}

.btn--sm {
  --_min-h: var(--control-h-sm);
  --_px: var(--control-px-sm);
  --_r: var(--r-sm);
}

.btn--lg {
  --_min-h: var(--control-h-lg);
  --_px: var(--s4);
  --_r: var(--r-md);
}

.btn__spinner {
  width: 14px;
  height: 14px;
  border-radius: 50%;
  border: 2px solid currentColor;
  border-right-color: transparent;
  animation: btn-spin 0.7s linear infinite;
}

@media (prefers-reduced-motion: reduce) {
  .btn__spinner {
    animation-duration: 3.5s;
  }
}

@keyframes btn-spin {
  to {
    rotate: 360deg;
  }
}

@media (forced-colors: active) {
  .btn {
    border-color: ButtonBorder;
  }
}
</style>
