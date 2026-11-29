<script setup lang="ts">
import { ref, watchEffect } from "vue";

const props = withDefaults(
  defineProps<{
    modelValue: boolean;
    indeterminate?: boolean;
    disabled?: boolean;
    label?: string;
  }>(),
  { label: "选择" }
);

const emit = defineEmits<{ (e: "update:modelValue", v: boolean): void }>();

const inputEl = ref<HTMLInputElement | null>(null);

watchEffect(() => {
  if (inputEl.value) {
    inputEl.value.indeterminate = !!props.indeterminate;
  }
});

function toggle() {
  if (!props.disabled) emit("update:modelValue", !props.modelValue);
}
</script>

<template>
  <span class="checkbox-hit">
    <input
      ref="inputEl"
      type="checkbox"
      class="checkbox"
      :checked="modelValue"
      :disabled="disabled"
      :aria-label="label"
      @change="toggle"
    />
  </span>
</template>

<style scoped>
.checkbox-hit {
  display: inline-grid;
  place-items: center;
  min-inline-size: 24px;
  min-block-size: 24px;
}

.checkbox {
  --_icon-check: url("data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='black' stroke-width='3.2' stroke-linecap='round' stroke-linejoin='round'><polyline points='20 6 9 17 4 12'/></svg>");
  --_icon-dash: url("data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='black' stroke-width='3.5' stroke-linecap='round'><line x1='5' y1='12' x2='19' y2='12'/></svg>");

  appearance: none;
  -webkit-appearance: none;
  display: inline-grid;
  place-content: center;
  inline-size: 1rem;
  block-size: 1rem;
  flex: none;
  margin: 0;
  border: 1.5px solid var(--border-control);
  border-radius: var(--r-xs);
  background: var(--bg-field);
  cursor: pointer;
  transition:
    background-color var(--dur-fast) var(--ease),
    border-color var(--dur-fast) var(--ease);
}

.checkbox:hover:not(:disabled) {
  border-color: var(--accent);
}

.checkbox:checked,
.checkbox:indeterminate {
  background: var(--accent);
  border-color: var(--accent);
}

.checkbox:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.checkbox::before {
  content: "";
  inline-size: 0.75rem;
  block-size: 0.75rem;
  background-color: var(--accent-ink);
  mask: var(--_checkbox-icon, none) no-repeat center / contain;
  scale: 0;
}

@media (prefers-reduced-motion: no-preference) {
  .checkbox::before {
    transition: scale var(--dur-fast) var(--ease);
  }
}

.checkbox:checked {
  --_checkbox-icon: var(--_icon-check);
}

.checkbox:indeterminate {
  --_checkbox-icon: var(--_icon-dash);
}

.checkbox:is(:checked, :indeterminate)::before {
  scale: 1;
}

.checkbox:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}

@media (forced-colors: active) {
  .checkbox {
    border-color: ButtonBorder;
    background: Canvas;
  }
  .checkbox:checked,
  .checkbox:indeterminate {
    background: Highlight;
    border-color: Highlight;
  }
  .checkbox::before {
    background-color: HighlightText;
  }
}
</style>
