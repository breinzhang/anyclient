<script setup lang="ts">
import AppIcon from "./AppIcon.vue";
import type { IconName } from "./icons";

// One button, four visual weights. `danger` stays neutral on purpose: the
// palette allows a single accent, so destructive intent is carried by the
// confirmation dialog rather than a second colour.
withDefaults(
  defineProps<{
    variant?: "primary" | "secondary" | "ghost" | "danger";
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
  --_h: var(--control-h);
  --_px: var(--control-px);
  --_r: var(--r-md);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--s2);
  height: var(--_h);
  padding: 0 var(--_px);
  border-radius: var(--_r);
  font-size: 14px;
  font-weight: 500;
  line-height: 1;
  white-space: nowrap;
  color: var(--text);
  background: transparent;
  transition:
    background-color var(--dur-fast) var(--ease),
    color var(--dur-fast) var(--ease),
    opacity var(--dur-fast) var(--ease);
}

.btn:hover {
  background: var(--bg-hover);
}

.btn:active {
  background: var(--bg-active);
}

.btn:disabled {
  opacity: 0.36;
}

.btn--primary,
.btn--primary:hover,
.btn--primary:active {
  background: var(--accent);
  color: var(--accent-ink);
}

.btn--primary:hover {
  background: var(--accent-hover);
}

.btn--primary:active {
  background: var(--accent-active);
}

.btn--secondary {
  background: var(--bg-fill);
}

.btn--secondary:hover {
  background: var(--bg-active);
}

.btn--secondary:active {
  background: var(--bg-active);
  filter: brightness(0.94);
}

.btn--sm {
  --_h: var(--control-h-sm);
  --_px: var(--control-px-sm);
  --_r: var(--r-sm);
}

.btn--lg {
  --_h: var(--control-h-lg);
  --_px: var(--s6);
  --_r: var(--r-lg);
}

.btn__spinner {
  width: var(--s4);
  height: var(--s4);
  border-radius: 50%;
  border: 2px solid currentColor;
  border-right-color: transparent;
  animation: btn-spin 0.7s linear infinite;
}

@keyframes btn-spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
